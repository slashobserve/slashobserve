package tools_test

import (
	"testing"

	"github.com/google/uuid"
)

func TestTheCommentsOfAThreadWithALegacyIdTellTheRootFromTheReplies(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)
	target := "dashboard:" + w.dashboard(w.editor, w.general, "Shop")
	opened := w.ok(w.editor, "open_thread", map[string]any{"target": target, "body": "looks off"})
	root, _ := opened.body["comment"].(map[string]any)["id"].(string)
	legacy := uuid.NewString()
	w.exec(`UPDATE messages SET legacy_thread_id = $1 WHERE id = $2`, legacy, root)
	w.ok(w.editor, "post_message", map[string]any{"thread_id": legacy, "body": "agreed"})

	read := w.ok(w.viewer, "read_thread", map[string]any{"thread_id": legacy})
	comments, _ := read.body["comments"].([]any)
	if len(comments) != 2 {
		t.Fatalf("read_thread = %s", read.raw)
	}
	first, _ := comments[0].(map[string]any)
	second, _ := comments[1].(map[string]any)
	if first["id"] != root || first["parent_id"] != nil {
		t.Errorf("the root = %v, want no parent", first)
	}
	if second["parent_id"] != legacy {
		t.Errorf("the reply's parent = %v, want %s", second["parent_id"], legacy)
	}

	listed := w.ok(w.viewer, "list_threads", map[string]any{"target": target})
	rows, _ := listed.body["comments"].([]any)
	if len(rows) != 1 {
		t.Fatalf("list_threads = %s", listed.raw)
	}
	if row, _ := rows[0].(map[string]any); row["unread"] != true {
		t.Errorf("the root of the unread thread = %v, want unread", row)
	}
}
