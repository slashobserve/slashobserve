package conversations_test

import (
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

type bylineCase struct {
	kind      string
	agent     string
	wantKind  string
	wantName  string
	wantLabel string
	wantRun   bool
	origin    string
	client    string
}

var bylineCases = []bylineCase{
	{kind: "builtin", agent: "Observer", wantKind: "builtin", wantName: "Observer", wantLabel: "Observer", wantRun: true},
	{kind: "saved", agent: "Checkout watcher", wantKind: "saved", wantName: "Checkout watcher", wantLabel: "Checkout watcher", wantRun: true},
	{kind: "a2a", agent: "Incident bot", wantKind: "a2a", wantName: "Incident bot", wantLabel: "Incident bot", wantRun: true},
	{kind: "service_account", agent: "pager", wantKind: "service_account", wantName: "pager", wantLabel: "pager", wantRun: true},
	{kind: "mcp", agent: "claude-code", wantKind: "mcp", wantName: "Claude Code", wantLabel: "ed", wantRun: false, origin: "mcp", client: "claude-code"},
}

func (w *world) agentOfKind(t *testing.T, owner auth.Principal, c bylineCase) pgtype.UUID {
	t.Helper()
	switch c.kind {
	case "builtin":
		return pgtype.UUID{}
	case "saved":
		return w.uuid(t, `INSERT INTO agents (workspace_id, name, owner_kind, owner_id, instructions, cost_cap_usd) VALUES (`+workspaceLiteral+`, $2, 'user', $1, 'x', 1) RETURNING id`, id(t, owner.ID), c.agent)
	case "a2a":
		return w.a2aAgent(t, owner, c.agent)
	case "service_account":
		return w.uuid(t, `INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, service_account_id) VALUES (`+workspaceLiteral+`, $1, 'user', 1, $2) RETURNING id`, c.agent, w.runner(t, c.agent))
	}
	grant := w.grant(t, owner, c.agent)
	return w.uuid(t, `INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, grant_id) VALUES (`+workspaceLiteral+`, $1, 'user', 1, $2) RETURNING id`, c.agent, grant)
}

func wantByline(t *testing.T, site string, c bylineCase, got actorOut) {
	t.Helper()
	switch {
	case got.Agent == nil:
		t.Errorf("%s, %s run: no agent in %+v", site, c.kind, got)
		return
	case got.Agent.Kind != c.wantKind || got.Agent.Name != c.wantName:
		t.Errorf("%s, %s run: agent %+v, want %s %q", site, c.kind, *got.Agent, c.wantKind, c.wantName)
	case got.Label != c.wantLabel:
		t.Errorf("%s, %s run: label %q, want %q", site, c.kind, got.Label, c.wantLabel)
	case (got.RunID != nil) != c.wantRun:
		t.Errorf("%s, %s run: run_id %v, want it present %v", site, c.kind, got.RunID, c.wantRun)
	}
}

func TestAThreadMessageAndItsQuoteNameTheAgentOfTheRunThatWroteIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	thread, run := w.asked(t, "ed", board, "@observe look")
	w.exec(t, `UPDATE runs SET state = 'succeeded' WHERE id = $1`, run)
	w.ended(t, run)
	replyID := w.text(t, `SELECT id::text FROM messages WHERE run_id = $1`, run)
	wantStatus(t, w.api.do(t, "ed", "POST", "/api/v1/threads/"+thread+"/messages", `{"body":"thanks","reply_to_id":"`+replyID+`"}`), http.StatusCreated)

	for _, c := range bylineCases {
		w.exec(t, `UPDATE runs SET agent_id = $2 WHERE id = $1`, run, w.agentOfKind(t, ed, c))
		w.exec(t, `UPDATE messages SET origin = NULLIF($2, ''), origin_client = NULLIF($3, '') WHERE run_id = $1`, run, c.origin, c.client)
		p := w.list(t, "ed", "target=dashboard:"+board.String())
		var written, quoting *message
		for i := range p.Messages {
			switch m := &p.Messages[i]; {
			case m.ID == replyID:
				written = m
			case m.ReplyTo != nil:
				quoting = m
			}
		}
		if written == nil || quoting == nil {
			t.Fatalf("%s: messages = %+v", c.kind, p.Messages)
		}
		wantByline(t, "a thread message", c, written.Actor)
		wantByline(t, "a quoted message", c, quoting.ReplyTo.Actor)
	}
}

func TestAChatMessageNamesTheAgentOfTheRunThatWroteIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ada := w.user(t, "ed", auth.RoleEditor)
	started, err := w.queue.Start(ctxAs(t, ada), ada, revisions.StartRequest{Prompt: new("Why is checkout slow?"), NewChat: new(true)})
	if err != nil {
		t.Fatal(err)
	}
	chat := started.ChatID.String()
	w.exec(t, `INSERT INTO messages (workspace_id, conversation_id, run_id, kind, author_kind, author_id, author_name, body) VALUES (`+workspaceLiteral+`, $1, $2, 'message', 'user', $3, 'ed', 'It is the cache.')`,
		started.ChatID, started.ID, id(t, ada.ID))

	for _, c := range bylineCases {
		w.exec(t, `UPDATE runs SET agent_id = $2 WHERE id = $1`, started.ID, w.agentOfKind(t, ada, c))
		w.exec(t, `UPDATE messages SET origin = NULLIF($2, ''), origin_client = NULLIF($3, '') WHERE run_id = $1`, started.ID, c.origin, c.client)
		read := decode[chatMessagesBody](t, w.api.do(t, "ed", http.MethodGet, "/api/v1/chats/"+chat+"/messages", ""))
		var found bool
		for _, m := range read.Messages {
			if m.Body == "It is the cache." {
				found = true
				wantByline(t, "a chat message", c, m.Actor)
			}
		}
		if !found {
			t.Fatalf("%s: no run message in %+v", c.kind, read.Messages)
		}
	}
}
