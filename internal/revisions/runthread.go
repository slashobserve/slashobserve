package revisions

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

type namedThreadKey struct{}

func namedThread(ctx context.Context) priorThread {
	thread, _ := ctx.Value(namedThreadKey{}).(priorThread)
	return thread
}

func (s *Service) inNamedThread(ctx context.Context, req *StartRequest) (context.Context, error) {
	if req.ThreadID == nil {
		return ctx, nil
	}
	id, err := uuidField("thread_id", req.ThreadID)
	if err != nil {
		return ctx, err
	}
	if req.NewChat != nil && *req.NewChat {
		return ctx, refused("thread_id needs a chat that already exists; leave out new_chat")
	}
	chat, err := s.db.Queries().GetChatThreadRoot(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ctx, refused("thread_id must be the id of a top-level message in a chat")
	}
	if err != nil {
		return ctx, fmt.Errorf("read the thread's chat: %w", err)
	}
	if req.ChatID != nil {
		given, err := uuidField("chat_id", req.ChatID)
		if err != nil {
			return ctx, err
		}
		if given != chat {
			return ctx, refused("thread_id is not a thread of chat_id")
		}
	}
	chatID := chat.String()
	req.ChatID = &chatID
	return context.WithValue(ctx, namedThreadKey{}, priorThread{id: id, chat: chat}), nil
}
