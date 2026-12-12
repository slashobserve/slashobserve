package conversations_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/conversations"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

type chatMessagesBody struct {
	ChatID     string  `json:"chat_id"`
	ReadOnly   bool    `json:"read_only"`
	NextCursor *string `json:"next_cursor"`
	TotalCount int     `json:"total_count"`
	Messages   []struct {
		ID      string            `json:"id"`
		Kind    string            `json:"kind"`
		Body    string            `json:"body"`
		Context []json.RawMessage `json:"context"`
		Actor   actorOut          `json:"actor"`
		Run     *struct {
			ID    string `json:"id"`
			Kind  string `json:"kind"`
			State string `json:"state"`
		} `json:"run"`
		Thread *struct {
			Replies     int     `json:"replies"`
			LastReplyAt *string `json:"last_reply_at"`
			ResolvedAt  *string `json:"resolved_at"`
			QueuedTurn  *struct {
				ThreadID string `json:"thread_id"`
				Prompt   string `json:"prompt"`
				State    string `json:"state"`
			} `json:"queued_turn"`
			Digest *struct {
				Root string `json:"root"`
				Run  *struct {
					State string `json:"state"`
				} `json:"run"`
			} `json:"digest"`
		} `json:"thread"`
	} `json:"messages"`
}

func TestAChatReadsAsItsMessagesNewestFirstWithEachThreadsCount(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ada, grace := w.user(t, "Ada", auth.RoleEditor), w.user(t, "Grace", auth.RoleEditor)
	w.user(t, "Root", auth.RoleAdmin)
	first, err := w.queue.Start(ctxAs(t, ada), ada, revisions.StartRequest{Prompt: new("Why is checkout slow?"), NewChat: new(true)})
	if err != nil {
		t.Fatal(err)
	}
	chat := first.ChatID.String()
	second, err := w.queue.Start(ctxAs(t, ada), ada, revisions.StartRequest{Prompt: new("And payments?"), ChatID: &chat})
	if err != nil {
		t.Fatal(err)
	}
	firstMessage := w.uuid(t, `SELECT message_id FROM runs WHERE id = $1`, first.ID)
	w.exec(t, `INSERT INTO messages (workspace_id, conversation_id, thread_id, author_kind, author_id, author_name, body) VALUES ('00000000-0000-0000-0000-000000000001', $1, $2, 'user', $3, 'Grace', 'A reply')`,
		first.ChatID, firstMessage, id(t, grace.ID))
	w.exec(t, `INSERT INTO messages (workspace_id, conversation_id, thread_id, state, author_kind, author_id, author_name, body) VALUES ('00000000-0000-0000-0000-000000000001', $1, $2, 'queued', 'user', $3, 'Ada', 'Not sent yet')`,
		first.ChatID, firstMessage, id(t, ada.ID))
	w.exec(t, `UPDATE messages SET last_reply_at = now(), digest = '{"v":1,"root":"Why is checkout slow?","run":{"id":"r","state":"succeeded","result_kind":"answer"}}' WHERE id = $1`, firstMessage)

	path := "/api/v1/chats/" + chat + "/messages"
	read := decode[chatMessagesBody](t, w.api.do(t, "Ada", http.MethodGet, path, ""))
	if read.ChatID != chat || read.ReadOnly || read.TotalCount != 2 || read.NextCursor != nil || len(read.Messages) != 2 {
		t.Fatalf("chat messages = %+v", read)
	}
	newest, oldest := read.Messages[0], read.Messages[1]
	if newest.Body != "And payments?" || newest.Kind != "message" || newest.Actor.Name != "Ada" || newest.Actor.RunID != nil ||
		newest.Run == nil || newest.Run.ID != second.ID.String() || newest.Run.State != "queued" || newest.Thread != nil || len(newest.Context) != 0 {
		t.Errorf("newest message = %+v", newest)
	}
	if oldest.ID != firstMessage.String() || oldest.Run == nil || oldest.Run.ID != first.ID.String() || oldest.Thread == nil ||
		oldest.Thread.Replies != 1 || oldest.Thread.LastReplyAt == nil || oldest.Thread.ResolvedAt != nil ||
		oldest.Thread.Digest == nil || oldest.Thread.Digest.Root != "Why is checkout slow?" || oldest.Thread.Digest.Run.State != "succeeded" {
		t.Errorf("oldest message = %+v", oldest)
	}
	if queued := oldest.Thread.QueuedTurn; queued == nil || queued.ThreadID != firstMessage.String() || queued.Prompt != "Not sent yet" || queued.State != "waiting" {
		t.Errorf("the queued turn of the thread = %+v", oldest.Thread.QueuedTurn)
	}

	page := decode[chatMessagesBody](t, w.api.do(t, "Ada", http.MethodGet, path+"?limit=1", ""))
	if len(page.Messages) != 1 || page.Messages[0].ID != newest.ID || page.NextCursor == nil || page.TotalCount != 2 {
		t.Fatalf("first page = %+v", page)
	}
	rest := decode[chatMessagesBody](t, w.api.do(t, "Ada", http.MethodGet, path+"?limit=1&cursor="+*page.NextCursor, ""))
	if len(rest.Messages) != 1 || rest.Messages[0].ID != oldest.ID || rest.NextCursor != nil {
		t.Errorf("second page = %+v", rest)
	}

	if got := decode[chatMessagesBody](t, w.api.do(t, "Root", http.MethodGet, path, "")); !got.ReadOnly || len(got.Messages) != 2 {
		t.Errorf("an Admin reads %+v", got)
	}
	wantError(t, w.api.do(t, "Grace", http.MethodGet, path, ""), http.StatusNotFound, "not_found", "")
	wantError(t, w.api.do(t, "Ada", http.MethodGet, "/api/v1/chats/not-a-chat/messages", ""), http.StatusNotFound, "not_found", "")
	wantError(t, w.api.do(t, "Ada", http.MethodGet, path+"?cursor=nope", ""), http.StatusBadRequest, "invalid_request", "")
	wantError(t, w.api.do(t, "Ada", http.MethodGet, path+"?limit=201", ""), http.StatusBadRequest, "invalid_request", "")

	if err := w.queue.ArchiveChat(ctxAs(t, ada), ada, first.ChatID); err != nil {
		t.Fatal(err)
	}
	wantError(t, w.api.do(t, "Ada", http.MethodGet, path, ""), http.StatusNotFound, "not_found", "")
}

func TestChatMessagesNeedAChatGate(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ada := w.user(t, "Ada", auth.RoleEditor)
	bare := conversations.NewService(w.db.DB, folders.NewAccess(w.db.DB), w.dash, w.ann, w.obs, w.props)
	if _, err := bare.ChatMessages(ctxAs(t, ada), ada, w.general, 10, ""); !errors.Is(err, conversations.ErrChatsUnreadable) {
		t.Errorf("err = %v", err)
	}
}

func TestAnAdminReadsTheQueuedTurnOfAThreadInSomeoneElsesPrivateChatAsTheChatShowsItAndNobodyElseDoes(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ada := w.user(t, "Ada", auth.RoleEditor)
	w.user(t, "Grace", auth.RoleEditor)
	w.user(t, "Root", auth.RoleAdmin)
	first, err := w.queue.Start(ctxAs(t, ada), ada, revisions.StartRequest{Prompt: new("Why is checkout slow?"), NewChat: new(true)})
	if err != nil {
		t.Fatal(err)
	}
	root := w.uuid(t, `SELECT message_id FROM runs WHERE id = $1`, first.ID)
	w.exec(t, `INSERT INTO messages (workspace_id, conversation_id, thread_id, state, author_kind, author_id, author_name, body) VALUES ('00000000-0000-0000-0000-000000000001', $1, $2, 'queued', 'user', $3, 'Ada', 'Then check payments')`,
		first.ChatID, root, id(t, ada.ID))
	path := "/api/v1/chats/" + first.ChatID.String() + "/messages"

	for _, reader := range []string{"Ada", "Root"} {
		read := decode[chatMessagesBody](t, w.api.do(t, reader, http.MethodGet, path, ""))
		thread := read.Messages[0].Thread
		if thread == nil || thread.QueuedTurn == nil || thread.QueuedTurn.Prompt != "Then check payments" || thread.QueuedTurn.ThreadID != root.String() {
			t.Errorf("%s reads the thread as %+v", reader, thread)
		}
	}
	wantError(t, w.api.do(t, "Grace", http.MethodGet, path, ""), http.StatusNotFound, "not_found", "")
}
