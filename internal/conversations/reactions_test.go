package conversations_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/conversations"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

type reactionsOut struct {
	MessageID string        `json:"message_id"`
	Reactions []reactionOut `json:"reactions"`
}

func (w *world) react(t *testing.T, as, method, message, emoji string) *reactionsOut {
	t.Helper()
	rec := w.api.do(t, as, method, "/api/v1/messages/"+message+"/reactions/"+url.PathEscape(emoji), "")
	if rec.Code != http.StatusOK {
		t.Fatalf("%s %s %s = %d %s", as, method, emoji, rec.Code, rec.Body)
	}
	got := decode[reactionsOut](t, rec)
	return &got
}

func summary(list []reactionOut) string {
	out := ""
	for _, r := range list {
		mine := ""
		if r.Mine {
			mine = "*"
		}
		names := ""
		for _, a := range r.Actors {
			names += " " + a.Kind + ":" + a.Name
		}
		out += fmt.Sprintf("[%s %d%s%s]", r.Emoji, r.Count, mine, names)
	}
	return out
}

func TestAReactionIsAToggleEachReaderSeesWithTheirOwnMarked(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	w.user(t, "co", auth.RoleCommenter)
	w.user(t, "vi", auth.RoleViewer)
	w.key(t, "bot", auth.RoleViewer)
	board := w.dashboard(t, ed, w.general, "Checkout")
	th := w.open(t, "ed", `{"target":"dashboard:`+board.String()+`","body":"Look"}`)
	root := th.Message.ID

	if got := summary(w.react(t, "co", "PUT", root, "👀").Reactions); got != "[👀 1* person:co]" {
		t.Errorf("first = %s", got)
	}
	if got := summary(w.react(t, "co", "PUT", root, "👀").Reactions); got != "[👀 1* person:co]" {
		t.Errorf("again = %s", got)
	}
	if got := summary(w.react(t, "vi", "PUT", root, "👀").Reactions); got != "[👀 2* person:co person:vi]" {
		t.Errorf("a viewer = %s", got)
	}
	if got := summary(w.react(t, "bot", "PUT", root, "✅").Reactions); got != "[👀 2 person:co person:vi][✅ 1* agent:bot]" {
		t.Errorf("a key = %s", got)
	}
	if got := summary(w.list(t, "ed", "target=dashboard:"+board.String()).Messages[0].Reactions); got != "[👀 2 person:co person:vi][✅ 1 agent:bot]" {
		t.Errorf("listed for ed = %s", got)
	}
	if got := summary(w.list(t, "co", "target=dashboard:"+board.String()).Messages[0].Reactions); got != "[👀 2* person:co person:vi][✅ 1 agent:bot]" {
		t.Errorf("listed for co = %s", got)
	}
	if got := summary(w.list(t, "bot", "target=dashboard:"+board.String()).Messages[0].Reactions); got != "[👀 2 person:co person:vi][✅ 1* agent:bot]" {
		t.Errorf("listed for the key = %s", got)
	}
	if got := summary(w.react(t, "co", "DELETE", root, "👀").Reactions); got != "[👀 1 person:vi][✅ 1 agent:bot]" {
		t.Errorf("removed = %s", got)
	}
	if got := summary(w.react(t, "co", "DELETE", root, "👀").Reactions); got != "[👀 1 person:vi][✅ 1 agent:bot]" {
		t.Errorf("removed twice = %s", got)
	}
	if n := w.count(t, `SELECT count(*) FROM agents WHERE service_account_id IS NOT NULL`); n != 1 {
		t.Errorf("agents for the key = %d", n)
	}
	if n := w.count(t, `SELECT count(*) FROM audit_events WHERE action LIKE '%react%'`); n != 0 {
		t.Errorf("reactions audited %d times", n)
	}
	reply := w.reply(t, "co", th.Thread.ID, `{"body":"On it"}`)
	if len(reply.Message.Reactions) != 0 || reply.Message.Reactions == nil {
		t.Errorf("a new reply's reactions = %#v", reply.Message.Reactions)
	}
	if got := summary(w.react(t, "ed", "PUT", reply.Message.ID, "👍").Reactions); got != "[👍 1* person:ed]" {
		t.Errorf("a reply = %s", got)
	}
	edited := w.api.do(t, "ed", "PATCH", "/api/v1/messages/"+root, `{"body":"Look here"}`)
	if got := summary(decode[opened](t, edited).Message.Reactions); got != "[👀 1 person:vi][✅ 1 agent:bot]" {
		t.Errorf("edited message's reactions = %s", got)
	}
}

func TestAReactionIsOneEmojiAndAMessageHoldsTwentyAtMost(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	w.user(t, "co", auth.RoleCommenter)
	board := w.dashboard(t, ed, w.general, "Checkout")
	root := w.open(t, "ed", `{"target":"dashboard:`+board.String()+`","body":"Look"}`).Message.ID

	for _, bad := range []string{"x", "👀👀", "👀 ", "1", ":eyes:", "🇺", "👀x"} {
		wantError(t, w.api.do(t, "co", "PUT", "/api/v1/messages/"+root+"/reactions/"+url.PathEscape(bad), ""), http.StatusUnprocessableEntity, "invalid_emoji", "")
	}
	for _, good := range []string{"👍🏽", "❤️", "🇮🇳", "1️⃣", "👩‍💻", "🏳️‍🌈", "🏴󠁧󠁢󠁳󠁣󠁴󠁿"} {
		w.react(t, "co", "PUT", root, good)
	}
	emojis := []string{"😀", "😃", "😄", "😁", "😆", "😅", "😂", "🤣", "😊", "😇", "🙂", "🙃", "😉"}
	for _, e := range emojis {
		w.react(t, "co", "PUT", root, e)
	}
	wantError(t, w.api.do(t, "ed", "PUT", "/api/v1/messages/"+root+"/reactions/"+url.PathEscape("🎉"), ""), http.StatusUnprocessableEntity, "too_many_reactions", "")
	if got := w.react(t, "ed", "PUT", root, "😀").Reactions[7]; got.Count != 2 || !got.Mine {
		t.Errorf("joining a used emoji = %+v", got)
	}
}

func TestOnlyReadersReactAndAReactionOnADashboardThreadIsLive(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ad := w.user(t, "ad", auth.RoleAdmin, "payments")
	w.user(t, "out", auth.RoleEditor)
	folder := w.restricted(t, "Payments", "payments")
	board := w.dashboard(t, ad, folder, "Ledger")
	root := w.open(t, "ad", `{"target":"dashboard:`+board.String()+`","body":"Look"}`).Message.ID

	wantError(t, w.api.do(t, "out", "PUT", "/api/v1/messages/"+root+"/reactions/"+url.PathEscape("👀"), ""), http.StatusNotFound, "not_found", "")
	wantError(t, w.api.do(t, "ad", "PUT", "/api/v1/messages/00000000-0000-0000-0000-000000000001/reactions/"+url.PathEscape("👀"), ""), http.StatusNotFound, "not_found", "")
	w.react(t, "ad", "PUT", root, "👀")
	if n := w.count(t, `SELECT count(*) FROM message_reactions`); n != 1 {
		t.Errorf("reactions = %d", n)
	}
}

func TestAnAgentInARunReactsAsItselfOnlyInItsConversationAndTenTimesAtMost(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	other := w.dashboard(t, ed, w.general, "Other")
	asked := w.open(t, "ed", `{"target":"dashboard:`+board.String()+`","body":"@observe why is it slow?"}`)
	elsewhere := w.open(t, "ed", `{"target":"dashboard:`+other.String()+`","body":"Elsewhere"}`)
	if asked.Message.Run == nil {
		t.Fatalf("no run: %+v", asked.Message)
	}
	as := conversations.Reactor{RunID: id(t, asked.Message.Run.ID), Agent: revisions.Assignee{Kind: revisions.AssignBuiltin}}
	ctx := ctxAs(t, ed)

	got, err := w.svc.React(ctx, ed, as, id(t, asked.Message.ID), "👀")
	if err != nil || summary(outOf(got)) != "[👀 1* agent:Observer]" {
		t.Fatalf("react = %v %v", summary(outOf(got)), err)
	}
	var invalid *conversations.InvalidInputError
	if _, err := w.svc.React(ctx, ed, as, id(t, elsewhere.Message.ID), "👀"); !errors.As(err, &invalid) || invalid.Code != conversations.CodeOutsideRun {
		t.Errorf("outside the run = %v", err)
	}
	for _, e := range []string{"😀", "😃", "😄", "😁", "😆", "😅", "😂", "🤣", "😊"} {
		if _, err := w.svc.React(ctx, ed, as, id(t, asked.Message.ID), e); err != nil {
			t.Fatalf("react %s: %v", e, err)
		}
	}
	if _, err := w.svc.React(ctx, ed, as, id(t, asked.Message.ID), "🎉"); !errors.As(err, &invalid) || invalid.Code != conversations.CodeReactionLimit {
		t.Errorf("the eleventh = %v", err)
	}
	if _, err := w.svc.Unreact(ctx, ed, as, id(t, asked.Message.ID), "😀"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.React(ctx, ed, as, id(t, asked.Message.ID), "🎉"); err != nil {
		t.Errorf("after taking one back = %v", err)
	}
	if n := w.count(t, `SELECT count(*) FROM message_reactions WHERE actor_kind = 'person'`); n != 0 {
		t.Errorf("the agent reacted as the person %d times", n)
	}
}

func TestOnlyTheOwnerAndAnAdminReactInAnOpenChat(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	co := w.user(t, "co", auth.RoleEditor)
	ad := w.user(t, "ad", auth.RoleAdmin)
	turn := w.chatAsk(t, ed, nil, nil)

	got, err := w.svc.React(ctxAs(t, ed), ed, conversations.Reactor{}, turn, "👀")
	if err != nil || summary(outOf(got)) != "[👀 1* person:ed]" {
		t.Fatalf("owner = %s %v", summary(outOf(got)), err)
	}
	if _, err := w.svc.React(ctxAs(t, co), co, conversations.Reactor{}, turn, "👀"); !errors.Is(err, conversations.ErrNotFound) {
		t.Errorf("another editor = %v", err)
	}
	if got, err := w.svc.React(ctxAs(t, ad), ad, conversations.Reactor{}, turn, "👀"); err != nil || summary(outOf(got)) != "[👀 2* person:ed person:ad]" {
		t.Errorf("admin = %s %v", summary(outOf(got)), err)
	}
	if _, err := w.svc.Unreact(ctxAs(t, ad), ad, conversations.Reactor{}, turn, "👀"); err != nil {
		t.Fatal(err)
	}
	if got, err := w.svc.Unreact(ctxAs(t, ed), ed, conversations.Reactor{}, turn, "👀"); err != nil || got == nil || len(got) != 0 {
		t.Errorf("the last one taken back = %#v %v", got, err)
	}
	w.exec(t, `INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id, archived_at) SELECT '00000000-0000-0000-0000-000000000001', owner_id, 'archive', 'conversation', id, now() FROM chats WHERE id = (SELECT conversation_id FROM messages WHERE id = $1)`, turn)
	if _, err := w.svc.React(ctxAs(t, ed), ed, conversations.Reactor{}, turn, "👀"); !errors.Is(err, conversations.ErrNotFound) {
		t.Errorf("archived = %v", err)
	}
}

func TestAConnectedAgentReactsAsItselfOnAnObservationsDiscussion(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	obs := w.observation(t, ed, w.general, "Cold cache")
	root := id(t, w.open(t, "ed", `{"target":"observation:`+obs.String()+`","body":"Look"}`).Message.ID)
	as := conversations.Reactor{Agent: revisions.Assignee{Kind: revisions.AssignGrant, ID: w.grant(t, ed, "claude-code")}}

	got, err := w.svc.React(ctxAs(t, ed), ed, as, root, "👀")
	if err != nil || len(got) != 1 || got[0].Actors[0].Kind != conversations.ReactorAgent || got[0].Actors[0].Name != "claude-code" || !got[0].Mine {
		t.Fatalf("react = %+v %v", got, err)
	}
	if n := w.count(t, `SELECT count(*) FROM message_reactions WHERE actor_kind = 'person'`); n != 0 {
		t.Errorf("the agent reacted as its person %d times", n)
	}
	missing := conversations.Reactor{RunID: id(t, "00000000-0000-0000-0000-000000000009")}
	if _, err := w.svc.React(ctxAs(t, ed), ed, missing, root, "👀"); !errors.Is(err, conversations.ErrNotFound) {
		t.Errorf("an unknown run = %v", err)
	}
}

func outOf(list []conversations.Reaction) []reactionOut {
	out := make([]reactionOut, 0, len(list))
	for _, r := range list {
		o := reactionOut{Emoji: r.Emoji, Count: r.Count, Mine: r.Mine}
		for _, a := range r.Actors {
			o.Actors = append(o.Actors, struct {
				Kind string `json:"kind"`
				ID   string `json:"id"`
				Name string `json:"name"`
			}{a.Kind, a.ID, a.Name})
		}
		out = append(out, o)
	}
	return out
}
