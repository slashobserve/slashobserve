package conversations

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func mirrorCreateThread(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.CreateThreadParams) (dbsqlc.Thread, error) {
	row, err := q.CreateThread(ctx, params)
	if err != nil {
		return dbsqlc.Thread{}, fmt.Errorf("create thread: %w", err)
	}
	return row, nil
}

func mirrorCreateMessage(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.CreateMessageParams) (dbsqlc.ThreadMessage, error) {
	return q.CreateMessage(ctx, params)
}

func mirrorRunReply(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.InsertRunReplyParams) (dbsqlc.ThreadMessage, error) {
	return q.InsertRunReply(ctx, params)
}

func mirrorEditMessage(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.EditMessageParams) (dbsqlc.ThreadMessage, error) {
	return q.EditMessage(ctx, params)
}

func mirrorSetStatus(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.SetThreadStatusParams) (dbsqlc.Thread, error) {
	return q.SetThreadStatus(ctx, params)
}

func mirrorSetAgent(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.SetThreadAgentParams) (dbsqlc.Thread, error) {
	return q.SetThreadAgent(ctx, params)
}

func mirrorRefusal(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.SetMessageRunRefusalParams) error {
	return q.SetMessageRunRefusal(ctx, params)
}

func mirrorClearMentions(ctx context.Context, q *dbsqlc.Queries, message pgtype.UUID) error {
	return q.DeleteMentions(ctx, message)
}

func mirrorMention(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.InsertMentionParams) error {
	return q.InsertMention(ctx, params)
}

func mirrorDeleteThread(ctx context.Context, q *dbsqlc.Queries, thread pgtype.UUID) error {
	return q.DeleteThread(ctx, thread)
}

func mirrorDeleteMessage(ctx context.Context, q *dbsqlc.Queries, message pgtype.UUID) error {
	return q.DeleteMessage(ctx, message)
}

func mirrorDeleteShared(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.DeleteSharedMessagesParams) ([]pgtype.UUID, error) {
	return q.DeleteSharedMessages(ctx, params)
}
