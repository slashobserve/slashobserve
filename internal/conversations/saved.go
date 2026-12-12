package conversations

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/slashobserve/slashobserve/internal/agentsview"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func (s *Service) mayRunSaved(ctx context.Context, by auth.Principal, m Mention) (bool, error) {
	if s.choices == nil {
		return false, nil
	}
	may, err := s.choices.MayChoose(ctx, by, nil, agentsview.PurposeCommentAgent, m.SavedAgentID)
	if err != nil {
		return false, fmt.Errorf("check who may run the mentioned saved agent: %w", err)
	}
	return may, nil
}

func (s *Service) mentionableSaved(ctx context.Context, q *dbsqlc.Queries, by auth.Principal, m Mention, lock bool) (string, error) {
	may, err := s.mayRunSaved(ctx, by, m)
	if err != nil {
		return "", err
	}
	if !may {
		return "", errInvalidMention
	}
	row, err := readMentionedAgent(ctx, q, m.SavedAgentID, lock)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !row.saved {
		return "", errInvalidMention
	}
	if err != nil {
		return "", fmt.Errorf("read the mentioned saved agent: %w", err)
	}
	return row.name, nil
}

func (r *ask) savedReach(q *dbsqlc.Queries, agent revisions.Assignee) (reach, error) {
	row, err := q.MentionableAgentRow(r.ctx, agent.ID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && !row.Saved {
		return reachGone, nil
	}
	if err != nil {
		return reachGone, fmt.Errorf("read the thread's agent: %w", err)
	}
	may, err := r.asks.service.mayRunSaved(r.ctx, r.by, Mention{SavedAgentID: agent.ID})
	if err != nil {
		return reachGone, err
	}
	if !may {
		return reachNotYours, nil
	}
	return reachable, nil
}
