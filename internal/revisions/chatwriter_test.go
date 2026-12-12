package revisions

import (
	"context"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

type chatWriter struct{}

func (chatWriter) OpenChat(ctx context.Context, q *dbsqlc.Queries, chat ChatOpening) error {
	err := q.InsertChatConversation(ctx, dbsqlc.InsertChatConversationParams{
		ID: chat.ID, OwnerKind: chat.OwnerKind, OwnerID: chat.OwnerID,
		DashboardID: chat.DashboardID, ObservationID: chat.ObservationID, ProposalID: chat.ProposalID, AgentID: chat.AgentID, Scope: chat.Scope,
	})
	if err != nil {
		return err
	}
	_, err = q.CreateChat(ctx, dbsqlc.CreateChatParams{
		ID: chat.ID, OwnerKind: chat.OwnerKind, OwnerID: chat.OwnerID,
		DashboardID: chat.DashboardID, ObservationID: chat.ObservationID, Scope: chat.Scope,
	})
	return err
}

func (chatWriter) RunEnded(context.Context, *dbsqlc.Queries, Run) error { return nil }

func (chatWriter) AgentAsked(context.Context, *dbsqlc.Queries, Run, string) error { return nil }

func (chatWriter) RetryReplies(context.Context, *dbsqlc.Queries) ([]Run, error) { return nil, nil }

func (chatWriter) AbandonReplies(context.Context, *dbsqlc.Queries) (int64, error) { return 0, nil }
