package conversations

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func mirrorCreateThread(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.CreateThreadParams) (dbsqlc.Thread, error) {
	row, err := q.CreateThread(ctx, params)
	if err != nil {
		return dbsqlc.Thread{}, fmt.Errorf("create thread: %w", err)
	}
	return row, nil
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
	return mentionWriteError(q.InsertMention(ctx, params))
}

const a2aMentionForeignKey = "thread_mentions_a2a_agent_id_fkey"

func mentionWriteError(err error) error {
	if db.ViolatedForeignKey(err) == a2aMentionForeignKey {
		return errInvalidMention
	}
	return err
}

func mirrorDeleteThread(ctx context.Context, q *dbsqlc.Queries, thread pgtype.UUID) error {
	return q.DeleteThread(ctx, thread)
}

func mirrorDeleteMessage(ctx context.Context, q *dbsqlc.Queries, message pgtype.UUID) error {
	return q.DeleteMessage(ctx, message)
}
