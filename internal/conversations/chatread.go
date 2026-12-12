package conversations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/conversations/digest"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/objects"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

const (
	DefaultChatMessages = 50
	MaxChatMessages     = 200
)

var (
	ErrChatsUnreadable = errors.New("chat messages are not readable here")
	ErrInvalidCursor   = errors.New("cursor is not one this list issued")
)

type ChatGate interface {
	Chat(ctx context.Context, by auth.Principal, id pgtype.UUID) (revisions.Chat, []revisions.Run, error)
	RecordSharedChatView(ctx context.Context, id pgtype.UUID)
}

func (s *Service) ReadChatsWith(gate ChatGate) {
	s.chats = gate
}

type ChatMessagesPage struct {
	ChatID     string
	ReadOnly   bool
	Messages   []ChatMessage
	NextCursor string
	Total      int
}

type ChatMessage struct {
	ID        string
	Kind      string
	Body      string
	Author    actor.Actor
	CreatedAt time.Time
	EditedAt  *time.Time
	Context   json.RawMessage
	Run       *ChatMessageRun
	Thread    *ChatMessageThread
}

type ChatMessageRun struct {
	ID    string
	Kind  string
	State string
}

type ChatMessageThread struct {
	Replies     int
	LastReplyAt *time.Time
	ResolvedAt  *time.Time
	Digest      *digest.Digest
}

func (s *Service) ChatMessages(ctx context.Context, by auth.Principal, chatID pgtype.UUID, limit int, cursor string) (ChatMessagesPage, error) {
	if s.chats == nil {
		return ChatMessagesPage{}, ErrChatsUnreadable
	}
	before, ok := httpapi.DecodeTimeCursor(cursor)
	if !ok {
		return ChatMessagesPage{}, ErrInvalidCursor
	}
	readOnly, err := s.readableChatMessages(ctx, by, chatID)
	if err != nil {
		return ChatMessagesPage{}, err
	}
	limit = min(max(limit, 1), MaxChatMessages)
	params := dbsqlc.ListChatMessagesParams{ConversationID: chatID, RowLimit: httpapi.Int32(limit + 1)}
	if before != nil {
		params.BeforeAt = pgtype.Timestamptz{Time: before.Time, Valid: true}
		params.BeforeID = before.ID
	}
	rows, err := s.db.Queries().ListChatMessages(ctx, params)
	if err != nil {
		return ChatMessagesPage{}, fmt.Errorf("list chat messages: %w", err)
	}
	page := ChatMessagesPage{ChatID: chatID.String(), ReadOnly: readOnly, Messages: make([]ChatMessage, 0, min(len(rows), limit))}
	if len(rows) > 0 {
		page.Total = int(rows[0].Total)
	}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		page.NextCursor = httpapi.EncodeTimeCursor(last.CreatedAt.Time, last.ID.String())
	}
	authors := make([]*actor.Actor, 0, len(rows))
	for _, row := range rows {
		page.Messages = append(page.Messages, chatMessageOf(row))
	}
	for i := range page.Messages {
		authors = append(authors, &page.Messages[i].Author)
	}
	return page, actor.Resolve(ctx, s.db.Queries(), s.access.Sight(by), authors...)
}

func (s *Service) readableChatMessages(ctx context.Context, by auth.Principal, chatID pgtype.UUID) (bool, error) {
	chat, _, err := s.chats.Chat(ctx, by, chatID)
	if !errors.Is(err, revisions.ErrChatNotFound) {
		return chat.ReadOnly, err
	}
	row, err := s.db.Queries().GetConversationCard(ctx, chatID)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && row.Visibility == visibilityPrivate {
		return false, revisions.ErrChatNotFound
	}
	if err != nil {
		return false, fmt.Errorf("read a chat: %w", err)
	}
	_, err = s.subjectOf(ctx, by, row)
	if errors.Is(err, objects.ErrNotFound) {
		return false, revisions.ErrChatNotFound
	}
	if err == nil {
		s.chats.RecordSharedChatView(ctx, chatID)
	}
	return false, err
}

func chatMessageOf(row dbsqlc.ListChatMessagesRow) ChatMessage {
	author := actor.Columns{Kind: row.AuthorKind, ID: row.AuthorID, Name: row.AuthorName, Origin: row.Origin, Client: row.OriginClient}
	if row.WrittenByRun {
		author.RunID = row.RunID
	}
	m := ChatMessage{
		ID:        row.ID.String(),
		Kind:      row.Kind,
		Body:      row.Body,
		Author:    actor.FromColumns(author),
		CreatedAt: row.CreatedAt.Time.UTC(),
		EditedAt:  timeOf(row.EditedAt),
		Context:   contextOf(row.Refs),
	}
	if row.RunID.Valid {
		m.Run = &ChatMessageRun{ID: row.RunID.String(), Kind: row.RunKind, State: row.RunState}
	}
	thread := ChatMessageThread{Replies: int(row.Replies), LastReplyAt: timeOf(row.LastReplyAt), ResolvedAt: timeOf(row.ResolvedAt)}
	var d digest.Digest
	if len(row.Digest) > 0 && json.Unmarshal(row.Digest, &d) == nil && d.V == digest.Version {
		thread.Digest = &d
	}
	if thread.Replies > 0 || thread.Digest != nil || thread.ResolvedAt != nil {
		m.Thread = &thread
	}
	return m
}

func contextOf(refs []byte) json.RawMessage {
	var parsed struct {
		Objects json.RawMessage `json:"objects"`
	}
	if json.Unmarshal(refs, &parsed) != nil || len(parsed.Objects) == 0 || string(parsed.Objects) == "null" {
		return json.RawMessage("[]")
	}
	return parsed.Objects
}

func timeOf(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	at := t.Time.UTC()
	return &at
}
