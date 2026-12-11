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

type runPlace struct {
	conversation, message, thread pgtype.UUID
}

func placeRun(ctx context.Context, q *dbsqlc.Queries, p newRun, id, requesterID pgtype.UUID, origin string) (runPlace, error) {
	switch post, posted := postFrom(ctx); {
	case p.chat.Valid:
		message, err := insertChatTurn(ctx, q, id, p, requesterID)
		if err != nil {
			return runPlace{}, err
		}
		thread, err := placeChatTurn(ctx, q, p, origin, message)
		return runPlace{conversation: p.chat, message: message, thread: thread}, err
	case posted:
		message, thread, err := insertPost(ctx, q, post, p, origin, requesterID)
		return runPlace{conversation: post.ConversationID, message: message, thread: thread}, err
	case p.thread.conversation.Valid:
		return runPlace{conversation: p.thread.conversation, message: p.thread.message, thread: p.thread.id}, nil
	}
	return runPlace{}, nil
}

func placeChatTurn(ctx context.Context, q *dbsqlc.Queries, p newRun, origin string, message pgtype.UUID) (pgtype.UUID, error) {
	req := place.Request{
		Kind:       place.Kind(p.kind),
		Intent:     place.Intent(p.intent),
		Origin:     place.Origin(origin),
		Visibility: place.Private,
		ChatID:     p.chat.String(),
		MessageID:  message.String(),
	}
	thread := p.thread
	if !thread.id.Valid {
		thread = namedThread(ctx)
	}
	if thread.id.Valid && thread.chat == p.chat {
		req.ThreadID, req.ThreadChatID = thread.id.String(), thread.chat.String()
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
	rooted := pgtype.UUID{Bytes: root, Valid: true}
	if rooted == message {
		return rooted, nil
	}
	if err := q.PutChatTurnInThread(ctx, dbsqlc.PutChatTurnInThreadParams{ID: message, ThreadID: rooted}); err != nil {
		return pgtype.UUID{}, fmt.Errorf("put the chat turn in its thread: %w", err)
	}
	return rooted, nil
}

type ThreadPlace struct {
	Conversation, Message, Thread pgtype.UUID
}

func (p InvestigateParams) threadOf() priorThread {
	if p.Place.Conversation.Valid {
		return priorThread{id: p.Place.Thread, conversation: p.Place.Conversation, message: p.Place.Message}
	}
	return p.thread
}

type priorThread struct {
	id, chat              pgtype.UUID
	conversation, message pgtype.UUID
}

func againThread(row Run, by auth.Principal) priorThread {
	switch {
	case againChat(row, by).mode == sameChat:
		return priorThread{id: row.ThreadID, chat: row.ChatID}
	case !row.ChatID.Valid && row.ConversationID.Valid && row.ThreadID.Valid && row.MessageID.Valid:
		return priorThread{id: row.ThreadID, conversation: row.ConversationID, message: row.MessageID}
	}
	return priorThread{}
}
