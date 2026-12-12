package conversations

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

const (
	agentAuthorKind  = "agent"
	maxQuestionRunes = 4000
)

var askedNamespace = uuid.NewSHA1(uuid.NameSpaceURL, []byte("slashobserve.com/agent-asked"))

func (r *Runs) AgentAsked(ctx context.Context, q *dbsqlc.Queries, run revisions.Run, question string) error {
	if !run.ConversationID.Valid || !run.ThreadID.Valid {
		return nil
	}
	name, err := q.GetAssigneeName(ctx, dbsqlc.GetAssigneeNameParams{Kind: run.AssignedKind, ID: run.AssignedID})
	if err != nil {
		return fmt.Errorf("read the agent that asked: %w", err)
	}
	stamp, err := q.NewMessageStamp(ctx)
	if err != nil {
		return fmt.Errorf("stamp message: %w", err)
	}
	clientID := uuid.NewSHA1(askedNamespace, fmt.Appendf(nil, "%s/%d", run.ID, run.ClaimEpoch))
	_, err = q.InsertThreadMessage(ctx, dbsqlc.InsertThreadMessageParams{
		ID:             stamp.ID,
		ConversationID: run.ConversationID,
		ThreadID:       run.ThreadID,
		AuthorKind:     agentAuthorKind,
		AuthorID:       run.AssignedID,
		AuthorName:     name,
		Body:           clip(question, maxQuestionRunes),
		Refs:           []byte("{}"),
		ClientID:       pgtype.Text{String: clientID.String(), Valid: true},
		CreatedAt:      stamp.At,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("write the agent's question: %w", err)
	}
	if err := q.TouchThread(ctx, dbsqlc.TouchThreadParams{At: stamp.At, RootID: run.ThreadID, ConversationID: run.ConversationID}); err != nil {
		return fmt.Errorf("touch conversation: %w", err)
	}
	return nil
}
