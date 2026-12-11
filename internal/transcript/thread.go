package transcript

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	threaddigest "github.com/slashobserve/slashobserve/internal/conversations/digest"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/objects"
)

const (
	threadMessages = 200
	chatDigests    = 10
	chatMessages   = 6
	chatPromptCut  = 600
	chatAnswerCut  = 1200
)

type ThreadReads interface {
	ListThreadLayerMessages(ctx context.Context, arg dbsqlc.ListThreadLayerMessagesParams) ([]dbsqlc.ListThreadLayerMessagesRow, error)
	GetChatLayerRoot(ctx context.Context, arg dbsqlc.GetChatLayerRootParams) (dbsqlc.GetChatLayerRootRow, error)
	ListChatLayerDigests(ctx context.Context, arg dbsqlc.ListChatLayerDigestsParams) ([]dbsqlc.ListChatLayerDigestsRow, error)
	ListChatLayerMessages(ctx context.Context, arg dbsqlc.ListChatLayerMessagesParams) ([]dbsqlc.ListChatLayerMessagesRow, error)
}

type PlaceRequest struct {
	ConversationID pgtype.UUID
	ThreadID       pgtype.UUID
	CauseID        pgtype.UUID
	Before         time.Time
}

type layerRow struct {
	ID         pgtype.UUID
	Kind       string
	AuthorName string
	CreatedAt  pgtype.Timestamptz
	Body       string
	Reactions  string
}

var ErrNoCutoff = errors.New("a run's place needs the time its cause was written")

func ReadThread(ctx context.Context, q ThreadReads, in PlaceRequest) ([]Message, int, error) {
	if !in.ThreadID.Valid || !in.ConversationID.Valid {
		return []Message{}, 0, nil
	}
	if in.Before.IsZero() {
		return nil, 0, ErrNoCutoff
	}
	rows, err := q.ListThreadLayerMessages(ctx, dbsqlc.ListThreadLayerMessagesParams{
		ConversationID: in.ConversationID, ThreadID: in.ThreadID, CauseID: in.CauseID, Before: timestamp(in.Before), Most: threadMessages,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("read the run's thread: %w", err)
	}
	leftOut := 0
	if len(rows) > 0 {
		leftOut = int(rows[0].Total) - len(rows)
	}
	out := make([]Message, len(rows))
	for i, row := range rows {
		m := messageOf(layerRow{ID: row.ID, Kind: row.Kind, AuthorName: row.AuthorName, CreatedAt: row.CreatedAt, Body: row.Body, Reactions: row.Reactions}, 0)
		if len(m.Body) > threaddigest.MaxText {
			m.Digest = objects.Cut(m.Body, threaddigest.MaxText)
		}
		out[len(rows)-1-i] = m
	}
	return out, leftOut, nil
}

func ReadChat(ctx context.Context, q ThreadReads, in PlaceRequest) (Chat, error) {
	if !in.ConversationID.Valid {
		return Chat{Digests: []Digest{}, Messages: []Message{}}, nil
	}
	if in.Before.IsZero() {
		return Chat{}, ErrNoCutoff
	}
	if in.ThreadID.Valid {
		return readThreadChat(ctx, q, in)
	}
	rows, err := q.ListChatLayerMessages(ctx, dbsqlc.ListChatLayerMessagesParams{
		ConversationID: in.ConversationID, CauseID: in.CauseID, Before: timestamp(in.Before), Most: chatMessages,
	})
	if err != nil {
		return Chat{}, fmt.Errorf("read the run's chat: %w", err)
	}
	messages := make([]Message, len(rows))
	for i, row := range rows {
		most := chatPromptCut
		if row.Kind == "run" {
			most = chatAnswerCut
		}
		messages[len(rows)-1-i] = messageOf(layerRow(row), most)
	}
	return Chat{Digests: []Digest{}, Messages: messages}, nil
}

func readThreadChat(ctx context.Context, q ThreadReads, in PlaceRequest) (Chat, error) {
	chat := Chat{Digests: []Digest{}, Messages: []Message{}}
	if in.ThreadID != in.CauseID {
		row, err := q.GetChatLayerRoot(ctx, dbsqlc.GetChatLayerRootParams{ConversationID: in.ConversationID, ID: in.ThreadID})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return Chat{}, fmt.Errorf("read the root of the run's thread: %w", err)
		default:
			root := messageOf(layerRow(row), chatPromptCut)
			chat.Root = &root
		}
	}
	rows, err := q.ListChatLayerDigests(ctx, dbsqlc.ListChatLayerDigestsParams{
		ConversationID: in.ConversationID, ThreadID: in.ThreadID, Before: timestamp(in.Before), Most: chatDigests,
	})
	if err != nil {
		return Chat{}, fmt.Errorf("read the digests of the run's chat: %w", err)
	}
	for _, row := range slices.Backward(rows) {
		var d threaddigest.Digest
		if json.Unmarshal(row.Digest, &d) != nil || d.V != threaddigest.Version {
			continue
		}
		chat.Digests = append(chat.Digests, digestOf(uuidText(row.ID), d))
	}
	return chat, nil
}

func digestOf(threadID string, d threaddigest.Digest) Digest {
	out := Digest{ThreadID: threadID, Text: d.Root}
	if d.Run != nil {
		out.State, out.ResultKind = d.Run.State, d.Run.ResultKind
	}
	switch {
	case d.Answer != nil:
		out.Title = d.Answer.Title
	case d.Proposal != nil:
		out.Title = d.Proposal.Title
	}
	return out
}

func messageOf(row layerRow, most int) Message {
	body := row.Body
	if most > 0 {
		body = objects.Cut(body, most)
	}
	return Message{
		ID: uuidText(row.ID), Author: row.AuthorName, Kind: row.Kind, CreatedAt: row.CreatedAt.Time,
		Body: body, Reactions: row.Reactions,
	}
}

func timestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}
