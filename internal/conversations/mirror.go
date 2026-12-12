package conversations

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func mirrorCreateThread(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.CreateThreadParams) (dbsqlc.ThreadRoot, error) {
	row, err := q.CreateThread(ctx, params)
	if err != nil {
		return dbsqlc.ThreadRoot{}, fmt.Errorf("create thread: %w", err)
	}
	return dbsqlc.ThreadRoot(row), nil
}

func mirrorCreateMessage(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.CreateMessageParams) error {
	_, err := q.CreateMessage(ctx, params)
	return err
}

func mirrorRunReply(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.InsertRunReplyParams) error {
	_, err := q.InsertRunReply(ctx, params)
	return err
}

func mirrorEditMessage(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.EditMessageParams) error {
	_, err := q.EditMessage(ctx, params)
	return err
}

func mirrorSetStatus(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.SetThreadStatusParams) (dbsqlc.ThreadRoot, error) {
	row, err := q.SetThreadStatus(ctx, params)
	return dbsqlc.ThreadRoot(row), err
}

func mirrorSetAgent(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.SetThreadAgentParams) (dbsqlc.ThreadRoot, error) {
	row, err := q.SetThreadAgent(ctx, params)
	return dbsqlc.ThreadRoot(row), err
}

func mirrorRefusal(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.SetMessageRunRefusalParams) error {
	return q.SetMessageRunRefusal(ctx, params)
}

func mirrorDeleteThread(ctx context.Context, q *dbsqlc.Queries, thread pgtype.UUID) error {
	return q.DeleteThread(ctx, thread)
}

func mirrorDeleteMessage(ctx context.Context, q *dbsqlc.Queries, message pgtype.UUID) error {
	return q.DeleteMessage(ctx, message)
}
