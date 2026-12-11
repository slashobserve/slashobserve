package contract

import (
	"testing"
)

func TestASavedAgentRunAnswersInAThreadUnderItsWakeOrRunNowMessage(t *testing.T) {
	w := bootScene(t)
	agent := id(w.want(w.ada, "POST", "/saved-agents", map[string]any{
		"name": "Checkout watcher", "instructions": "Watch checkout latency.", "folder_ids": []string{w.folder},
	}, 201), "id")
	placed := func(run any) string {
		t.Helper()
		got, _ := w.one(`SELECT concat_ws('|', c.subject_kind, c.visibility, c.agent_id::text = $2, m.kind, m.author_name, m.body, r.thread_id = m.id, m.thread_id IS NULL)
			FROM runs r JOIN messages m ON m.id = r.message_id AND m.conversation_id = r.conversation_id JOIN conversations c ON c.id = r.conversation_id
			WHERE r.id = $1`, run, agent).(string)
		return got
	}

	ran := id(w.want(w.ada, "POST", "/saved-agents/"+agent+"/run", nil, 202), "run_id")
	if got := placed(ran); got != "agent|shared|t|system|Ada|Run now by Ada|t|t" {
		t.Errorf("Run now is placed %s, want a thread under a system message by Ada in the agent's shared chat", got)
	}

	w.want(w.ada, "POST", "/saved-agents/"+agent+"/triggers", map[string]any{"kind": "event", "event": map[string]any{"types": []string{"dashboard.created"}, "folder_id": w.folder}}, 201)
	w.dashboard(w.bea, "First")
	w.dashboard(w.bea, "Second")
	w.evaluateTriggersNow()
	var woke map[string]any
	for _, wake := range itemsOf(w.want(w.ada, "GET", "/saved-agents/"+agent+"/wakes", nil, 200), "wakes") {
		if wake["outcome"] == "woke" {
			woke = wake
		}
	}
	if woke == nil {
		t.Fatal("no wake woke the agent")
	}
	if got := placed(woke["run_id"]); got != "agent|shared|t|wake|Checkout watcher|"+woke["summary"].(string)+"|t|t" {
		t.Errorf("a woken run is placed %s, want a thread under a wake message with the firing's summary", got)
	}
	if got := w.one(`SELECT concat_ws('|', f.message_id = r.message_id, m.refs #>> '{wake,firing_id}' = f.id::text, m.refs #>> '{wake,trigger_kind}')
		FROM agent_trigger_firings f JOIN runs r ON r.id = f.run_id JOIN messages m ON m.id = r.message_id WHERE f.id = $1`, woke["id"]); got != "t|t|event" {
		t.Errorf("the firing and its wake message link as %v, want each naming the other", got)
	}
	if got := w.one(`SELECT count(*)::text FROM messages m JOIN conversations c ON c.id = m.conversation_id WHERE c.subject_kind = 'agent' AND c.agent_id = $1`, agent); got != "2" {
		t.Errorf("the agent's chat holds %v messages, want 2: a refused wake posts nothing", got)
	}
}
