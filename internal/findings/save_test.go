package findings_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/findings"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/folders/foldertest"
)

func TestAnAnswerSavedWithoutARunGetsASystemRunAnApplyCanName(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")

	f := w.save(t, ed, findings.SaveInput{DashboardID: board, SuggestedChange: "raise the limit"})

	if got := w.text(t, `SELECT concat_ws('|', origin, state, kind, requested_by_name, dashboard_id = $2, title) FROM runs WHERE id = $1`, f.ID, board); got != "system|succeeded|ask|ed|t|Checkout errors" {
		t.Errorf("the answer's run reads %q", got)
	}
	apply := w.run(t, ed, board)
	w.exec(t, `UPDATE runs SET applies_run_id = $1 WHERE id = $2`, f.ID, apply)
	if got := w.text(t, `SELECT applies_finding_id::text FROM run_rows WHERE id = $1`, apply); got != f.ID {
		t.Errorf("the apply names the answer %q, want %q", got, f.ID)
	}
}

func TestASaveWithoutARunFilesTheAnswerAsItsOwnObservation(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)
	shop := foldertest.Open(t, w.db, "Shop")

	f := w.save(t, ed, findings.SaveInput{FolderID: shop, Evidence: evidence(t, 1), SuggestedChange: "raise the limit", ObserveWorthy: true})

	if !f.Saved() || f.ID != f.ObservationID || f.FolderID != shop.String() {
		t.Fatalf("finding = %+v, want it saved as its own observation in Shop", f)
	}
	if got := w.text(t, `SELECT title FROM observations WHERE id = $1 AND folder_id = $2`, f.ObservationID, shop); got != "Checkout errors" {
		t.Errorf("observation title = %q", got)
	}
	if n := w.count(t, `SELECT count(*) FROM findings WHERE id = $1 AND kept_at IS NOT NULL`, f.ID); n != 1 {
		t.Errorf("kept findings = %d, want 1", n)
	}
	if n := w.count(t, `SELECT count(*) FROM findings WHERE folder_id IS NOT NULL`); n != 0 {
		t.Errorf("findings with their own folder = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM activity WHERE type = 'finding.created' AND target_id = $1 AND data->>'title' = 'Checkout errors'`, f.ID); n != 1 {
		t.Errorf("finding.created events = %d, want 1", n)
	}
	if f.SuggestedChange != "raise the limit" || !f.ObserveWorthy || len(f.Evidence) != 1 || f.CreatedBy.Name != "ed" {
		t.Errorf("finding = %+v", f)
	}
}

func TestASaveInAnUnknownFolderIsRefused(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)

	_, _, err := w.svc.Save(ctxAs(t, ed), ed, findings.SaveInput{FolderID: id(t, unknownID), Title: "t", Markdown: "m", From: from, To: to})

	if !errors.Is(err, findings.ErrFolderNotFound) {
		t.Fatalf("err = %v, want ErrFolderNotFound", err)
	}
	if n := w.count(t, `SELECT count(*) FROM findings`); n != 0 {
		t.Errorf("findings = %d, want 0", n)
	}
}

func TestAnAnswerFromARunWithNoObservationIsChatOnly(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	vi := w.user(t, "vi", auth.RoleViewer)
	run := w.chatRun(t, vi)

	f := w.save(t, vi, findings.SaveInput{AgentRequestID: run, Evidence: evidence(t, 2)})

	if f.Saved() || f.ObservationID != "" || f.AgentRequestID != run.String() {
		t.Fatalf("finding = %+v, want an unsaved answer of the run", f)
	}
	if n := w.count(t, `SELECT count(*) FROM observations`); n != 0 {
		t.Errorf("observations = %d, want 0", n)
	}
	if n := w.count(t, `SELECT count(*) FROM activity WHERE type = 'finding.created'`); n != 0 {
		t.Errorf("finding.created events = %d, want 0", n)
	}
}

func TestSavingTheSameRunTwiceReturnsTheFirstAnswer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	vi := w.user(t, "vi", auth.RoleViewer)
	run := w.chatRun(t, vi)
	first := w.save(t, vi, findings.SaveInput{AgentRequestID: run, Title: "First"})

	again, existed, err := w.svc.Save(ctxAs(t, vi), vi, findings.SaveInput{AgentRequestID: run, Title: "Second", Markdown: "m", From: from, To: to})

	if err != nil || !existed || again.ID != first.ID || again.Title != "First" {
		t.Fatalf("again = %+v %v %v, want the first answer", again, existed, err)
	}
	if n := w.count(t, `SELECT count(*) FROM findings`); n != 1 {
		t.Errorf("findings = %d, want 1", n)
	}
}

func TestASaveRefusesPlacementsThatContradictEachOther(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Board")
	for _, tc := range []struct {
		name string
		in   findings.SaveInput
		want error
	}{
		{"dashboard and folder", findings.SaveInput{DashboardID: board, FolderID: w.general}, findings.ErrPlacement},
		{"dashboard and ask dashboard", findings.SaveInput{DashboardID: board, AskDashboardID: board}, findings.ErrAskPlacement},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := w.svc.Save(ctxAs(t, ed), ed, tc.in)
			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestASaveAboutADashboardTheCallerCannotSeeIsNotFound(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	admin := w.user(t, "admin", auth.RoleAdmin)
	vi := w.user(t, "vi", auth.RoleViewer)
	hidden := w.dashboard(t, admin, foldertest.Restricted(t, w.db, "Secret", "sre"), "Hidden")
	run := w.chatRun(t, vi)
	for _, tc := range []struct {
		name string
		in   findings.SaveInput
	}{
		{"about it", findings.SaveInput{DashboardID: hidden}},
		{"asked on it", findings.SaveInput{AgentRequestID: run, AskDashboardID: hidden}},
		{"unknown", findings.SaveInput{DashboardID: id(t, unknownID)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.in.Title, tc.in.Markdown, tc.in.From, tc.in.To = "t", "m", from, to
			_, _, err := w.svc.Save(ctxAs(t, vi), vi, tc.in)
			if !errors.Is(err, findings.ErrNotFound) {
				t.Errorf("err = %v, want ErrNotFound", err)
			}
		})
	}
}

func TestASaveFromALostClaimLeavesNothing(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	vi := w.user(t, "vi", auth.RoleViewer)
	run := w.chatRun(t, vi)
	w.exec(t, `UPDATE runs SET state = 'running', claim_epoch = 2 WHERE id = $1`, run)

	_, _, err := w.svc.Save(ctxAs(t, vi), vi, findings.SaveInput{AgentRequestID: run, Title: "t", Markdown: "m", From: from, To: to, ClaimEpoch: 1})
	if !errors.Is(err, findings.ErrRunLost) {
		t.Fatalf("err = %v, want ErrRunLost", err)
	}
	if n := w.count(t, `SELECT count(*) FROM findings`); n != 0 {
		t.Fatalf("findings = %d, want 0", n)
	}

	w.save(t, vi, findings.SaveInput{AgentRequestID: run, ClaimEpoch: 2})
	if got := w.text(t, `SELECT committed_kind FROM run_rows WHERE id = $1`, run); got != "finding" {
		t.Errorf("committed_kind = %q, want finding", got)
	}
}

func TestARunWithAnObservationWritesItsConclusionThere(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)
	obs := w.observation(t, ed, w.general, "Checkout incident")
	run := w.run(t, ed, nil)
	w.exec(t, `UPDATE runs SET kind = 'investigate' WHERE id = $1`, run)
	w.exec(t, `INSERT INTO run_outputs (workspace_id, run_id, seq, kind, ref_kind, ref_id, body)
		SELECT workspace_id, id, (SELECT coalesce(max(o.seq), 0) + 1 FROM run_outputs o WHERE o.run_id = $2), 'block', 'observation', $1, '{}' FROM runs WHERE id = $2`, obs, run)
	in := findings.SaveInput{AgentRequestID: run, Evidence: evidence(t, 1), Structured: findings.Structured{Causes: []findings.Cause{{
		Component: findings.Component{Kind: "pod", Name: "checkout"}, Kind: "resource", Mechanism: "ran out of memory", Stated: true,
	}}}}

	f := w.save(t, ed, in)

	if f.ObservationID != obs.String() || f.ID == obs.String() {
		t.Fatalf("finding = %+v, want it in the run's observation under its own id", f)
	}
	markdown := w.text(t, `SELECT string_agg(body->>'markdown', '|') FROM observation_blocks WHERE observation_id = $1 AND kind = 'text'`, obs)
	if !strings.Contains(markdown, "### Causes") || !strings.Contains(markdown, "**checkout** · pod: ran out of memory.") {
		t.Errorf("conclusion markdown = %q", markdown)
	}
	if n := w.count(t, `SELECT count(*) FROM activity WHERE type = 'finding.created' AND target_id = $1`, f.ID); n != 1 {
		t.Errorf("finding.created events = %d, want 1", n)
	}
	if len(f.Structured.Causes) != 1 || f.Structured.Causes[0].Component.Name != "checkout" {
		t.Errorf("causes = %+v", f.Structured.Causes)
	}
}

func TestAConclusionTheObservationRefusesRollsBackTheAnswer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	admin := w.user(t, "admin", auth.RoleAdmin)
	vi := w.user(t, "vi", auth.RoleViewer)
	obs := w.observation(t, admin, w.general, "Admin notes")
	run := w.run(t, vi, nil)
	w.exec(t, `INSERT INTO run_outputs (workspace_id, run_id, seq, kind, ref_kind, ref_id, body)
		SELECT workspace_id, id, (SELECT coalesce(max(o.seq), 0) + 1 FROM run_outputs o WHERE o.run_id = $2), 'block', 'observation', $1, '{}' FROM runs WHERE id = $2`, obs, run)

	_, _, err := w.svc.Save(ctxAs(t, vi), vi, findings.SaveInput{AgentRequestID: run, Title: "t", Markdown: "m", From: from, To: to})

	if err == nil {
		t.Fatal("a viewer wrote a conclusion into an observation they cannot comment on")
	}
	if n := w.count(t, `SELECT count(*) FROM findings`); n != 0 {
		t.Errorf("findings = %d, want 0", n)
	}
}

func TestAnAnswerKeepsItsStructuredFieldsClaimsAndCoverage(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)
	structured, err := findings.StructuredInput{
		Onset: "2026-11-20T10:05:00Z", Impact: "Checkout failed", Confidence: "high", NextSteps: []string{"Raise the limit"},
		Causes: []findings.CauseInput{{
			Component: findings.ComponentInput{Kind: "pod", Name: "checkout", Namespace: "shop"}, Kind: "resource", Mechanism: "Out of memory",
			Evidence: findings.EvidenceInput{Panels: []string{"evidence-1"}},
		}},
		Hypotheses: []findings.HypothesisInput{{Text: "Bad deploy", Status: findings.HypothesisRuledOut, Evidence: []string{"evidence-1"}}},
	}.Check()
	if err != nil {
		t.Fatal(err)
	}
	claims, err := findings.CheckClaims([]findings.ClaimInput{{Text: "Errors rose to 12%", Figures: []findings.FigureInput{{Text: "12%", Unit: "percent"}}, Evidence: []string{"evidence-1"}}})
	if err != nil {
		t.Fatal(err)
	}
	coverage, err := findings.CheckCoverage([]string{"prom"}, []findings.NotCheckedInput{{Name: "payment logs", Reason: findings.NotCheckedNoAccess}})
	if err != nil {
		t.Fatal(err)
	}
	in := findings.SaveInput{
		FolderID: w.general, Evidence: evidence(t, 1), Structured: structured, Claims: claims, Coverage: coverage, AsOf: &to,
		Unverified: []findings.Unverified{{Kind: findings.UnverifiedFigure, Text: "40%"}},
		Windows:    map[string]findings.Window{"evidence-1": {From: from.Add(-30 * time.Minute), To: to}},
	}
	in.SettleReads()

	f := w.save(t, ed, in)

	s := f.Structured
	if s.RootCause == nil || s.RootCause.Component != "shop/checkout" || s.Onset == nil || !s.Onset.Equal(from.Add(5*time.Minute)) || s.Impact != "Checkout failed" ||
		s.Confidence != "high" || len(s.NextSteps) != 1 || len(s.RuledOut) != 1 || s.RuledOut[0] != "Bad deploy" || len(s.Hypotheses) != 1 {
		t.Errorf("structured = %+v", s)
	}
	if got := s.Strength(); got == nil || *got != 1 {
		t.Errorf("strength = %v, want 1 read", got)
	}
	if len(f.Claims) != 1 || f.Claims[0].Figures[0].Value != 12 || f.Claims[0].Inferred() {
		t.Errorf("claims = %+v", f.Claims)
	}
	if len(f.Coverage.Checked) != 1 || len(f.Coverage.NotChecked) != 1 || f.Coverage.NotChecked[0].Reason != "no_access" {
		t.Errorf("coverage = %+v", f.Coverage)
	}
	if len(f.Unverified) != 1 || f.AsOf == nil || !f.AsOf.Equal(to) {
		t.Errorf("unverified %+v as of %v", f.Unverified, f.AsOf)
	}
	if got := f.WindowOf("evidence-1"); !got.From.Equal(from.Add(-30 * time.Minute)) {
		t.Errorf("evidence window = %+v", got)
	}
	if got := f.WindowOf("other"); !got.From.Equal(from) || !got.To.Equal(to) {
		t.Errorf("default window = %+v", got)
	}
}

func TestANoIncidentAnswerIsStoredAsSuch(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)

	f := w.save(t, ed, findings.SaveInput{FolderID: w.general, Structured: findings.Structured{NoIncident: true}})

	if !f.Structured.NoIncident || f.Structured.RootCause != nil || len(f.Structured.Causes) != 0 {
		t.Errorf("structured = %+v", f.Structured)
	}
}

func TestSaveAsObservationTurnsAChatAnswerIntoAnObservationOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	vi := w.user(t, "vi", auth.RoleViewer)
	run := w.chatRun(t, vi)
	answer := w.save(t, vi, findings.SaveInput{AgentRequestID: run, Title: "Why checkout failed", Evidence: evidence(t, 1)})

	f, outcome, err := w.svc.SaveAsObservation(ctxAs(t, vi), vi, run)
	if err != nil || outcome != findings.SaveCreated || !f.Saved() || f.ID != answer.ID || f.Folder == nil || !f.Folder.Personal {
		t.Fatalf("first save = %+v %q %v, want created in the personal folder", f, outcome, err)
	}
	if got := w.text(t, `SELECT title FROM observations WHERE id = $1`, f.ObservationID); got != "Why checkout failed" {
		t.Errorf("observation title = %q", got)
	}

	again, outcome, err := w.svc.SaveAsObservation(ctxAs(t, vi), vi, run)
	if err != nil || outcome != findings.SaveUnchanged || again.ObservationID != f.ObservationID {
		t.Fatalf("second save = %+v %q %v, want unchanged", again, outcome, err)
	}
	if n := w.count(t, `SELECT count(*) FROM observations`); n != 1 {
		t.Errorf("observations = %d, want 1", n)
	}
}

func TestOnlyTheRequesterSavesAnUnsavedAnswer(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	vi := w.user(t, "vi", auth.RoleViewer)
	admin := w.user(t, "admin", auth.RoleAdmin)
	other := w.user(t, "other", auth.RoleEditor)
	run := w.chatRun(t, vi)
	w.save(t, vi, findings.SaveInput{AgentRequestID: run})
	for _, tc := range []struct {
		name string
		by   auth.Principal
		run  pgtype.UUID
		want error
	}{
		{"an admin", admin, run, findings.ErrRequesterOnly},
		{"another person", other, run, findings.ErrNotFound},
		{"an unknown run", vi, id(t, unknownID), findings.ErrNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := w.svc.SaveAsObservation(ctxAs(t, tc.by), tc.by, tc.run)
			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
	if n := w.count(t, `SELECT count(*) FROM observations`); n != 0 {
		t.Errorf("observations = %d, want 0", n)
	}
}

func TestAnotherReaderOfASavedAnswerGetsItUnchanged(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	vi := w.user(t, "vi", auth.RoleViewer)
	ed := w.user(t, "ed", auth.RoleEditor)
	run := w.run(t, ed, nil)
	obs := w.observation(t, ed, w.general, "Shared")
	w.exec(t, `INSERT INTO run_outputs (workspace_id, run_id, seq, kind, ref_kind, ref_id, body)
		SELECT workspace_id, id, (SELECT coalesce(max(o.seq), 0) + 1 FROM run_outputs o WHERE o.run_id = $2), 'block', 'observation', $1, '{}' FROM runs WHERE id = $2`, obs, run)
	w.save(t, ed, findings.SaveInput{AgentRequestID: run})

	f, outcome, err := w.svc.SaveAsObservation(ctxAs(t, vi), vi, run)

	if err != nil || outcome != findings.SaveUnchanged || f.ObservationID != obs.String() {
		t.Fatalf("save = %+v %q %v, want unchanged", f, outcome, err)
	}
}

func TestAnAnswerShownInAnObservationIsKeptThereWhenSaved(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)
	run := w.chatRun(t, ed)
	f := w.save(t, ed, findings.SaveInput{AgentRequestID: run, Evidence: evidence(t, 1)})
	obs := w.observation(t, ed, w.general, "Incident")

	show := func() error {
		return w.db.InTx(t.Context(), func(q *dbsqlc.Queries) error { return w.svc.ShowIn(ctxAs(t, ed), q, ed, run, obs) })
	}
	if err := show(); err != nil {
		t.Fatal(err)
	}
	if err := show(); err != nil {
		t.Fatal(err)
	}
	if got := w.text(t, `SELECT coalesce(observation_id::text, '') || '/' || (kept_at IS NULL)::text FROM findings WHERE id = $1`, f.ID); got != obs.String()+"/true" {
		t.Fatalf("finding observation/unkept = %q", got)
	}
	if n := w.count(t, `SELECT count(*) FROM observation_blocks WHERE observation_id = $1 AND run_id = $2 AND kind = 'text'`, obs, run); n != 1 {
		t.Errorf("conclusion text blocks = %d, want 1", n)
	}

	saved, outcome, err := w.svc.SaveAsObservation(ctxAs(t, ed), ed, run)
	if err != nil || outcome != findings.SaveKept || saved.ObservationID != obs.String() {
		t.Fatalf("save = %+v %q %v, want kept", saved, outcome, err)
	}
	if err := w.db.InTx(t.Context(), func(q *dbsqlc.Queries) error { return w.svc.HideFrom(t.Context(), q, run, obs) }); err != nil {
		t.Fatal(err)
	}
	if got := w.text(t, `SELECT coalesce(observation_id::text, '') FROM findings WHERE id = $1`, f.ID); got != obs.String() {
		t.Errorf("a kept answer was hidden: observation = %q", got)
	}
}

func TestHidingAnUnkeptAnswerTakesItBackFromTheObservation(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)
	run := w.chatRun(t, ed)
	f := w.save(t, ed, findings.SaveInput{AgentRequestID: run})
	first := w.observation(t, ed, w.general, "First")
	second := w.observation(t, ed, w.general, "Second")
	inTx := func(fn func(q *dbsqlc.Queries) error) {
		t.Helper()
		if err := w.db.InTx(t.Context(), fn); err != nil {
			t.Fatal(err)
		}
	}

	inTx(func(q *dbsqlc.Queries) error { return w.svc.ShowIn(ctxAs(t, ed), q, ed, run, first) })
	inTx(func(q *dbsqlc.Queries) error { return w.svc.ShowIn(ctxAs(t, ed), q, ed, run, second) })
	if got := w.text(t, `SELECT observation_id::text FROM findings WHERE id = $1`, f.ID); got != first.String() {
		t.Fatalf("observation = %q, want the first it was shown in", got)
	}
	if n := w.count(t, `SELECT count(*) FROM observation_blocks WHERE observation_id = $1 AND run_id = $2`, second, run); n == 0 {
		t.Error("the second observation got no conclusion")
	}
	inTx(func(q *dbsqlc.Queries) error { return w.svc.HideFrom(t.Context(), q, run, first) })
	if n := w.count(t, `SELECT count(*) FROM findings WHERE id = $1 AND observation_id IS NULL`, f.ID); n != 1 {
		t.Error("the answer was not taken back")
	}
}

func TestShowingAnUnknownAnswerIsNotFound(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)
	obs := w.observation(t, ed, w.general, "Incident")

	err := w.db.InTx(t.Context(), func(q *dbsqlc.Queries) error { return w.svc.ShowIn(ctxAs(t, ed), q, ed, w.run(t, ed, nil), obs) })

	if !errors.Is(err, findings.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestSavingAnAnswerThatReadAdminOnlyDataNeedsAnAdminsOnlyFolder(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	vi := w.user(t, "vi", auth.RoleViewer)
	run := w.chatRun(t, vi)
	w.save(t, vi, findings.SaveInput{AgentRequestID: run})
	w.exec(t, `UPDATE runs SET read_restricted = true WHERE id = $1`, run)

	_, _, err := w.svc.SaveAsObservation(ctxAs(t, vi), vi, run)

	if !errors.Is(err, folders.ErrRestrictedAnswer) {
		t.Errorf("err = %v, want ErrRestrictedAnswer", err)
	}
}

func TestNewNeedsAnObservationService(t *testing.T) {
	t.Parallel()
	if _, err := findings.New(nil, nil, nil, nil, nil); !errors.Is(err, findings.ErrNoObservations) {
		t.Errorf("err = %v, want ErrNoObservations", err)
	}
}
