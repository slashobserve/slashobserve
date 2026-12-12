package conversations_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/events"
)

func (w *world) giveLegacyID(t *testing.T, root string) string {
	t.Helper()
	legacy := uuid.NewString()
	tx, err := w.db.SQLDB(t).BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, sql := range []string{
		`SET LOCAL session_replication_role = replica`,
		`UPDATE threads SET id = $1 WHERE id = $2`,
		`UPDATE thread_messages SET thread_id = $1 WHERE thread_id = $2`,
		`UPDATE thread_id_map SET thread_id = $1 WHERE thread_id = $2`,
		`UPDATE messages SET legacy_thread_id = $1 WHERE id = $2`,
	} {
		args := []any{legacy, root}
		if strings.HasPrefix(sql, "SET") {
			args = nil
		}
		if _, err := tx.ExecContext(t.Context(), sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return legacy
}

func TestAThreadWhoseIdDiffersFromItsRootMessageIsListedAndWrittenByTheIdTheListGave(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	root := w.open(t, "ed", `{"target":"dashboard:`+board.String()+`","body":"Why is this flat?"}`)
	legacy := w.giveLegacyID(t, root.Thread.ID)

	listed := w.list(t, "ed", "target=dashboard:"+board.String())
	if len(listed.Threads) != 1 || !strings.Contains(string(listed.Threads[0]), `"id":"`+legacy+`"`) || len(listed.Messages) != 1 || listed.Messages[0].ThreadID != legacy {
		t.Fatalf("the list names the thread %s: %+v", legacy, listed)
	}
	if !listed.Messages[0].IsRoot {
		t.Error("the root message of a thread with a legacy id is not marked as the root")
	}
	if !listed.Messages[0].CanDelete {
		t.Error("the starter of a thread nobody answered may not delete it, though the root message is the thread's first")
	}

	reply := w.reply(t, "ed", legacy, `{"body":"It is the cache."}`)
	if reply.Thread.ID != legacy || reply.Message.ThreadID != legacy {
		t.Errorf("a reply to the legacy id answers in thread %s and message thread %s, want %s", reply.Thread.ID, reply.Message.ThreadID, legacy)
	}
	if reply.Message.IsRoot {
		t.Error("a reply is marked as the root of its thread")
	}
	wantStatus(t, w.api.do(t, "ed", "GET", "/api/v1/threads/"+legacy+"/messages", ""), http.StatusOK)
	wantStatus(t, w.api.do(t, "ed", "POST", "/api/v1/threads/"+legacy+"/resolve", `{}`), http.StatusOK)
	wantStatus(t, w.api.do(t, "ed", "POST", "/api/v1/threads/"+legacy+"/reopen", `{}`), http.StatusOK)
	wantStatus(t, w.api.do(t, "ed", "POST", "/api/v1/threads/"+legacy+"/read", ""), http.StatusNoContent)
	if n := w.count(t, `SELECT count(*) FROM messages WHERE thread_id = $1`, root.Thread.ID); n != 1 {
		t.Errorf("%d replies hang on the root message, want 1", n)
	}
}

func TestTheLiveEventsOfAThreadWithALegacyIdNameTheMessageThatChanged(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	root := w.open(t, "ed", `{"target":"dashboard:`+board.String()+`","body":"Why is this flat?"}`)
	legacy := w.giveLegacyID(t, root.Thread.ID)
	reply := w.reply(t, "ed", legacy, `{"body":"It is the cache."}`)

	var mu sync.Mutex
	var live []events.Event
	got := make(chan struct{}, 16)
	listening := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = w.db.Listen(ctx, events.Channel, func() { close(listening) }, func(payload string) {
			var e events.Event
			if json.Unmarshal([]byte(payload), &e) != nil || e.CommentID == "" {
				return
			}
			mu.Lock()
			live = append(live, e)
			mu.Unlock()
			got <- struct{}{}
		})
	}()
	t.Cleanup(func() { cancel(); <-done })
	<-listening

	wantStatus(t, w.api.do(t, "ed", "PATCH", "/api/v1/messages/"+root.Message.ID, `{"body":"Why is this flat now?"}`), http.StatusOK)
	w.react(t, "ed", "PUT", root.Message.ID, "👀")
	wantStatus(t, w.api.do(t, "ed", "PATCH", "/api/v1/messages/"+reply.Message.ID, `{"body":"It is the cache, again."}`), http.StatusOK)
	w.react(t, "ed", "PUT", reply.Message.ID, "👀")
	wantStatus(t, w.api.do(t, "ed", "POST", "/api/v1/threads/"+legacy+"/resolve", ""), http.StatusOK)
	wantStatus(t, w.api.do(t, "ed", "POST", "/api/v1/threads/"+legacy+"/reopen", ""), http.StatusOK)
	wantStatus(t, w.api.do(t, "ed", "DELETE", "/api/v1/messages/"+reply.Message.ID, ""), http.StatusNoContent)
	wantStatus(t, w.api.do(t, "ed", "DELETE", "/api/v1/messages/"+root.Message.ID, ""), http.StatusNoContent)

	timeout := time.After(30 * time.Second)
	for range 8 {
		select {
		case <-got:
		case <-timeout:
			t.Fatal("the live comment events did not arrive")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for i, want := range []struct{ comment, parent string }{
		{root.Message.ID, ""},
		{root.Message.ID, ""},
		{reply.Message.ID, legacy},
		{reply.Message.ID, legacy},
		{root.Message.ID, ""},
		{root.Message.ID, ""},
		{reply.Message.ID, legacy},
		{root.Message.ID, ""},
	} {
		if live[i].CommentID != want.comment || live[i].ParentID != want.parent {
			t.Errorf("live event %d is for comment %s under parent %q, want comment %s under parent %q", i, live[i].CommentID, live[i].ParentID, want.comment, want.parent)
		}
	}
}

func TestAThreadWithALegacyIdTellsWhoMayAnswerItsWaitingAgent(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ada := w.user(t, "ada", auth.RoleAdmin)
	w.user(t, "bob", auth.RoleEditor)
	board := w.dashboard(t, ada, w.general, "Checkout")
	triage := w.a2aAgent(t, ada, "Triage")
	gate := &switchableA2A{}
	gate.may.Store(true)
	gate.active.Store(true)
	gate.only.Store(ada.ID)
	w.svc.A2AAgentsWith(gate)
	w.queue.A2ARunnersWith(gate)
	asked := w.parkedInThread(t, "ada", `"target":"dashboard:`+board.String()+`"`, triage.String())
	legacy := w.giveLegacyID(t, asked.thread)
	listed := "target=dashboard:" + board.String()

	if !w.asking(t, "ada", listed) || w.asking(t, "bob", listed) {
		t.Errorf("asking: ada %v, bob %v; want only the person who may run the agent to be told the thread asks", w.asking(t, "ada", listed), w.asking(t, "bob", listed))
	}
	answer := w.reply(t, "ada", legacy, `{"body":"eu-west"}`)
	if answer.To != "agent" || answer.Message.Run == nil || answer.Message.Run.ID != asked.run || answer.Message.Run.Status != "queued" {
		t.Fatalf("the answer in the legacy thread = %+v", answer.Message)
	}
}

func TestAPostInASharedChatRepliesToAThreadWithALegacyIdByItsRootMessage(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	root := w.open(t, "ed", `{"target":"dashboard:`+board.String()+`","body":"Why is this flat?"}`)
	w.giveLegacyID(t, root.Thread.ID)
	chat := w.text(t, `SELECT conversation_id::text FROM messages WHERE id = $1`, root.Message.ID)

	rec := w.api.do(t, "ed", http.MethodPost, "/api/v1/chats/"+chat+"/messages", `{"body":"It is the cache.","thread_id":"`+root.Message.ID+`","to":"everyone"}`)

	wantStatus(t, rec, http.StatusCreated)
	if n := w.count(t, `SELECT count(*) FROM messages WHERE thread_id = $1`, root.Message.ID); n != 1 {
		t.Errorf("%d replies hang on the root message, want 1", n)
	}
}
