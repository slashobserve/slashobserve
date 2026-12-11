package tools_test

import (
	"testing"
)

func TestMergeAgentDraftSavesTheChangeAsOneVersion(t *testing.T) {
	t.Parallel()
	model := &scriptedModel{}
	w := newWorld(t, nil, model.option)
	id := w.savedAgent(map[string]any{"datasource_uids": []string{"prom"}, "cost_cap_usd": 0.5, "monthly_cap_usd": 20, "triggers": []any{onNewObservations, everyHour}}).str("id")
	version := w.ok(w.editor, "get_saved_agent", map[string]any{"id": id}).body["version"].(float64)

	submit := called("submit_agent", agentSubmission(map[string]any{"cost_cap_usd": 0.25, "triggers": []any{onNewObservations, onNewDashboards}}))
	draft := draftOf(t, w.agentDraft(model, map[string]any{"request": "watch new dashboards, stop the hourly run, spend less", "agent_id": id}, submit))

	wantCode(t, w.call(w.viewer, "merge_agent_draft", map[string]any{"agent_id": id, "draft": draft}), "not_found")
	wantCode(t, w.call(w.editor, "merge_agent_draft", map[string]any{"agent_id": w.savedAgent(map[string]any{"name": "Other watcher"}).str("id"), "draft": draft}), "invalid_request")
	wantCode(t, w.call(w.editor, "merge_agent_draft", map[string]any{"agent_id": id, "draft": map[string]any{"number": 1, "name": "Checkout watcher"}}), "invalid_request")

	merged := w.ok(w.editor, "merge_agent_draft", map[string]any{"agent_id": id, "draft": draft})
	if merged.body["version"] != version+1 || merged.body["cost_cap_usd"] != 0.25 {
		t.Errorf("merged = %s, want version %v with the new budget", merged.raw, version+1)
	}
	if kinds := w.triggerIDs(id); kinds["schedule"] != "" || kinds["event"] == "" {
		t.Errorf("triggers after the merge = %v, want the hourly run gone", kinds)
	}
	if n := w.count(`SELECT count(*) FROM agent_triggers WHERE agent_id = $1`, id); n != 2 {
		t.Errorf("the merge left %d triggers, want 2", n)
	}

	wantCode(t, w.call(w.editor, "merge_agent_draft", map[string]any{"agent_id": id, "draft": draft}), "version_conflict")
}

func TestMergeAgentDraftRefusesADraftThatChangesNothing(t *testing.T) {
	t.Parallel()
	model := &scriptedModel{}
	w := newWorld(t, nil, model.option)
	id := w.savedAgent(map[string]any{"datasource_uids": []string{"prom"}, "cost_cap_usd": 0.3, "monthly_cap_usd": 7, "triggers": []any{onNewObservations}}).str("id")
	draft := draftOf(t, w.agentDraft(model, map[string]any{"request": "spend less", "agent_id": id}, called("submit_agent", agentSubmission(map[string]any{"cost_cap_usd": 0.2, "monthly_cap_usd": 7, "triggers": []any{onNewObservations}}))))
	draft["cost_cap_usd"] = 0.3
	wantCode(t, w.call(w.editor, "merge_agent_draft", map[string]any{"agent_id": id, "draft": draft}), "invalid_request")
	wantCode(t, w.call(w.editor, "merge_agent_draft", map[string]any{"agent_id": "nope", "draft": draft}), "not_found")
}
