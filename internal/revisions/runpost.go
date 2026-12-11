package revisions

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/conversations/place"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

const (
	PostWake   = "wake"
	PostSystem = "system"
)

type Post struct {
	ConversationID pgtype.UUID
	Kind           string
	AuthorKind     string
	AuthorID       pgtype.UUID
	AuthorName     string
	Body           string
	Refs           []byte
}

type postKey struct{}

func WithPost(ctx context.Context, post Post) context.Context {
	return context.WithValue(ctx, postKey{}, post)
}

func postFrom(ctx context.Context) (Post, bool) {
	post, ok := ctx.Value(postKey{}).(Post)
	return post, ok
}

func insertPost(ctx context.Context, q *dbsqlc.Queries, post Post, p newRun, origin string) (message, thread pgtype.UUID, err error) {
	message = pgtype.UUID{Bytes: uuid.New(), Valid: true}
	refs := post.Refs
	if len(refs) == 0 {
		refs = []byte("{}")
	}
	if err := q.InsertRunPost(ctx, dbsqlc.InsertRunPostParams{
		ID: message, ConversationID: post.ConversationID, Kind: post.Kind,
		AuthorKind: post.AuthorKind, AuthorID: post.AuthorID, AuthorName: post.AuthorName, Body: post.Body, Refs: refs,
	}); err != nil {
		return pgtype.UUID{}, pgtype.UUID{}, fmt.Errorf("post the run's message: %w", err)
	}
	if err := q.TouchConversation(ctx, post.ConversationID); err != nil {
		return pgtype.UUID{}, pgtype.UUID{}, fmt.Errorf("touch the run's conversation: %w", err)
	}
	at, err := place.For(place.Request{
		Kind: place.Kind(p.kind), Intent: place.Intent(p.intent), Origin: postOrigin(post, origin), Visibility: place.Shared,
		ChatID: post.ConversationID.String(), MessageID: message.String(),
	})
	if err != nil {
		return pgtype.UUID{}, pgtype.UUID{}, fmt.Errorf("place the run: %w", err)
	}
	if at.Inline() {
		return message, pgtype.UUID{}, nil
	}
	return message, message, nil
}

func postOrigin(post Post, origin string) place.Origin {
	if post.Kind == PostSystem {
		return place.OriginSystem
	}
	return place.Origin(origin)
}
