package subject

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

const (
	Home  Kind = "home"
	Agent Kind = "agent"
)

type Deletion struct {
	annotation pgtype.UUID
}

// Deleting is called before a dashboard, observation or saved agent is deleted and Done after it, in the same
// transaction. It deletes the subject's shared conversations (a dashboard's proposals' too) with their messages,
// reactions and read marks before the subject's delete cascades away the anchored messages and unlinks the rest.
// Private chats about the subject stay.
func Deleting(ctx context.Context, q *dbsqlc.Queries, kind Kind, id pgtype.UUID) (Deletion, error) {
	if _, err := q.DeleteSharedConversationsOfSubject(ctx, dbsqlc.DeleteSharedConversationsOfSubjectParams{SubjectKind: string(kind), SubjectID: id}); err != nil {
		return Deletion{}, fmt.Errorf("delete the conversations of the deleted subject: %w", err)
	}
	return Deletion{}, nil
}

// DeletingAnnotation is Deleting for an annotation, whose threads live in its dashboard's conversation (or
// Home's), which stays: Done deletes only the messages of its threads.
func DeletingAnnotation(ctx context.Context, q *dbsqlc.Queries, dashboard pgtype.UUID) (Deletion, error) {
	kind := Home
	if dashboard.Valid {
		kind = Dashboard
	}
	conversation, err := q.GetSharedConversation(ctx, dbsqlc.GetSharedConversationParams{SubjectKind: string(kind), SubjectID: dashboard})
	if errors.Is(err, pgx.ErrNoRows) {
		return Deletion{}, nil
	}
	if err != nil {
		return Deletion{}, fmt.Errorf("find the conversation of the deleted annotation: %w", err)
	}
	return Deletion{annotation: conversation}, nil
}

func (d Deletion) Done(ctx context.Context, q *dbsqlc.Queries) error {
	if !d.annotation.Valid {
		return nil
	}
	if err := q.DeleteMessagesOfDeletedThreads(ctx, d.annotation); err != nil {
		return fmt.Errorf("delete the messages of the deleted threads: %w", err)
	}
	return nil
}
