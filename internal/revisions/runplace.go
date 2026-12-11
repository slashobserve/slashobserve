package revisions

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/conversations/place"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func placeChatTurn(ctx context.Context, q *dbsqlc.Queries, p newRun, origin string, message pgtype.UUID) (pgtype.UUID, error) {
	req := place.Request{
		Kind:       place.Kind(p.kind),
		Intent:     place.Intent(p.intent),
		Origin:     place.Origin(origin),
		Visibility: place.Private,
		ChatID:     p.chat.String(),
		MessageID:  message.String(),
	}
	if p.thread.Valid {
		req.ThreadID, req.ThreadChatID = p.thread.String(), req.ChatID
	}
	at, err := place.For(req)
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("place the run: %w", err)
	}
	if at.Inline() {
		return pgtype.UUID{}, nil
	}
	root, err := uuid.Parse(at.Root)
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("thread root id: %w", err)
	}
	thread := pgtype.UUID{Bytes: root, Valid: true}
	if thread == message {
		return thread, nil
	}
	if err := q.PutChatTurnInThread(ctx, dbsqlc.PutChatTurnInThreadParams{ID: message, ThreadID: thread}); err != nil {
		return pgtype.UUID{}, fmt.Errorf("put the chat turn in its thread: %w", err)
	}
	return thread, nil
}

func againThread(row Run, by auth.Principal) pgtype.UUID {
	if againChat(row, by).mode != sameChat {
		return pgtype.UUID{}
	}
	return row.ThreadID
}
