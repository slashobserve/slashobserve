package tools_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/agent/tools"
	"github.com/slashobserve/slashobserve/internal/auth"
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

	inv := tools.Run{Mode: tools.ModeInvestigate, RequestID: w.request(w.editor, "ask", nil)}
	if got := w.callIn(w.editor, inv, "list_comments", map[string]any{"target": target}); got.raw != w.callIn(w.editor, inv, "list_threads", map[string]any{"target": target}).raw {
		t.Errorf("list_comments in a run = %s", got.raw)
	}
}
