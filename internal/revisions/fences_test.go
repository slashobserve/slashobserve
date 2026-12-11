package revisions

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
)

func TestACommittedRunIsNeverHandedOutAgainAndSettlesAsSucceeded(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada := w.user("Ada", auth.RoleEditor)
	id := w.ask(ada, "Build a checkout dashboard")
	held := w.claim(builtin).Row
	dashboard := w.dashboard("Checkout", pgtype.UUID{})
	w.d.Exec(t, `UPDATE dashboard_versions SET run_id = $1 WHERE dashboard_id = $2`, held.ID, dashboard)
	w.d.Exec(t, `INSERT INTO run_outputs (workspace_id, run_id, seq, kind, ref_kind, ref_id, ref_version, body) VALUES ('00000000-0000-0000-0000-000000000001', $1, 1, 'version', 'dashboard', $2, 1, '{}')`, held.ID, dashboard)
	mark := func(epoch int32) int64 {
		n, err := w.d.Queries().MarkRunCommitted(t.Context(), dbsqlc.MarkRunCommittedParams{ID: held.ID, ClaimEpoch: epoch})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := mark(held.ClaimEpoch + 1); n != 0 {
		t.Fatalf("a marker at another epoch wrote %d rows", n)
	}
	if n := mark(held.ClaimEpoch); n != 1 {
		t.Fatalf("the holder's marker wrote %d rows", n)
	}

	pending := w.get(ada, id)
	if pending["state"] != "running" || pending["result_kind"] != "version" || pending["result_version"] != 1.0 ||
		pending["dashboard_id"] != dashboard.String() || pending["build_state"] != "committed" || pending["finished_at"] != nil {
		t.Errorf("a marked running run reads %v", pending)
	}
	w.noClaim(builtin)
	if err := w.svc.Release(t.Context(), held); err != nil {
		t.Fatal(err)
	}
	if row := w.row(id); row.State != "running" || row.ClaimEpoch != held.ClaimEpoch || row.Attempts != 1 {
		t.Fatalf("a release requeued the marked run: %s epoch %d attempt %d", row.State, row.ClaimEpoch, row.Attempts)
	}
	w.sweep()
	if row := w.row(id); row.State != "running" {
		t.Fatalf("the sweep settled a run whose lease is live: %s", row.State)
	}

	w.expireLease(held.ID)
	w.noClaim(builtin)
	row := w.row(id)
	if row.State != "succeeded" || row.ResultKind != "version" || row.ResultVersion.Int32 != 1 || row.DashboardID != dashboard ||
		row.FailureCode.Valid || row.ClaimEpoch != held.ClaimEpoch || row.Attempts != 1 {
		t.Errorf("settled row = %s %s v%d dashboard %v failure %q epoch %d attempt %d",
			row.State, row.ResultKind, row.ResultVersion.Int32, row.DashboardID, row.FailureCode.String, row.ClaimEpoch, row.Attempts)
	}
	if _, err := w.svc.End(t.Context(), held, Ending{Failure: FailureProviderError}); !errors.Is(err, ErrLeaseLost) {
		t.Errorf("the old holder ends a settled run: %v", err)
	}
}

func TestARunTakesOneSuccessorWhetherItWasRetriedOrContinued(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada := w.user("Ada", auth.RoleEditor)
	id := w.ask(ada, "Build a checkout dashboard")
	held := w.claim(builtin).Row
	w.d.Exec(t, `WITH n AS (UPDATE runs SET last_output_seq = last_output_seq + 1 WHERE id = $1::uuid RETURNING id, last_output_seq) INSERT INTO run_outputs (workspace_id, run_id, seq, kind, body) SELECT '00000000-0000-0000-0000-000000000001', n.id, n.last_output_seq, 'draft', '{"spec":{"title":"x","panels":[]},"summary":"one panel","panels":1,"saves":1}' FROM n`, held.ID)
	if _, err := w.svc.End(t.Context(), held, Ending{Failure: FailureProviderError, Message: "provider down"}); err != nil {
		t.Fatal(err)
	}
	if got := strs(w.get(ada, id)["allowed_actions"]); fmt.Sprint(got) != "[keep_build continue retry rerun pin archive]" {
		t.Fatalf("a failed run with a build offers %v", got)
	}

	var mu sync.Mutex
	var started []string
	var refused int
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			var next Run
			var err error
			if i%2 == 0 {
				next, err = w.svc.Retry(t.Context(), held.ID, ada)
			} else {
				next, err = w.svc.Continue(t.Context(), held.ID, ada, "")
			}
			mu.Lock()
			defer mu.Unlock()
			var refusal *lifecycle.Refusal
			switch {
			case err == nil:
				started = append(started, next.ID.String())
			case errors.As(err, &refusal):
				refused++
			default:
				t.Errorf("attempt %d: %v", i, err)
			}
		})
	}
	wg.Wait()
	if len(started) != 1 || refused != 7 {
		t.Fatalf("successors = %v, refusals = %d; want one successor", started, refused)
	}
	var successors int
	if err := w.d.SQLDB(t).QueryRow(`SELECT count(*) FROM run_rows WHERE coalesce(retries_id, continues_id) = $1`, held.ID.String()).Scan(&successors); err != nil {
		t.Fatal(err)
	}
	if successors != 1 {
		t.Errorf("rows naming the run as predecessor = %d", successors)
	}
	view := w.get(ada, id)
	for _, a := range strs(view["allowed_actions"]) {
		if a == "retry" || a == "continue" || a == "resume" {
			t.Errorf("a run with a successor still offers %s", a)
		}
	}
	if view["continued_by"] == nil && view["retried_by"] == nil {
		t.Errorf("the run does not name its successor: %v", view)
	}

	other := w.ask(w.user("Grace", auth.RoleEditor), "Another question")
	err := w.exec(`UPDATE runs SET rerun_of = $1, input = input || '{"retry": true}' WHERE id = $2`, held.ID.String(), other)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != successorKeyIndex {
		t.Errorf("a second successor by hand = %v, want %s", err, successorKeyIndex)
	}
}

func TestAHolderWriteIsFencedOnTheClaimEpochAndAReleasedAttemptIsReusedUnderAHigherEpoch(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	var runs []string
	for i := range 3 {
		runs = append(runs, w.ask(w.user(fmt.Sprint("user", i), auth.RoleEditor), "question"))
	}
	epochs := map[string]int32{}
	claimAll := func() map[string]Run {
		var mu sync.Mutex
		got := map[string]Run{}
		var wg sync.WaitGroup
		for range 6 {
			wg.Go(func() {
				claimed, found, err := w.svc.Claim(t.Context(), builtin)
				if err != nil {
					t.Error(err)
					return
				}
				if !found {
					return
				}
				mu.Lock()
				defer mu.Unlock()
				if _, twice := got[claimed.Request.ID]; twice {
					t.Errorf("run %s was handed out twice", claimed.Request.ID)
				}
				got[claimed.Request.ID] = claimed.Row
			})
		}
		wg.Wait()
		if len(got) != len(runs) {
			t.Fatalf("claimed %d runs, want %d", len(got), len(runs))
		}
		return got
	}
	var previous map[string]Run
	for round := range 3 {
		held := claimAll()
		for id, row := range held {
			if row.Attempts != 1 || row.ClaimEpoch <= epochs[id] {
				t.Fatalf("round %d: run %s attempt %d epoch %d after epoch %d", round, id, row.Attempts, row.ClaimEpoch, epochs[id])
			}
			epochs[id] = row.ClaimEpoch
			if old, ok := previous[id]; ok {
				stale := RequestOf(old)
				if _, err := w.svc.RenewLease(t.Context(), old); !errors.Is(err, ErrLeaseLost) {
					t.Errorf("an old holder at the same attempt renewed: %v", err)
				}
				NewSteps(w.d.DB, w.svc.logger).RecordStep(t.Context(), stale, Step{Phase: "query", Tool: "stale", Status: "ok"})
				if err := w.svc.Release(t.Context(), old); err != nil {
					t.Fatal(err)
				}
				if _, err := w.svc.End(t.Context(), old, Ending{Failure: FailureProviderError}); !errors.Is(err, ErrLeaseLost) {
					t.Errorf("an old holder ended the run: %v", err)
				}
				now := w.row(id)
				steps, err := now.Steps(t.Context(), w.d.Queries())
				if err != nil {
					t.Fatal(err)
				}
				if now.State != "running" || now.ClaimEpoch != row.ClaimEpoch || len(steps) > 0 {
					t.Errorf("an old holder's writes landed: %s epoch %d steps %d", now.State, now.ClaimEpoch, len(steps))
				}
			}
			if _, err := w.svc.RenewLease(t.Context(), row); err != nil {
				t.Errorf("the holder could not renew: %v", err)
			}
		}
		for _, row := range held {
			if err := w.svc.Release(t.Context(), row); err != nil {
				t.Fatal(err)
			}
			if now := w.row(row.ID.String()); now.State != "queued" || now.Attempts != 0 || now.ClaimEpoch != row.ClaimEpoch {
				t.Fatalf("released row = %s attempt %d epoch %d", now.State, now.Attempts, now.ClaimEpoch)
			}
		}
		previous = held
	}
}
