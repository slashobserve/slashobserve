package conversations_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/auth"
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
	if !listed.Messages[0].CanDelete {
		t.Error("the starter of a thread nobody answered may not delete it, though the root message is the thread's first")
	}

	reply := w.reply(t, "ed", legacy, `{"body":"It is the cache."}`)
	if reply.Thread.ID != legacy || reply.Message.ThreadID != legacy {
		t.Errorf("a reply to the legacy id answers in thread %s and message thread %s, want %s", reply.Thread.ID, reply.Message.ThreadID, legacy)
	}
	wantStatus(t, w.api.do(t, "ed", "GET", "/api/v1/threads/"+legacy+"/messages", ""), http.StatusOK)
	wantStatus(t, w.api.do(t, "ed", "POST", "/api/v1/threads/"+legacy+"/resolve", `{}`), http.StatusOK)
	wantStatus(t, w.api.do(t, "ed", "POST", "/api/v1/threads/"+legacy+"/reopen", `{}`), http.StatusOK)
	wantStatus(t, w.api.do(t, "ed", "POST", "/api/v1/threads/"+legacy+"/read", ""), http.StatusNoContent)
	if n := w.count(t, `SELECT count(*) FROM messages WHERE thread_id = $1`, root.Thread.ID); n != 1 {
		t.Errorf("%d replies hang on the root message, want 1", n)
	}
}
