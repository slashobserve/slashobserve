package transcript

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

type failingWrites struct{}

func (failingWrites) MoveAgentBookmark(context.Context, dbsqlc.MoveAgentBookmarkParams) error {
	return errRead
}

func (failingWrites) MoveConversationBookmark(context.Context, dbsqlc.MoveConversationBookmarkParams) error {
	return errRead
}

func TestABookmarkMovesOnlyWhereItCanBeWritten(t *testing.T) {
	t.Parallel()
	id := "11111111-1111-4111-8111-111111111111"
	for name, b := range map[string]Bookmark{"agent": {Agent: id, Xid: 9}, "chat": {Conversation: id, Xid: 9}} {
		if err := MoveBookmark(t.Context(), failingWrites{}, b); !errors.Is(err, errRead) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for name, b := range map[string]Bookmark{"agent": {Agent: "nope"}, "chat": {Conversation: "nope"}} {
		if err := MoveBookmark(t.Context(), failingWrites{}, b); err == nil || errors.Is(err, errRead) {
			t.Errorf("%s with a malformed id: %v", name, err)
		}
	}
}

func TestARunWithNoAgentAndNoChatKeepsNoBookmark(t *testing.T) {
	t.Parallel()
	at := activity.At(5, 2)
	if b := bookmarkAt(Source{}, KindObserver, at); b != nil {
		t.Errorf("an observer run in no chat = %+v", b)
	}
	if b := bookmarkAt(Source{ConversationID: pgtype.UUID{Valid: true}}, KindSavedAgent, at); b != nil {
		t.Errorf("an agent run with no agent row = %+v", b)
	}
}
