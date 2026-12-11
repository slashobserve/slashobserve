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

func (s *Service) resolveAgentRows(ctx context.Context, q *dbsqlc.Queries, parsed []Mention) ([]Mention, error) {
	out := make([]Mention, 0, len(parsed))
	seen := map[string]bool{}
	for _, m := range parsed {
		if m.AgentRowID.Valid {
			resolved, err := mentionOfAgentRow(ctx, q, m)
			if err != nil {
				return nil, err
			}
			m = resolved
		}
		if key := m.Kind() + ":" + m.RefID(); !seen[key] {
			seen[key] = true
			out = append(out, m)
		}
	}
	return out, nil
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
	return row.Name, nil
}

func assigneeOfRow(ctx context.Context, q *dbsqlc.Queries, id pgtype.UUID) (revisions.Assignee, bool, error) {
	row, err := q.MentionableAgentRow(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return revisions.Assignee{}, false, nil
	}
	if err != nil {
		return revisions.Assignee{}, false, fmt.Errorf("read the asked agent: %w", err)
	}
	switch {
	case row.Observer:
		return revisions.Assignee{Kind: revisions.AssignBuiltin}, true, nil
	case row.GrantID.Valid:
		return revisions.Assignee{Kind: revisions.AssignGrant, ID: row.GrantID}, true, nil
	case row.ServiceAccountID.Valid:
		return revisions.Assignee{Kind: revisions.AssignServiceAccount, ID: row.ServiceAccountID}, true, nil
	case row.A2a:
		return revisions.Assignee{Kind: revisions.AssignA2A, ID: id}, true, nil
	}
	return revisions.Assignee{}, false, nil
}

func (r *ask) withAgentRowResolved(q *dbsqlc.Queries, recipient Recipient) (Recipient, error) {
	if recipient.Agent == nil || recipient.Agent.Kind != assignAgentRow {
		return recipient, nil
	}
	resolved, found, err := assigneeOfRow(r.ctx, q, recipient.Agent.ID)
	if err != nil {
		return Recipient{}, err
	}
	if !found {
		return Recipient{}, errInvalidMention
	}
	return asking(resolved, recipient.Sticky, r.asks.queue.BuiltIn(r.ctx)), nil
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
