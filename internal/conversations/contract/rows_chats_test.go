package contract

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const rightToLeftOverride = rune(0x202e)

func runOf(started map[string]any) map[string]any { return started["request"].(map[string]any) }

func chatOf(read map[string]any) map[string]any {
	if chat, ok := read["chat"].(map[string]any); ok {
		return chat
	}
	return read
}

func (s *stack) folderAndDashboard(p person, title string) (folder, dashboard string) {
	s.t.Helper()
	folder = s.want(p, "POST", "/folders", map[string]any{"title": "Payments"}, 201)["id"].(string)
	dash := s.want(p, "POST", "/dashboards", map[string]any{"spec": textDashboard(title), "summary": "Create", "folder_id": folder}, 201)
	return folder, id(dash, "dashboard", "id")
}

func TestAPrivateAskIsReadOnlyByItsRequesterAndReadOnlyForAdmins(t *testing.T) {
	s := boot(t, dbtest.New(t))
	ada, bea, cy := s.member("Ada", "editor"), s.member("Bea", "editor"), s.member("Cy", "admin")
	run := runOf(s.want(ada, "POST", "/observe", map[string]any{"prompt": "Why is checkout slow?"}, 202))
	chat := run["chat_id"].(string)

	for _, path := range []string{"/chats/" + chat, "/observe/" + run["id"].(string), "/chats/" + chat + "/pins"} {
		if r := s.as(bea, "GET", path, nil); r.status != 404 {
			t.Errorf("another person reads %s: %s", path, statusText(r))
		}
	}
	if got := chatOf(s.want(cy, "GET", "/chats/"+chat, nil, 200)); got["read_only"] != true {
		t.Errorf("an Admin reads the chat with read_only %v", got["read_only"])
	}
	refused := s.as(cy, "POST", "/observe", map[string]any{"prompt": "And yesterday?", "chat_id": chat})
	if refused.status != 403 || refused.json(t)["code"] != "chat_read_only" {
		t.Errorf("an Admin asks in the chat: %s", statusText(refused))
	}
	if r := s.as(bea, "POST", "/observe", map[string]any{"prompt": "And yesterday?", "chat_id": chat}); r.status != 404 {
		t.Errorf("another person asks in the chat: %s", statusText(r))
	}
	if n := len(s.want(bea, "GET", "/chats", nil, 200)["chats"].([]any)); n != 0 {
		t.Errorf("another person lists %d chats", n)
	}
	if r := s.as(bea, "GET", "/chats?scope=all", nil); r.status != 403 {
		t.Errorf("a non-Admin lists every chat: %s", statusText(r))
	}
	if n := len(s.want(cy, "GET", "/chats?scope=all", nil, 200)["chats"].([]any)); n != 1 {
		t.Errorf("an Admin lists %d chats of everyone", n)
	}
}

func TestResendingWithTheSameClientIDStoresNothingNewAndStartsNothing(t *testing.T) {
	s := boot(t, dbtest.New(t))
	ada := s.member("Ada", "editor")
	ask := map[string]any{"prompt": "Why is checkout slow?", "client_id": "0190a0a0-0000-7000-8000-0000000000c1"}
	first := runOf(s.want(ada, "POST", "/observe", ask, 202))
	again := s.as(ada, "POST", "/observe", ask)
	body := again.json(t)
	if again.status != 200 || runOf(body)["replayed"] != true || runOf(body)["id"] != first["id"] {
		t.Errorf("a resent ask = %s", statusText(again))
	}
	reused := s.as(ada, "POST", "/observe", map[string]any{"prompt": "Something else", "client_id": "0190a0a0-0000-7000-8000-0000000000c1"})
	if reused.status != 422 || reused.json(t)["code"] != "client_id_reused" {
		t.Errorf("a client_id reused for another ask = %s", statusText(reused))
	}
	if n := s.one(`SELECT count(*) FROM runs`); n != int64(1) {
		t.Errorf("%v runs after a resend", n)
	}

	_, dash := s.folderAndDashboard(ada, "Checkout")
	open := map[string]any{"target": "dashboard:" + dash, "version": 1, "body": "@observe is checkout slow?", "client_id": "0190a0a0-0000-7000-8000-0000000000d1"}
	opened := s.want(ada, "POST", "/threads", open, 201)
	resent := s.as(ada, "POST", "/threads", open)
	rb := resent.json(t)
	if resent.status != 200 || rb["replayed"] != true || id(rb, "message", "id") != id(opened, "message", "id") || id(rb, "message", "run", "id") != id(opened, "message", "run", "id") {
		t.Errorf("a resent thread message = %s", statusText(resent))
	}
	if n := s.one(`SELECT count(*) FROM messages WHERE kind = 'message' AND conversation_id IN (SELECT id FROM conversations WHERE visibility = 'shared')`); n != int64(1) {
		t.Errorf("%v messages after a resend", n)
	}
	if n := s.one(`SELECT count(*) FROM runs`); n != int64(2) {
		t.Errorf("%v runs after a resent mention", n)
	}
}

func TestADashboardChatReusesThePersonsLatestChatThereAndRefusesAnotherSubject(t *testing.T) {
	s := boot(t, dbtest.New(t))
	ada := s.member("Ada", "editor")
	folder, first := s.folderAndDashboard(ada, "Checkout")
	other := id(s.want(ada, "POST", "/dashboards", map[string]any{"spec": textDashboard("Payments"), "summary": "Create", "folder_id": folder}, 201), "dashboard", "id")

	one := runOf(s.want(ada, "POST", "/observe", map[string]any{"kind": "revise", "prompt": "Add a latency panel", "dashboard_id": first}, 202))
	two := runOf(s.want(ada, "POST", "/observe", map[string]any{"kind": "revise", "prompt": "Add an error panel", "dashboard_id": first}, 202))
	if one["chat_id"] != two["chat_id"] {
		t.Errorf("a second request on the dashboard opened chat %v, not %v", two["chat_id"], one["chat_id"])
	}
	fresh := runOf(s.want(ada, "POST", "/observe", map[string]any{"kind": "revise", "prompt": "Add a saturation panel", "dashboard_id": first, "new_chat": true}, 202))
	if fresh["chat_id"] == one["chat_id"] {
		t.Error("new_chat reused the latest chat")
	}
	refused := s.as(ada, "POST", "/observe", map[string]any{"kind": "revise", "prompt": "Add a panel", "dashboard_id": other, "chat_id": one["chat_id"]})
	if refused.status != 400 {
		t.Errorf("a chat about another dashboard = %s", statusText(refused))
	}
}

func TestAChatHoldsOneQueuedFollowUpThatStartsWhenTheRunningTurnEnds(t *testing.T) {
	s := boot(t, dbtest.New(t))
	ada := s.member("Ada", "editor")
	run := runOf(s.want(ada, "POST", "/observe", map[string]any{"prompt": "Why is checkout slow?"}, 202))
	chat := run["chat_id"].(string)
	s.want(ada, "PUT", "/chats/"+chat+"/queued-turn", map[string]any{"prompt": "Is it every region?"}, 200)
	s.want(ada, "PUT", "/chats/"+chat+"/queued-turn", map[string]any{"prompt": "Is it only eu-west?"}, 200)
	queued, _ := chatOf(s.want(ada, "GET", "/chats/"+chat, nil, 200))["queued_turn"].(map[string]any)
	if queued == nil || queued["prompt"] != "Is it only eu-west?" {
		t.Fatalf("the chat holds queued turn %v", queued)
	}
	c := s.claimBuiltIn(run["id"].(string))
	s.answer(s.harness, c, map[string]any{"title": "Checkout waits on payments", "markdown": "The payment call is slow."})
	next := s.claimBuiltIn("")
	started := s.run(ada, next.runID)["request"].(map[string]any)
	if next.runID == run["id"] || started["chat_id"] != chat || started["prompt"] != "Is it only eu-west?" {
		t.Errorf("the queued turn started as %v in chat %v", started["prompt"], started["chat_id"])
	}
	if q := chatOf(s.want(ada, "GET", "/chats/"+chat, nil, 200))["queued_turn"]; q != nil {
		t.Errorf("the chat still holds %v", q)
	}
}

func TestRetryAndRerunKeepTheChatModelAndEffortOfTheRequestTheyRepeat(t *testing.T) {
	s := boot(t, dbtest.New(t))
	ada := s.member("Ada", "editor")
	run := runOf(s.want(ada, "POST", "/observe", map[string]any{"prompt": "Why is checkout slow?", "model": "replay", "effort": "high"}, 202))
	c := s.claimBuiltIn(run["id"].(string))
	s.finish(s.harness, c, "failed", "The model gave up")
	retried := runOf(s.want(ada, "POST", "/observe/"+run["id"].(string)+"/retry", nil, 202))
	for _, field := range []string{"chat_id", "model", "effort"} {
		if retried[field] != run[field] {
			t.Errorf("a retry has %s %v, want %v", field, retried[field], run[field])
		}
	}
	again := s.claimBuiltIn(retried["id"].(string))
	s.answer(s.harness, again, map[string]any{"title": "Checkout waits on payments", "markdown": "The payment call is slow."})
	rerun := runOf(s.want(ada, "POST", "/observe/"+retried["id"].(string)+"/rerun", map[string]any{"time_zone": "Europe/Paris"}, 202))
	for _, field := range []string{"chat_id", "model", "effort"} {
		if rerun[field] != run[field] {
			t.Errorf("a re-run has %s %v, want %v", field, rerun[field], run[field])
		}
	}
	for _, again := range []map[string]any{retried, rerun} {
		if got := s.one(`SELECT concat_ws('|', r.thread_id, m.thread_id) FROM runs r JOIN messages m ON m.id = r.message_id WHERE r.id = $1`, again["id"]); got != run["id"].(string)+"|"+run["id"].(string) {
			t.Errorf("run %v answers in thread and message thread %v, want the thread of %v", again["id"], got, run["id"])
		}
	}
}

func TestMessageTextFollowsTheSharedTextRules(t *testing.T) {
	inBothModes(t, messageTextFollowsTheRules)
}

func messageTextFollowsTheRules(t *testing.T, mode agentMode) {
	s := bootIn(t, dbtest.New(t), mode)
	ada := s.member("Ada", "editor")
	_, dash := s.folderAndDashboard(ada, "Checkout")
	refused := map[string]string{
		"empty":         "",
		"blank":         "   \n\t ",
		"too long":      strings.Repeat("a", 4001),
		"bidi override": "fine " + string(rightToLeftOverride) + " text",
		"control":       "bell \a text",
	}
	for name, body := range refused {
		r := s.as(ada, "POST", "/threads", map[string]any{"target": "dashboard:" + dash, "version": 1, "body": body, "to": "everyone"})
		if r.status != 400 && r.status != 422 {
			t.Errorf("a %s message = %s", name, statusText(r))
		}
	}
	longest := strings.Repeat("🙂", 4000)
	opened := s.want(ada, "POST", "/threads", map[string]any{"target": "dashboard:" + dash, "version": 1, "body": "  " + longest + "  ", "to": "everyone"}, 201)
	if got := opened["message"].(map[string]any)["body"]; got != longest {
		t.Errorf("a 4,000 character message was stored as %d characters", len([]rune(got.(string))))
	}
	if n := s.one(`SELECT count(*) FROM messages WHERE kind = 'message' AND conversation_id IN (SELECT id FROM conversations WHERE visibility = 'shared')`); n != int64(1) {
		t.Errorf("%v messages stored, want only the valid one", n)
	}
}

func TestEvidencePinsAreReadOnlyByTheChatsOwnerAndAdmins(t *testing.T) {
	s := boot(t, dbtest.New(t))
	ada, bea, cy := s.member("Ada", "editor"), s.member("Bea", "editor"), s.member("Cy", "admin")
	run := runOf(s.want(ada, "POST", "/observe", map[string]any{"prompt": "Why is checkout slow?"}, 202))
	chat := run["chat_id"].(string)
	if got := s.want(ada, "GET", "/chats/"+chat+"/pins", nil, 200); len(got["pins"].([]any)) != 0 {
		t.Errorf("a new chat has pins %v", got)
	}
	s.want(cy, "GET", "/chats/"+chat+"/pins", nil, 200)
	if r := s.as(bea, "GET", "/chats/"+chat+"/pins", nil); r.status != 404 {
		t.Errorf("another person reads the pins: %s", statusText(r))
	}
	if r := s.as(bea, "POST", "/chats/"+chat+"/pins", map[string]any{"request_id": run["id"], "evidence_id": "e1", "observation_id": run["id"], "block_id": run["id"]}); r.status != 404 {
		t.Errorf("another person pins into the chat: %s", statusText(r))
	}
}
