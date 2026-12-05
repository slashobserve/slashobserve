package revisions

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
)

type guardFunc func(ctx context.Context, agentID string) error

func (f guardFunc) Admit(ctx context.Context, agentID string) error { return f(ctx, agentID) }

func (w *world) startAgentRun(by auth.Principal, obs pgtype.UUID, agent AgentScope) Started {
	w.t.Helper()
	prompt, kind, observation := "Watch checkout for errors.", KindInvestigate, obs.String()
	started, err := w.svc.Start(WithAgent(w.t.Context(), agent), by, StartRequest{Prompt: &prompt, Kind: &kind, ObservationID: &observation})
	if err != nil {
		w.t.Fatal(err)
	}
	return started
}

func TestASavedAgentRunCarriesItsLimitsFromTheQueueToTheClaimAndTheRunView(t *testing.T) {
	t.Parallel()
	var asked []string
	fake := &observationsFake{open: func(in RunObservationOpen) (pgtype.UUID, error) { return in.ObservationID, nil }}
	w := newWorld(t, WithObservations(fake))
	w.svc.SavedAgentsWith(guardFunc(func(_ context.Context, id string) error {
		asked = append(asked, id)
		return nil
	}))
	ed := w.user("Ed", auth.RoleEditor)
	obs := w.observation(pgtype.UUID{}, ed)
	agent := AgentScope{ID: "agent-1", Name: "Checkout watcher", Tools: []string{"query_range"}, FolderIDs: []string{"6f1b2f2e-0000-4000-8000-000000000001"}, CostCapUSD: 2}

	started := w.startAgentRun(ed, obs, agent)
	claimed := w.claim(builtin)
	if claimed.Request.ID != started.ID.String() || !reflect.DeepEqual(claimed.Request.SavedAgent, &agent) {
		t.Errorf("claimed saved agent %+v, want %+v", claimed.Request.SavedAgent, agent)
	}
	if !reflect.DeepEqual(asked, []string{"agent-1"}) {
		t.Errorf("the guard was asked about %v at claim, want agent-1 once", asked)
	}
	scope, _ := w.get(ed, started.ID.String())["scope"].(map[string]any)
	if got, _ := scope["saved_agent"].(map[string]any); got["id"] != "agent-1" || got["name"] != "Checkout watcher" {
		t.Errorf("the run's scope shows %v, want the agent it ran for", scope)
	}
	runs, err := w.svc.SavedAgentRuns(t.Context(), "agent-1", 5)
	if err != nil || len(runs) != 1 || runs[0].ID != started.ID.String() || runs[0].State != StateRunning {
		t.Errorf("runs of the agent: %+v %v", runs, err)
	}
	if other, err := w.svc.SavedAgentRuns(t.Context(), "agent-2", 5); err != nil || len(other) != 0 {
		t.Errorf("runs of another agent: %+v %v", other, err)
	}
}

func TestAClaimEndsTheRunOfASavedAgentThatMayNoLongerRun(t *testing.T) {
	t.Parallel()
	verdict := &SavedAgentRefusal{Message: "its owner can no longer read datasource loki"}
	var err error = verdict
	fake := &observationsFake{open: func(in RunObservationOpen) (pgtype.UUID, error) { return in.ObservationID, nil }}
	w := newWorld(t, WithObservations(fake))
	w.svc.SavedAgentsWith(guardFunc(func(context.Context, string) error { return err }))
	ed := w.user("Ed", auth.RoleEditor)
	obs := w.observation(pgtype.UUID{}, ed)

	refused := w.startAgentRun(ed, obs, AgentScope{ID: "agent-1", Name: "a"})
	w.noClaim(builtin)
	got := w.get(ed, refused.ID.String())
	if got["state"] != "failed" || got["failure_code"] != string(FailureRequesterForbidden) || got["error"] != verdict.Message {
		t.Errorf("a refused saved agent run = %v", got)
	}

	err = errors.New("agent store at 10.0.0.9 down")
	pending := w.startAgentRun(ed, obs, AgentScope{ID: "agent-1", Name: "a"})
	w.noClaim(builtin)
	if row := w.row(pending.ID.String()); row.State != "queued" || row.CheckFailures != 1 {
		t.Errorf("a failed check left the run %s with %d check failures, want queued with 1", row.State, row.CheckFailures)
	}
	err = nil
	if again := w.claim(builtin); again.Request.ID != pending.ID.String() {
		t.Errorf("claimed %s, want the run that waited", again.Request.ID)
	}
}
