package conversations

import (
	"context"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

type Runs struct{}

func NewRuns() *Runs {
	return &Runs{}
}

func (r *Runs) RunEnded(ctx context.Context, q *dbsqlc.Queries, run revisions.Run) error {
	if !run.ThreadMessageID.Valid {
		return nil
	}
	return replyForRun(ctx, q, run, run.ThreadMessageID)
}
