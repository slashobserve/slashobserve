package db_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func TestAnAnswerMovedIntoAnObservationKeepsItsFindingsRowAndItsThreadsWhenItsDashboardGoes(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	ops := folderIn(w.a, t, q, "Ops")
	board := dashboardIn(w.a, t, q, ops.ID, w.user, "Board")
	obs := observationIn(w.a, t, q, ops.ID, w.user, "Outage")
	run, err := runOnDashboardIn(w.a, q, board.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	finding := pgUUID(t, rawScalar[string](t, raw, `INSERT INTO findings (workspace_id, answer_id, agent_request_id, ask_dashboard_id, title, markdown, time_from, time_to, created_by_kind, created_by_id, created_by_name)
		VALUES ($1, $2, $2, $3, 'Cause', 'text', now() - interval '1 hour', now(), 'user', $4, 'Ada') RETURNING id::text`, w.aID, run.ID, board.ID, w.user))
	raw.Exec(t, dbtest.AnswersOfFindings)
	raw.Exec(t, `INSERT INTO threads (workspace_id, finding_id) VALUES ($1, $2)`, w.aID, finding)
	state := func(table string) string {
		return rawScalar[string](t, raw, `SELECT coalesce(observation_id::text, '-') || '/' || (kept_at IS NOT NULL)::text FROM `+table+` WHERE id = $1`, finding)
	}
	observation := rawScalar[string](t, raw, `SELECT $1::uuid::text`, obs.ID)

	if n, err := q.SetFindingObservation(w.a, dbsqlc.SetFindingObservationParams{ID: finding, ObservationID: obs.ID}); err != nil || n != 1 {
		t.Fatalf("attaching the answer = %d, %v", n, err)
	}
	if got, want := state("findings"), state("run_answers"); got != want || got != observation+"/false" {
		t.Errorf("findings row after attaching = %s, answer = %s", got, want)
	}
	if n, err := q.UnsetFindingObservation(w.a, dbsqlc.UnsetFindingObservationParams{AgentRequestID: run.ID, ObservationID: obs.ID}); err != nil || n != 1 {
		t.Fatalf("detaching the answer = %d, %v", n, err)
	}
	if got, want := state("findings"), state("run_answers"); got != want || got != "-/false" {
		t.Errorf("findings row after detaching = %s, answer = %s", got, want)
	}
	if err := q.KeepFindingInObservation(w.a, dbsqlc.KeepFindingInObservationParams{ID: finding, ObservationID: obs.ID}); err != nil {
		t.Fatal(err)
	}
	if got, want := state("findings"), state("run_answers"); got != want || got != observation+"/true" {
		t.Errorf("findings row after keeping = %s, answer = %s", got, want)
	}

	raw.Exec(t, `DELETE FROM dashboards WHERE id = $1`, board.ID)
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM findings WHERE id = $1`, finding); n != 1 {
		t.Errorf("findings rows after the dashboard went = %d, want the kept answer to stay", n)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM threads WHERE finding_id = $1`, finding); n != 1 {
		t.Errorf("threads of the kept answer after the dashboard went = %d, want its discussion to stay", n)
	}
}
