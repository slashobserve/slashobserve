package conversations_test

import (
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func savedToken(name string, agent pgtype.UUID) string {
	return `@[` + name + `](agent:` + agent.String() + `)`
}

func (w *world) wantNoSavedAgentRuns(t *testing.T, agent pgtype.UUID) {
	t.Helper()
	if held := w.heldBySavedAgent(t, agent); held != 0 {
		t.Errorf("the saved agent's budget holds %v for runs billed to Observer", held)
	}
	if n := w.count(t, `SELECT count(*) FROM run_rows WHERE agent_id = $1`, agent); n != 0 {
		t.Errorf("the saved agent's own runs hold %d picked runs", n)
	}
	listed, err := w.db.Queries().ListSavedAgentRuns(t.Context(), dbsqlc.ListSavedAgentRunsParams{AgentID: agent, RowLimit: 10})
	if err != nil {
		t.Fatal(err)
	}
	paid, err := w.db.Queries().AgentRunCosts(t.Context(), agent)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 0 || len(paid) != 0 {
		t.Errorf("the saved agent's history holds %d runs and %d costs for picked runs, want none", len(listed), len(paid))
	}
}

func TestASavedAgentMentionedInACommentThreadAnswersAsTheWriterIsBilledToObserverAndStaysTheThreadsAgent(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	saved := w.agentOfKind(t, ed, bylineCase{kind: "saved", agent: "Watcher"})

	first := w.open(t, "ed", `{"target":"dashboard:`+board.String()+`","body":"`+savedToken("Watcher", saved)+` why is it slow?"}`)
	if first.Message.Run == nil || first.Message.Run.AssignedKind != "builtin" || first.Message.RunRefusal != nil {
		t.Fatalf("first = %+v", first.Message)
	}
	if m := first.Message.Mentions; len(m) != 1 || m[0].Kind != "saved" || m[0].ID != saved.String() || m[0].Name != "Watcher" {
		t.Errorf("mentions = %+v", m)
	}
	if a := first.Thread.Agent; a == nil || a.Kind != "saved" || a.ID == nil || *a.ID != saved.String() || a.State != "following" {
		t.Errorf("agent = %+v", a)
	}
	w.wantPickedRun(t, first.Message.Run.ID, saved, ed)
	if got := w.text(t, `SELECT prompt FROM run_rows WHERE id = $1`, first.Message.Run.ID); got != "why is it slow?" {
		t.Errorf("prompt = %q", got)
	}
	var read bool
	for _, m := range w.list(t, "ed", "target=dashboard:"+board.String()).Messages {
		if m.ID == first.Message.ID {
			read = len(m.Mentions) == 1 && m.Mentions[0].Kind == "saved" && m.Mentions[0].ID == saved.String() && m.Mentions[0].Name == "Watcher"
		}
	}
	if !read {
		t.Errorf("the thread list does not read the saved agent's mention")
	}

	plain := w.reply(t, "ed", first.Thread.ID, `{"body":"and since when?"}`)
	if plain.Message.Run == nil || plain.Message.RunRefusal != nil {
		t.Fatalf("a plain reply did not ask the thread's saved agent: %+v", plain.Message)
	}
	w.wantPickedRun(t, plain.Message.Run.ID, saved, ed)
	if a := plain.Thread.Agent; a == nil || a.Kind != "saved" || a.State != "following" {
		t.Errorf("the thread's agent after a plain reply = %+v", a)
	}

	everyone := w.reply(t, "ed", first.Thread.ID, `{"body":"thanks","to":"everyone"}`)
	if everyone.Message.Run != nil || everyone.Thread.Agent == nil || everyone.Thread.Agent.State != "off" {
		t.Errorf("a message to everyone = %+v %+v", everyone.Message, everyone.Thread.Agent)
	}
	w.wantNoSavedAgentRuns(t, saved)
}

func TestASavedAgentPickedInASharedChatOrMentionedInAPageDiscussionIsAskedAsTheWriter(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	saved := w.agentOfKind(t, ed, bylineCase{kind: "saved", agent: "Watcher"})
	opened := w.open(t, "ed", `{"target":"dashboard:`+board.String()+`","body":"Looks off"}`)
	chat := w.uuid(t, `SELECT conversation_id FROM messages WHERE id = $1`, id(t, opened.Message.ID)).String()

	picked := w.postTo(t, "ed", chat, `{"body":"Which routes carry the 5xx?","agent":{"kind":"saved","id":"`+saved.String()+`"}}`, http.StatusCreated)
	if picked.delivery() != "run" || picked.Run == nil || picked.Agent == nil || picked.Agent.Kind != "saved" || picked.Agent.ID != saved.String() || picked.Agent.Name != "Watcher" {
		t.Fatalf("a pick in a shared chat = %+v", picked)
	}
	w.wantPickedRun(t, picked.Run.ID, saved, ed)
	if got := w.text(t, `SELECT prompt FROM run_rows WHERE id = $1`, picked.Run.ID); got != "Which routes carry the 5xx?" {
		t.Errorf("the run's prompt = %q", got)
	}
	if got := w.text(t, `SELECT refs #>> '{mentions,0,id}' FROM messages WHERE id = $1`, id(t, picked.MessageID)); got != saved.String() {
		t.Errorf("the recorded mention = %q", got)
	}

	observation := w.observation(t, ed, w.general, "Outage")
	responder := func() string {
		return w.text(t, `SELECT coalesce(responder_id::text, '-') FROM conversations WHERE observation_id = $1 AND visibility = 'shared'`, observation)
	}
	page := w.open(t, "ed", `{"target":"observation:`+observation.String()+`","body":"`+savedToken("Watcher", saved)+` what broke?"}`)
	if page.Message.Run == nil || page.Message.RunRefusal != nil {
		t.Fatalf("page = %+v", page.Message)
	}
	w.wantPickedRun(t, page.Message.Run.ID, saved, ed)
	if a := page.Thread.Agent; a == nil || a.Kind != "saved" || a.ID == nil || *a.ID != saved.String() {
		t.Errorf("page thread agent = %+v", a)
	}
	if got := responder(); got != saved.String() {
		t.Errorf("responder = %s, want the saved agent %s", got, saved)
	}
	again := w.reply(t, "ed", page.Thread.ID, `{"body":"and the latency?"}`)
	if again.Message.Run == nil {
		t.Errorf("a plain reply in the page discussion = %+v", again.Message)
	}
	w.wantNoSavedAgentRuns(t, saved)
}

func TestASavedAgentTheWriterMayNotRunOrThatIsPausedIsRefusedInASharedChat(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	w.user(t, "bo", auth.RoleEditor)
	w.user(t, "ada", auth.RoleAdmin)
	board := w.dashboard(t, ed, w.general, "Checkout")
	mine := w.agentOfKind(t, ed, bylineCase{kind: "saved", agent: "Watcher"})
	threads := "/api/v1/threads"
	body := func(agent pgtype.UUID) string {
		return `{"target":"dashboard:` + board.String() + `","body":"` + savedToken("Watcher", agent) + ` look"}`
	}
	opened := w.open(t, "ed", `{"target":"dashboard:`+board.String()+`","body":"Looks off"}`)
	chat := w.uuid(t, `SELECT conversation_id FROM messages WHERE id = $1`, id(t, opened.Message.ID)).String()
	pick := `{"body":"hi","agent":{"kind":"saved","id":"` + mine.String() + `"}}`

	wantError(t, w.api.do(t, "bo", http.MethodPost, threads, body(mine)), http.StatusUnprocessableEntity, "invalid_mention", "")
	wantCode(t, w, "bo", "/api/v1/chats/"+chat+"/messages", pick, http.StatusUnprocessableEntity, "invalid_responder")
	if byAdmin := w.open(t, "ada", body(mine)); byAdmin.Message.Run == nil {
		t.Errorf("an Admin's mention of a saved agent = %+v", byAdmin.Message)
	}

	started := w.open(t, "ed", body(mine))
	if started.Message.Run == nil {
		t.Fatalf("started = %+v", started.Message)
	}
	w.exec(t, `UPDATE agents SET state = 'paused' WHERE id = $1`, mine)
	wantError(t, w.api.do(t, "ed", http.MethodPost, threads, body(mine)), http.StatusUnprocessableEntity, "invalid_mention", "")
	wantCode(t, w, "ed", "/api/v1/chats/"+chat+"/messages", pick, http.StatusUnprocessableEntity, "invalid_responder")
	paused := w.reply(t, "ed", started.Thread.ID, `{"body":"still there?"}`)
	if paused.Message.Run != nil || paused.Message.RunRefusal == nil || paused.Message.RunRefusal.Code != "agent_not_yours" {
		t.Errorf("a plain reply to a paused saved agent = %+v", paused.Message)
	}
	if a := paused.Thread.Agent; a == nil || a.Kind != "saved" {
		t.Errorf("the thread's agent after the refusal = %+v", a)
	}

	w.exec(t, `UPDATE agents SET state = 'active' WHERE id = $1`, mine)
	if resumed := w.reply(t, "ed", started.Thread.ID, `{"body":"and now?"}`); resumed.Message.Run == nil {
		t.Errorf("a plain reply once the agent is active again = %+v", resumed.Message)
	}

	w.exec(t, `DELETE FROM agents WHERE id = $1`, mine)
	wantError(t, w.api.do(t, "ed", http.MethodPost, threads, body(mine)), http.StatusUnprocessableEntity, "invalid_mention", "")
	gone := w.reply(t, "ed", started.Thread.ID, `{"body":"hello?"}`)
	if gone.Message.Run != nil || gone.Thread.Agent != nil {
		t.Errorf("after the delete = %+v %+v", gone.Thread, gone.Message)
	}
}
