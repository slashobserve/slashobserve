package tools_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/agent/tools"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func TestTheOldNamesOfTheThreadToolsAnswerLikeTheNewOnes(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)
	carl := w.user("carl", auth.RoleCommenter)
	target := "dashboard:" + w.dashboard(w.editor, w.general, "Shop")

	wantCode(t, w.call(w.viewer, "create_comment", map[string]any{"target": target, "body": "hi"}), "forbidden_role")
	created := w.ok(carl, "create_comment", map[string]any{"target": target, "body": "Why is this flat?", "panel_id": "note"})
	cid, _ := created.body["comment"].(map[string]any)["id"].(string)
	if cid == "" {
		t.Fatalf("create_comment = %s", created.raw)
	}
	old, current := w.ok(w.viewer, "list_comments", map[string]any{"target": target}), w.ok(w.viewer, "list_threads", map[string]any{"target": target})
	wantIn(t, old, cid, "Why is this flat?")
	if old.raw != current.raw {
		t.Errorf("list_comments = %s, list_threads = %s", old.raw, current.raw)
	}
	w.ok(carl, "resolve_comment", map[string]any{"comment_id": cid})
	wantIn(t, w.ok(w.viewer, "list_threads", map[string]any{"target": target, "status": "resolved"}), cid)
	w.ok(carl, "reopen_comment", map[string]any{"comment_id": cid})
	wantIn(t, w.ok(w.viewer, "list_threads", map[string]any{"target": target}), cid)

	replied := w.ok(w.editor, "reply_to_comment", map[string]any{"comment_id": cid, "body": "Deploy at 10"})
	reply := replied.str("message_id")
	if reply == "" {
		t.Fatalf("reply_to_comment = %s", replied.raw)
	}
	w.ok(w.editor, "reply_to_comment", map[string]any{"comment_id": reply, "body": "Deployed"})
	w.ok(w.editor, "post_message", map[string]any{"thread_id": reply, "body": "Rolled back"})
	wantIn(t, w.ok(w.viewer, "list_threads", map[string]any{"target": target}), `"body":"Deploy at 10"`, `"body":"Deployed"`, `"body":"Rolled back"`)

	inv := tools.Run{Mode: tools.ModeInvestigate, RequestID: w.request(w.editor, "ask", nil)}
	if got := w.callIn(w.editor, inv, "list_comments", map[string]any{"target": target}); got.raw != w.callIn(w.editor, inv, "list_threads", map[string]any{"target": target}).raw {
		t.Errorf("list_comments in a run = %s", got.raw)
	}
}

func TestASavedAgentWithAnOldNameOnItsAllowlistKeepsTheToolAndCanBeEdited(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)
	target := "dashboard:" + w.dashboard(w.editor, w.general, "Shop")
	req := revisions.Request{
		ID: "0190a5c0-0000-7000-8000-00000000abcd", Intent: revisions.IntentAsk, Investigation: true,
		SavedAgent: &revisions.AgentScope{ID: "a1", Tools: []string{"list_comments"}},
	}
	run, err := tools.RunFor(req)
	if err != nil {
		t.Fatal(err)
	}
	run.RequestID = w.request(w.editor, "ask", nil)
	for _, name := range []string{"list_comments", "list_threads"} {
		if o := w.callIn(w.editor, run, name, map[string]any{"target": target}); o.IsError {
			t.Errorf("%s on an allowlist naming list_comments = %s", name, o.raw)
		}
	}
	if err := w.reg.CheckAllowlist(w.t.Context(), w.editor, []string{"list_comments", "query_range"}); err != nil {
		t.Errorf("editing an allowlist that names list_comments: %v", err)
	}
}
