package subject

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

const Home Kind = "home"

type Deletion struct {
	conversation pgtype.UUID
	dropMessages bool
}

// Deleting is called before a dashboard or observation is deleted and Done after it, in the same transaction.
// The delete cascades the old thread rows away; Done drops their thread_id_map rows and keeps the messages,
// whose conversation outlives its subject.
func Deleting(ctx context.Context, q *dbsqlc.Queries, kind Kind, id pgtype.UUID) (Deletion, error) {
	return deletion(ctx, q, kind, id, false)
}

// DeletingAnnotation is Deleting for an annotation, whose threads live in its dashboard's conversation (or
// Home's), which stays: Done deletes their messages too.
func DeletingAnnotation(ctx context.Context, q *dbsqlc.Queries, dashboard pgtype.UUID) (Deletion, error) {
	kind := Home
	if dashboard.Valid {
		kind = Dashboard
	}
	return deletion(ctx, q, kind, dashboard, true)
}

func deletion(ctx context.Context, q *dbsqlc.Queries, kind Kind, id pgtype.UUID, dropMessages bool) (Deletion, error) {
	conversation, err := q.GetSharedConversation(ctx, dbsqlc.GetSharedConversationParams{SubjectKind: string(kind), SubjectID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Deletion{}, nil
	}
	if err != nil {
		return Deletion{}, fmt.Errorf("find the conversation of the deleted subject: %w", err)
	}
	return Deletion{conversation: conversation, dropMessages: dropMessages}, nil
}

func (d Deletion) Done(ctx context.Context, q *dbsqlc.Queries) error {
	var err error
	switch {
	case !d.conversation.Valid:
		return nil
	case d.dropMessages:
		err = q.DeleteMessagesOfDeletedThreads(ctx, d.conversation)
	default:
		err = q.DeleteMapOfDeletedThreads(ctx, d.conversation)
	}
	if err != nil {
		return fmt.Errorf("forget the deleted threads: %w", err)
	}
	return nil
}
