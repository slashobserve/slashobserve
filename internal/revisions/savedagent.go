package revisions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/httpapi"
)

type SavedAgentRefusal struct{ Message string }

func (e *SavedAgentRefusal) Error() string { return e.Message }

type SavedAgents interface {
	Admit(ctx context.Context, agentID string) error
}

func WithSavedAgents(g SavedAgents) Option {
	return func(s *Service) { s.savedAgents = g }
}

const savedAgentRefusedCode = "saved_agent_refused"

func (s *Service) admitSavedAgent(ctx context.Context, row dbsqlc.AgentRequest) (refused *outcome, retry error) {
	agent := decodeScope(row.Scope).Agent
	if agent == nil || s.savedAgents == nil {
		return nil, nil
	}
	err := s.savedAgents.Admit(ctx, agent.ID)
	var refusal *SavedAgentRefusal
	switch {
	case errors.As(err, &refusal):
		return &outcome{message: refusal.Message, code: savedAgentRefusedCode, failure: FailureRequesterForbidden}, nil
	case err != nil:
		return nil, err
	}
	return nil, nil
}

type SavedAgentRun struct {
	ID          string
	State       State
	CreatedAt   time.Time
	FinishedAt  *time.Time
	FailureCode string
}

func (s *Service) SavedAgentRuns(ctx context.Context, agentID string, limit int) ([]SavedAgentRun, error) {
	rows, err := s.db.Queries().ListSavedAgentRuns(ctx, dbsqlc.ListSavedAgentRunsParams{AgentID: agentID, RowLimit: httpapi.Int32(limit)})
	if err != nil {
		return nil, fmt.Errorf("list the runs of a saved agent: %w", err)
	}
	out := make([]SavedAgentRun, len(rows))
	for i, row := range rows {
		out[i] = SavedAgentRun{ID: row.ID.String(), State: State(row.State), CreatedAt: row.CreatedAt.Time, FinishedAt: optionalTime(row.FinishedAt), FailureCode: row.FailureCode.String}
	}
	return out, nil
}
