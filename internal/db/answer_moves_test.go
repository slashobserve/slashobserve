package db_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func TestMovingAnAnswerIntoAndOutOfAnObservationChangesOnlyItsRunOutput(t *testing.T) {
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
	finding := pgUUID(t, rawScalar[string](t, raw, `INSERT INTO findings (workspace_id, answer_id, agent_request_id, dashboard_id, title, markdown, time_from, time_to, created_by_kind, created_by_id, created_by_name)
		VALUES ($1, $2, $2, $3, 'Cause', 'text', now() - interval '1 hour', now(), 'user', $4, 'Ada') RETURNING id::text`, w.aID, run.ID, board.ID, w.user))
	raw.Exec(t, dbtest.AnswersOfFindings)
	answer := func() string {
		return rawScalar[string](t, raw, `SELECT coalesce(observation_id::text, '-') || '/' || (kept_at IS NOT NULL)::text FROM run_answers WHERE id = $1`, finding)
	}
	mirror := func() string {
		return rawScalar[string](t, raw, `SELECT coalesce(observation_id::text, '-') || '/' || (kept_at IS NOT NULL)::text FROM findings WHERE id = $1`, finding)
	}
	observation := rawScalar[string](t, raw, `SELECT $1::uuid::text`, obs.ID)
	attached, kept := observation+"/false", observation+"/true"

	if n, err := q.SetFindingObservation(w.a, dbsqlc.SetFindingObservationParams{ID: finding, ObservationID: obs.ID}); err != nil || n != 1 {
		t.Fatalf("attaching the answer = %d, %v", n, err)
	}
	if got := answer(); got != attached {
		t.Errorf("answer after attaching = %s, want %s", got, attached)
	}
	if n, err := q.UnsetFindingObservation(w.a, dbsqlc.UnsetFindingObservationParams{AgentRequestID: run.ID, ObservationID: obs.ID}); err != nil || n != 1 {
		t.Fatalf("detaching the answer = %d, %v", n, err)
	}
	if got := answer(); got != "-/false" {
		t.Errorf("answer after detaching = %s", got)
	}
	if err := q.KeepFindingInObservation(w.a, dbsqlc.KeepFindingInObservationParams{ID: finding, ObservationID: obs.ID}); err != nil {
		t.Fatal(err)
	}
	if got := answer(); got != kept {
		t.Errorf("answer after keeping = %s, want %s", got, kept)
	}
	if n, err := q.UnsetFindingObservation(w.a, dbsqlc.UnsetFindingObservationParams{AgentRequestID: run.ID, ObservationID: obs.ID}); err != nil || n != 0 {
		t.Errorf("detaching a kept answer = %d, %v, want it to stay", n, err)
	}
	if got := mirror(); got != "-/false" {
		t.Errorf("the findings row = %s, want it untouched", got)
	}
}
