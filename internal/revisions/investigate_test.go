package revisions_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

var investigateWindowTo = time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

func investigate(t *testing.T, svc *revisions.Service, p revisions.InvestigateParams) dbsqlc.AgentRequest {
	t.Helper()
	if p.Prompt == "" {
		p.Prompt = "why are checkout errors up"
	}
	if p.By.ID == "" {
		p.By = user
	}
	row, err := svc.SubmitInvestigate(reading(context.Background()), p)
	if err != nil {
		t.Fatalf("investigate: %v", err)
	}
	return row
}

func insertFindingFor(t *testing.T, d *dbtest.Database, requestID pgtype.UUID) {
	t.Helper()
	d.Exec(t, `WITH run AS (SELECT observation_id, intent FROM agent_requests WHERE id = $1),
made AS (INSERT INTO observations (folder_id, title, created_by_kind, created_by_id, created_by_name)
  SELECT general_folder_id(), 'why', 'user', $2::uuid, 'Ada' FROM run WHERE run.observation_id IS NULL AND run.intent = 'apply' RETURNING id),
linked AS (UPDATE agent_requests SET observation_id = made.id FROM made WHERE agent_requests.id = $1)
INSERT INTO findings (id, observation_id, agent_request_id, title, markdown, time_from, time_to, created_by_kind, created_by_id, created_by_name)
SELECT coalesce(run.observation_id, (SELECT id FROM made), gen_random_uuid()), coalesce(run.observation_id, (SELECT id FROM made)),
  $1, 'why', 'checkout-0 errors', now() - interval '1 hour', now(), 'user', $2::uuid, 'Ada' FROM run`, requestID, userID)
}

func TestInvestigateStoresItsWindow(t *testing.T) {
	svc, _ := newService(t, succeedWith(2))
	from := investigateWindowTo.Add(-time.Hour)
	row := investigate(t, svc, revisions.InvestigateParams{From: &from, To: &investigateWindowTo})
	if revisions.SourceOf(row) != revisions.SourceInvestigate || !row.ContextFrom.Time.Equal(from) || !row.ContextTo.Time.Equal(investigateWindowTo) || row.DashboardID.Valid {
		t.Fatalf("enqueued = %+v", row)
	}
}

func TestInvestigateCapsEachRequester(t *testing.T) {
	svc, _ := newService(t, succeedWith(2))
	for range revisions.MaxActiveInvestigatePerPrincipal {
		investigate(t, svc, revisions.InvestigateParams{})
	}
	_, err := svc.SubmitInvestigate(reading(context.Background()), revisions.InvestigateParams{Prompt: "one more", By: user})
	if !errors.Is(err, revisions.ErrTooManyRequests) || !errors.Is(err, revisions.ErrTooManyInvestigations) {
		t.Fatalf("the fourth investigation: %v", err)
	}
	if _, err := svc.SubmitObserve(reading(context.Background()), user, "a dashboard still queues"); err != nil {
		t.Fatalf("observe beside three investigations: %v", err)
	}
}

func TestAnInvestigationAskedInAThreadSkipsThePersonAndInstanceCaps(t *testing.T) {
	svc, d := newService(t, succeedWith(2))
	for range revisions.MaxActiveInvestigatePerPrincipal {
		investigate(t, svc, revisions.InvestigateParams{})
	}
	for range revisions.MaxActiveInvestigate - revisions.MaxActiveInvestigatePerPrincipal {
		d.Exec(t, `INSERT INTO agent_requests (prompt, requested_by_kind, requested_by_id, requested_by_name, intent, kind, observation_id) VALUES ('why', 'user', gen_random_uuid(), 'Other', 'ask', 'investigate', (SELECT id FROM observations LIMIT 1))`)
	}
	ctx := reading(context.Background())
	if _, err := svc.SubmitInvestigate(ctx, revisions.InvestigateParams{Prompt: "one more", By: user}); !errors.Is(err, revisions.ErrTooManyInvestigations) {
		t.Fatalf("a fourth investigation of one person: %v", err)
	}
	row, err := svc.EnqueueAssignedInvestigate(ctx, d.Queries(), revisions.InvestigateParams{Prompt: "asked in a thread", By: user, Ask: true})
	if err != nil || revisions.SourceOf(row) != revisions.SourceInvestigate {
		t.Fatalf("an asked investigation with both caps full: %+v, %v", row, err)
	}
}

func TestPrivateAsksInOneChatSkipEveryCapAndWaitTheirTurn(t *testing.T) {
	svc, d := newService(t, succeedWith(2))
	dash := seedDashboard(t, d, 1)
	for range revisions.MaxActiveInvestigatePerPrincipal {
		investigate(t, svc, revisions.InvestigateParams{})
	}
	for range revisions.MaxActiveInvestigate - revisions.MaxActiveInvestigatePerPrincipal {
		d.Exec(t, `INSERT INTO agent_requests (prompt, requested_by_kind, requested_by_id, requested_by_name, intent, kind, observation_id) VALUES ('why', 'user', gen_random_uuid(), 'Other', 'ask', 'investigate', (SELECT id FROM observations LIMIT 1))`)
	}
	first := startTurn(t, svc, user, revisions.StartRequest{Prompt: text("why is checkout slow?"), Kind: text(revisions.KindAsk), DashboardID: text(dash.String())})
	chat := chatOfTurn(t, d, first)
	for i := range revisions.MaxActive + revisions.MaxActiveInvestigate {
		startTurn(t, svc, user, revisions.StartRequest{Prompt: text(fmt.Sprintf("and what about step %d?", i)), Kind: text(revisions.KindAsk), DashboardID: text(dash.String()), ChatID: text(chat)})
	}
	var queued int
	if err := d.SQLDB(t).QueryRowContext(t.Context(), "SELECT count(*) FROM agent_requests WHERE chat_id = $1::uuid AND state = 'queued'", chat).Scan(&queued); err != nil {
		t.Fatal(err)
	}
	if want := 1 + revisions.MaxActive + revisions.MaxActiveInvestigate; queued != want {
		t.Fatalf("unfinished turns in the chat = %d, want %d", queued, want)
	}
	if _, err := svc.Start(reading(t.Context()), user, revisions.StartRequest{Prompt: text("file it"), Kind: text(revisions.KindInvestigate), DashboardID: text(dash.String())}); !errors.Is(err, revisions.ErrTooManyInvestigations) {
		t.Fatalf("an investigation beside them still meets its cap: %v", err)
	}
}

func TestInvestigateNeedsAnEditorAndAKnownPanel(t *testing.T) {
	panels := &fakePanels{known: map[string]bool{"errors": true}}
	svc, d := newPanelService(t, panels)
	dash := seedDashboard(t, d, 1)
	viewer := auth.Principal{Kind: auth.KindUser, ID: strangerID, Name: "Vic", Role: auth.RoleViewer}
	if _, err := svc.SubmitInvestigate(reading(context.Background()), revisions.InvestigateParams{Prompt: "why", By: viewer}); !errors.Is(err, revisions.ErrForbidden) {
		t.Errorf("a viewer: %v", err)
	}
	if _, err := svc.SubmitInvestigate(reading(context.Background()), revisions.InvestigateParams{Prompt: "why", By: user, DashboardID: dash, PanelID: "nope"}); !errors.Is(err, revisions.ErrUnknownPanel) {
		t.Errorf("an unknown panel: %v", err)
	}
	row := investigate(t, svc, revisions.InvestigateParams{DashboardID: dash, PanelID: "errors"})
	if row.PanelID.String != "errors" || row.DashboardID != dash {
		t.Errorf("enqueued = %+v", row)
	}
}

func TestInvestigationsNeverHoldTheDashboard(t *testing.T) {
	svc, d := newService(t, succeedWith(2))
	dash := seedDashboard(t, d, 1)
	investigation := investigate(t, svc, revisions.InvestigateParams{DashboardID: dash})
	if claimed, found := claimOne(t, svc); !found || claimed.ID != investigation.ID {
		t.Fatalf("claimed %+v, want the investigation", claimed)
	}
	active, err := d.Queries().CountActiveAgentRequests(reading(context.Background()), dash)
	if err != nil || active != 0 {
		t.Fatalf("active revisions = %d, %v", active, err)
	}
	rev := submit(t, svc, dash, "add a panel")
	claimed, found := claimOne(t, svc)
	if !found || claimed.ID.String() != rev.ID {
		t.Fatalf("claimed %+v, want the revision beside the running investigation", claimed)
	}
	if _, err := svc.Get(reading(context.Background()), user, dash, investigation.ID); !errors.Is(err, revisions.ErrNotFound) {
		t.Errorf("the investigation in the revision history: %v", err)
	}
}

func TestInvestigationsCannotBeContinued(t *testing.T) {
	svc, d := newService(t, succeedWith(2))
	row := investigate(t, svc, revisions.InvestigateParams{})
	d.Exec(t, "UPDATE agent_requests SET state = 'failed', status = 'failed', failure_code = 'no_finding' WHERE id = $1", row.ID)
	if _, err := svc.Continue(reading(context.Background()), row.ID, user, ""); !errors.Is(err, revisions.ErrNotContinuable) {
		t.Fatalf("continue: %v", err)
	}
}

func TestCancelOfAQueuedInvestigationFailsIt(t *testing.T) {
	svc, _ := newService(t, succeedWith(2))
	row := investigate(t, svc, revisions.InvestigateParams{})
	got, err := svc.Cancel(reading(context.Background()), row.ID, user)
	if err != nil || got.Status != string(revisions.StatusFailed) || got.FailureCode.String != string(revisions.FailureCanceled) {
		t.Fatalf("cancel: %+v, %v", got, err)
	}
}

func TestAnExhaustedInvestigationWithAFindingSucceeds(t *testing.T) {
	svc, d := newService(t, succeedWith(2))
	row := investigate(t, svc, revisions.InvestigateParams{})
	insertFindingFor(t, d, row.ID)
	d.Exec(t, "UPDATE agent_requests SET state = 'running', status = 'running', attempts = $2, lease_until = clock_timestamp() - interval '1 second' WHERE id = $1", row.ID, revisions.MaxAttempts)
	claimOne(t, svc)
	got, err := svc.GetByID(reading(context.Background()), row.ID)
	if err != nil || got.Status != string(revisions.StatusSucceeded) || got.FailureCode.Valid {
		t.Fatalf("exhausted investigation = %+v, %v", got, err)
	}
}

func TestTheWorkerFinishesAnInvestigationByItsFinding(t *testing.T) {
	cases := []struct {
		name        string
		saveFinding bool
		wantStatus  revisions.Status
		wantCode    string
	}{
		{"saved", true, revisions.StatusSucceeded, ""},
		{"none saved", false, revisions.StatusFailed, string(revisions.FailureNoFinding)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var d *dbtest.Database
			var got revisions.Request
			var svc *revisions.Service
			svc, d = newService(t, reviserFunc(func(_ context.Context, req revisions.Request) (revisions.Result, error) {
				got = req
				if !c.saveFinding {
					return revisions.Result{}, nil
				}
				insertFindingFor(t, d, mustUUID(t, req.ID))
				return revisions.Result{FindingID: "saved"}, nil
			}))
			from := investigateWindowTo.Add(-time.Hour)
			row := investigate(t, svc, revisions.InvestigateParams{From: &from, To: &investigateWindowTo})
			startWorker(t, svc, d, revisions.WorkerOptions{})
			var final dbsqlc.AgentRequest
			waitFor(t, "the investigation to finish", func() bool {
				var err error
				final, err = svc.GetByID(reading(context.Background()), row.ID)
				return err == nil && final.FinishedAt.Valid
			})
			if final.Status != string(c.wantStatus) || final.FailureCode.String != c.wantCode {
				t.Fatalf("finished %s with %q, want %s with %q", final.Status, final.FailureCode.String, c.wantStatus, c.wantCode)
			}
			if got.Source != revisions.SourceInvestigate || got.From == nil || !got.From.Equal(from) || got.To == nil || !got.To.Equal(investigateWindowTo) {
				t.Errorf("request = %+v", got)
			}
		})
	}
}

func TestTheWorkerFinishesAnAnsweredRequestByItsFinding(t *testing.T) {
	cases := []struct {
		name   string
		source revisions.Source
		submit func(*revisions.Service, pgtype.UUID) (dbsqlc.AgentRequest, error)
	}{
		{"a new-dashboard request", revisions.SourceObserve, func(svc *revisions.Service, _ pgtype.UUID) (dbsqlc.AgentRequest, error) {
			return svc.SubmitObserve(reading(context.Background()), user, "what all logs are available?")
		}},
		{"a dashboard chat prompt", revisions.SourcePrompt, func(svc *revisions.Service, dash pgtype.UUID) (dbsqlc.AgentRequest, error) {
			return svc.SubmitFollowUp(reading(context.Background()), dash, nil, "", "what does this dashboard show?", user)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var d *dbtest.Database
			var svc *revisions.Service
			svc, d = newService(t, reviserFunc(func(_ context.Context, req revisions.Request) (revisions.Result, error) {
				insertFindingFor(t, d, mustUUID(t, req.ID))
				return revisions.Result{FindingID: "answered"}, nil
			}))
			dash := seedDashboard(t, d, 1)
			row, err := c.submit(svc, dash)
			if err != nil {
				t.Fatal(err)
			}
			startWorker(t, svc, d, revisions.WorkerOptions{})
			var final dbsqlc.AgentRequest
			waitFor(t, "the request to finish", func() bool {
				var err error
				final, err = svc.GetByID(reading(context.Background()), row.ID)
				return err == nil && final.FinishedAt.Valid
			})
			if final.Status != string(revisions.StatusSucceeded) || final.FailureCode.Valid || final.ResultVersion.Valid || final.DashboardID != row.DashboardID {
				t.Fatalf("finished %s with %q, version %v, dashboard %v", final.Status, final.FailureCode.String, final.ResultVersion, final.DashboardID)
			}
			if revisions.SourceOf(final) != c.source {
				t.Fatalf("source %q", revisions.SourceOf(final))
			}
		})
	}
}

func TestAnInvestigationStoppedAtItsCallCeilingConcludesInASuccessor(t *testing.T) {
	svc, d := newService(t, succeedWith(2))
	row := investigate(t, svc, revisions.InvestigateParams{})
	d.Exec(t, "UPDATE agent_requests SET state = 'failed', status = 'failed', failure_code = 'call_ceiling' WHERE id = $1", row.ID)
	next, err := svc.Conclude(reading(context.Background()), row.ID, user)
	if err != nil {
		t.Fatalf("conclude: %v", err)
	}
	if next.ID == row.ID || next.ContinuesID != row.ID || !next.ConcludeRequestedAt.Valid || next.ExtraCalls != revisions.ConcludeExtraCalls || revisions.SourceOf(next) != revisions.SourceInvestigate {
		t.Fatalf("successor = %+v", next)
	}
	if _, err := svc.Conclude(reading(context.Background()), row.ID, user); !errors.Is(err, revisions.ErrNotConcludable) {
		t.Fatalf("second conclude: %v", err)
	}
	other := investigate(t, svc, revisions.InvestigateParams{})
	d.Exec(t, "UPDATE agent_requests SET state = 'failed', status = 'failed', failure_code = 'no_finding' WHERE id = $1", other.ID)
	if _, err := svc.Conclude(reading(context.Background()), other.ID, user); !errors.Is(err, revisions.ErrNotConcludable) {
		t.Fatalf("conclude of another failure: %v", err)
	}
}
