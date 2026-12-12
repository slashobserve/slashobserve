package conversations

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

var errA2AUnavailable = errors.New("the A2A agent cannot take runs now")

type A2AAgents interface {
	MayRunA2A(ctx context.Context, by auth.Principal, id pgtype.UUID) (bool, error)
	A2ARunScope(ctx context.Context, by auth.Principal, id pgtype.UUID) (revisions.AgentScope, bool, error)
}

func (s *Service) A2AAgentsWith(agents A2AAgents) {
	s.a2a = agents
}

type agentRows map[pgtype.UUID]Mention

func (s *Service) agentRowsOf(ctx context.Context, q *dbsqlc.Queries, parsed Mentions) (agentRows, error) {
	rows := agentRows{}
	for _, m := range parsed {
		if !m.AgentRowID.Valid {
			continue
		}
		resolved, err := mentionOfAgentRow(ctx, q, m)
		if err != nil {
			return nil, err
		}
		rows[m.AgentRowID] = resolved
	}
	return rows, nil
}

func (rows agentRows) resolve(parsed Mentions) Mentions {
	out := make(Mentions, 0, len(parsed))
	seen := map[string]bool{}
	for _, m := range parsed {
		if resolved, ok := rows[m.AgentRowID]; ok && m.AgentRowID.Valid {
			m = resolved
		}
		if key := m.Kind() + ":" + m.RefID(); !seen[key] {
			seen[key] = true
			out = append(out, m)
		}
	}
	return out
}

func (r *ask) mentionsOf(q *dbsqlc.Queries, body string) (Mentions, agentRows, error) {
	parsed, err := ParseMentions(body)
	if err != nil {
		return nil, nil, err
	}
	rows, err := r.asks.service.agentRowsOf(r.ctx, q, parsed)
	if err != nil {
		return nil, nil, err
	}
	return rows.resolve(parsed), rows, nil
}

func mentionOfAgentRow(ctx context.Context, q *dbsqlc.Queries, m Mention) (Mention, error) {
	row, err := q.MentionableAgentRow(ctx, m.AgentRowID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Mention{}, errInvalidMention
	}
	if err != nil {
		return Mention{}, fmt.Errorf("read the mentioned agent: %w", err)
	}
	switch {
	case row.Observer:
		return Mention{Agent: AgentObserve, Name: m.Name}, nil
	case row.GrantID.Valid:
		return Mention{GrantID: row.GrantID, Name: m.Name}, nil
	case row.ServiceAccountID.Valid:
		return Mention{ServiceAccountID: row.ServiceAccountID, Name: m.Name}, nil
	case row.A2a:
		return Mention{A2AAgentID: m.AgentRowID, Name: m.Name}, nil
	}
	return Mention{}, errInvalidMention
}

func (s *Service) mentionableA2A(ctx context.Context, q *dbsqlc.Queries, by auth.Principal, m Mention) (string, error) {
	if s.a2a == nil {
		return "", errInvalidMention
	}
	may, err := s.a2a.MayRunA2A(ctx, by, m.A2AAgentID)
	if err != nil {
		return "", fmt.Errorf("check who may run the mentioned A2A agent: %w", err)
	}
	if !may {
		return "", errInvalidMention
	}
	row, err := q.MentionableAgentRow(ctx, m.A2AAgentID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !row.A2a {
		return "", errInvalidMention
	}
	if err != nil {
		return "", fmt.Errorf("read the mentioned A2A agent: %w", err)
	}
	if _, err := q.LockMentionedA2AAgent(ctx, m.A2AAgentID); errors.Is(err, pgx.ErrNoRows) {
		return "", errInvalidMention
	} else if err != nil {
		return "", fmt.Errorf("lock the mentioned A2A agent: %w", err)
	}
	return row.Name, nil
}

func (r *ask) withA2AScope(agent revisions.Assignee) (context.Context, error) {
	if agent.Kind != revisions.AssignA2A {
		return r.ctx, nil
	}
	if r.asks.service.a2a == nil {
		return nil, errA2AUnavailable
	}
	scope, ok, err := r.asks.service.a2a.A2ARunScope(r.ctx, r.by, agent.ID)
	if err != nil {
		return nil, fmt.Errorf("read the A2A agent's scope: %w", err)
	}
	if !ok {
		return nil, errA2AUnavailable
	}
	return revisions.WithAgent(r.ctx, scope), nil
}
