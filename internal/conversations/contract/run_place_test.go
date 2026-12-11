package contract

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func TestAChatTurnAnswersInlineOrInAThreadAtItsMessageByItsKind(t *testing.T) {
	s := boot(t, dbtest.New(t))
	ada := s.member("Ada", "editor")
	_, dashboard := s.folderAndDashboard(ada, "Checkout")
	place := func(id any) string {
		t.Helper()
		got, _ := s.one(`SELECT concat_ws('|', r.message_id = r.id, coalesce(r.thread_id::text, 'inline'), m.thread_id IS NULL) FROM runs r JOIN messages m ON m.id = r.message_id WHERE r.id = $1`, id).(string)
		return got
	}
	ask := runOf(s.want(ada, "POST", "/observe", map[string]any{"prompt": "What does the error panel show?", "dashboard_id": dashboard}, 202))
	if got := place(ask["id"]); got != "t|inline|t" {
		t.Errorf("an ask in a private chat is placed %s, want inline at its own message", got)
	}
	investigation := runOf(s.want(ada, "POST", "/observe", map[string]any{"kind": "investigate", "prompt": "Why did checkout slow down?"}, 202))
	id := investigation["id"].(string)
	if got := place(id); got != "t|"+id+"|t" {
		t.Errorf("an investigation is placed %s, want a thread rooted at its own message", got)
	}
	revise := runOf(s.want(ada, "POST", "/observe", map[string]any{"kind": "revise", "prompt": "Add a latency panel", "dashboard_id": dashboard}, 202))
	if got, rid := place(revise["id"]), revise["id"].(string); got != "t|"+rid+"|t" {
		t.Errorf("a revise is placed %s, want a thread rooted at its own message", got)
	}
}

func TestARetryAfterItsChatIsArchivedStartsAThreadInTheNewChat(t *testing.T) {
	s := boot(t, dbtest.New(t))
	ada := s.member("Ada", "editor")
	run := runOf(s.want(ada, "POST", "/observe", map[string]any{"kind": "investigate", "prompt": "Why did checkout slow down?"}, 202))
	c := s.claimBuiltIn(run["id"].(string))
	s.finish(s.harness, c, "failed", "The model gave up")
	s.want(ada, "DELETE", "/chats/"+run["chat_id"].(string), nil, 204)
	retried := runOf(s.want(ada, "POST", "/observe/"+run["id"].(string)+"/retry", nil, 202))
	id := retried["id"].(string)
	if retried["chat_id"] == run["chat_id"] {
		t.Fatalf("the retry answered in the archived chat %v", run["chat_id"])
	}
	if got := s.one(`SELECT concat_ws('|', r.thread_id, m.thread_id IS NULL) FROM runs r JOIN messages m ON m.id = r.message_id WHERE r.id = $1`, id); got != id+"|t" {
		t.Errorf("the retry answers in thread %v, want a thread rooted at its own message", got)
	}
}
