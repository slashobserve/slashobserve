package runsession

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/agent/tools"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

type prior struct {
	Agent     *tools.AgentState      `json:"agent_state"`
	Ledger    []revisions.Hypothesis `json:"ledger,omitempty"`
	Reactions int                    `json:"reactions,omitempty"`
}

func priorSession(ctx context.Context, q *dbsqlc.Queries, id pgtype.UUID, attempt int32) (prior, error) {
	raw, err := q.GetPriorRunSession(ctx, dbsqlc.GetPriorRunSessionParams{ID: id, Attempt: attempt})
	if errors.Is(err, pgx.ErrNoRows) {
		return prior{}, nil
	}
	if err != nil {
		return prior{}, fmt.Errorf("get the prior run session: %w", err)
	}
	var p prior
	if err := json.Unmarshal(raw, &p); err != nil {
		return prior{}, fmt.Errorf("decode the prior run session: %w", err)
	}
	return p, nil
}

// continuedFrom seeds the first session of an investigation that continues or resumes another, or of a chat question that resumes one with no build, with that run's last agent state and ledger, so the agent picks up where it stopped.
func continuedFrom(ctx context.Context, q *dbsqlc.Queries, id pgtype.UUID, into *State) error {
	raw, err := q.GetContinuedRunSession(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get the continued run's session: %w", err)
	}
	var p prior
	if err := json.Unmarshal(raw, &p); err != nil {
		return fmt.Errorf("decode the continued run's session: %w", err)
	}
	p.seed(into)
	return nil
}

// A build continue restarts from its build alone; a resumed chat question has none, so it starts from what the failed run read.
func seedsFromContinued(source revisions.Source, build *tools.BuildProgress) bool {
	return source == revisions.SourceInvestigate || build == nil
}

func (p prior) seed(into *State) {
	if p.Agent != nil && (!isNull(p.Agent.Session) || !isNull(p.Agent.Carry)) {
		into.Agent = &tools.AgentState{Session: p.Agent.Session, Carry: p.Agent.Carry, Continued: true}
	}
	if len(p.Ledger) > 0 {
		into.Ledger = p.Ledger
	}
}

func (p prior) carried() *tools.AgentState {
	if p.Agent == nil || isNull(p.Agent.Carry) {
		return nil
	}
	return &tools.AgentState{Carry: p.Agent.Carry}
}

func isNull(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null"))
}
