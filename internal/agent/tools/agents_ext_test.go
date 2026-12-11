package tools_test

import (
	"testing"
)

func TestListAgentsListsEveryKindTheKeyCanSeeAndFilters(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)
	w.savedAgent(nil)

	listed := w.ok(w.editor, "list_agents", nil)
	kinds := map[string]int{}
	for _, a := range listed.list("agents") {
		kinds[a.(map[string]any)["kind"].(string)]++
	}
	if kinds["builtin"] != 1 || kinds["saved"] != 1 {
		t.Errorf("list_agents = %s, want Observer and the saved agent", listed.raw)
	}
	wantTotalCount(t, listed, 2)

	saved := w.ok(w.editor, "list_agents", map[string]any{"kind": "saved", "state": "active"})
	wantTotalCount(t, saved, 1)
	if got := saved.list("agents")[0].(map[string]any); got["name"] != "Checkout watcher" || got["owner"] == nil {
		t.Errorf("list_agents kind=saved = %s", saved.raw)
	}
	wantTotalCount(t, w.ok(w.viewer, "list_agents", map[string]any{"kind": "saved"}), 0)
	named := w.ok(w.editor, "list_agents", map[string]any{"q": " WATCHER "})
	if wantTotalCount(t, named, 1); named.list("agents")[0].(map[string]any)["name"] != "Checkout watcher" {
		t.Errorf("list_agents q=watcher = %s", named.raw)
	}

	paged := w.ok(w.editor, "list_agents", map[string]any{"limit": 1})
	if len(paged.list("agents")) != 1 || paged.body["next_cursor"] == nil {
		t.Fatalf("limit 1 = %s", paged.raw)
	}
	next := w.ok(w.editor, "list_agents", map[string]any{"limit": 1, "cursor": paged.body["next_cursor"]})
	if len(next.list("agents")) != 1 || next.body["next_cursor"] != nil {
		t.Errorf("second page = %s", next.raw)
	}
}

func TestListAgentsRefusesWhatItCannotRead(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)
	for _, in := range []map[string]any{{"kind": "robot"}, {"state": "asleep"}, {"owner": "ada"}, {"cursor": "%%"}, {"limit": 0}, {"q": "  "}, {"q": ""}} {
		wantCode(t, w.call(w.editor, "list_agents", in), "invalid_request")
	}
}
