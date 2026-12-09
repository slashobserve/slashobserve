package contract

import (
	"encoding/json"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

var checkoutAnswer = map[string]any{"title": "Checkout waits on payments", "markdown": "Most of the checkout time is the payment call."}

func TestAnInvestigationFromAChatWithoutAnObservationStaysPrivateUntilSaved(t *testing.T) {
	s := boot(t, dbtest.New(t))
	ada, bea := s.member("Ada", "editor"), s.member("Bea", "editor")
	s.want(ada, "POST", "/folders", map[string]any{"title": "Payments"}, 201)
	run := runOf(s.want(ada, "POST", "/observe", map[string]any{"kind": "investigate", "prompt": "Why did checkout slow down at 09:00?"}, 202))
	if run["investigation"] != true || run["observation_id"] != nil {
		t.Fatalf("the investigation started with observation %v", run["observation_id"])
	}
	c := s.claimBuiltIn(run["id"].(string))
	s.answer(s.harness, c, checkoutAnswer)
	done := s.run(ada, run["id"].(string))["request"].(map[string]any)
	if done["state"] != "succeeded" || done["observation_id"] != nil {
		t.Fatalf("the investigation ended %v in observation %v", done["state"], done["observation_id"])
	}
	if r := s.as(bea, "GET", "/observe/"+run["id"].(string), nil); r.status != 404 {
		t.Errorf("another person reads the private investigation: %s", statusText(r))
	}
	for _, p := range []person{ada, bea} {
		if n := num(s.want(p, "GET", "/observations", nil, 200)["total_count"]); n != 0 {
			t.Errorf("%s lists %d observations before the save", p.name, n)
		}
	}
	saved := s.as(ada, "POST", "/observe/"+run["id"].(string)+"/observation", nil)
	if saved.status != 201 {
		t.Fatalf("saving the investigation = %s", statusText(saved))
	}
	if n := num(s.want(ada, "GET", "/observations", nil, 200)["total_count"]); n != 1 {
		t.Errorf("the requester lists %d observations after the save", n)
	}
}

func TestSharingAnAnswerDoesWhatItsPreviewShowsAndAWithdrawKeepsASavedAnswer(t *testing.T) {
	s := boot(t, dbtest.New(t))
	ada, bea := s.member("Ada", "editor"), s.member("Bea", "editor")
	_, dash := s.folderAndDashboard(ada, "Checkout")
	run := runOf(s.want(ada, "POST", "/observe", map[string]any{"prompt": "Why is checkout slow?", "dashboard_id": dash}, 202))
	runID := run["id"].(string)
	s.answer(s.harness, s.claimBuiltIn(runID), checkoutAnswer)

	if r := s.as(bea, "GET", "/observe/"+runID+"/share-preview", nil); r.status != 404 {
		t.Errorf("another person previews the share: %s", statusText(r))
	}
	preview := s.want(ada, "GET", "/observe/"+runID+"/share-preview", nil, 200)
	shared := s.want(ada, "POST", "/observe/"+runID+"/share", map[string]any{}, 201)
	threadID, _ := shared["thread_id"].(string)
	if threadID == "" {
		t.Fatalf("the share answered %v", shared)
	}
	target, _ := preview["target"].(map[string]any)
	if target["kind"] != "dashboard" || target["id"] != dash || target["new_thread"] != true {
		t.Errorf("the preview names target %v, the share opened thread %s on dashboard %s", target, threadID, dash)
	}
	if opened := s.one(`SELECT dashboard_id::text FROM threads WHERE id = $1`, threadID); opened != dash {
		t.Errorf("the share opened its thread on %v, the preview said %s", opened, dash)
	}

	again := s.as(ada, "POST", "/observe/"+runID+"/share", map[string]any{})
	if again.status != 200 || again.json(t)["replayed"] != true {
		t.Errorf("a repeated share = %s", statusText(again))
	}
	threads := s.want(bea, "GET", "/threads?target=dashboard:"+dash, nil, 200)
	raw, _ := json.Marshal(threads)
	if !json.Valid(raw) || !contains(string(raw), "Checkout waits on payments") {
		t.Errorf("another person does not read the shared answer: %s", raw)
	}
	if r := s.as(ada, "DELETE", "/threads/"+threadID+"/share", nil); r.status != 204 {
		t.Errorf("withdrawing the share = %s", statusText(r))
	}

	folder := s.want(ada, "POST", "/folders", map[string]any{"title": "Incidents"}, 201)["id"].(string)
	obs := id(s.want(ada, "POST", "/observations", map[string]any{"title": "Checkout latency", "folder_id": folder}, 201), "observation", "id")
	home := runOf(s.want(ada, "POST", "/observe", map[string]any{"prompt": "Is checkout slow for everyone?", "observation_id": obs}, 202))
	homeID := home["id"].(string)
	s.answer(s.harness, s.claimBuiltIn(homeID), checkoutAnswer)
	pagePreview := s.want(ada, "GET", "/observe/"+homeID+"/share-preview", nil, 200)
	if target, _ := pagePreview["target"].(map[string]any); target["on_the_page"] != true {
		t.Errorf("the preview of an answer about an observation targets %v", target)
	}
	onPage := s.want(ada, "POST", "/observe/"+homeID+"/share", map[string]any{}, 201)
	kept := s.as(ada, "POST", "/observe/"+homeID+"/observation", nil)
	if kept.status != 200 || kept.json(t)["outcome"] != "kept" {
		t.Fatalf("saving an answer shown on the page = %s", statusText(kept))
	}
	if r := s.as(ada, "DELETE", "/threads/"+onPage["thread_id"].(string)+"/share", nil); r.status != 204 && r.status != 409 {
		t.Errorf("withdrawing the page share = %s", statusText(r))
	}
	page := s.want(bea, "GET", "/observations/"+obs, nil, 200)
	raw, _ = json.Marshal(page)
	if !contains(string(raw), homeID) && !contains(string(raw), "Checkout waits on payments") {
		t.Errorf("the observation lost the kept answer: %s", raw)
	}
}

func contains(s, sub string) bool { return len(sub) == 0 || indexOf(s, sub) >= 0 }

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestABuiltInRevisionEndsInAProposal(t *testing.T) {
	s := boot(t, dbtest.New(t))
	ada := s.member("Ada", "editor")
	_, dash := s.folderAndDashboard(ada, "Checkout")
	run := runOf(s.want(ada, "POST", "/observe", map[string]any{"kind": "revise", "prompt": "Add a second notes panel", "dashboard_id": dash}, 202))
	c := s.claimBuiltIn(run["id"].(string))
	panel := map[string]any{"id": "more", "type": "text", "title": "More notes", "gridPos": map[string]any{"x": 12, "y": 0, "w": 12, "h": 6}, "content": "More checkout notes"}
	saved := s.tool(c.token, "update_panels", map[string]any{"summary": "Add more notes", "upsert": []any{panel}})
	if saved.isError {
		t.Fatalf("update_panels: %s (tools %v)", saved.text, s.toolNames(c.token))
	}
	args := map[string]any{"run_id": c.runID, "attempt": c.attempt, "claim_epoch": c.epoch, "outcome": "succeeded", "commit": true}
	s.mustTool(s.harness, "finish_run", args)
	done := s.run(ada, run["id"].(string))["request"].(map[string]any)
	if done["result_kind"] != "proposal" || done["proposal_id"] == nil {
		t.Fatalf("the revision ended as %v with proposal %v (state %v)", done["result_kind"], done["proposal_id"], done["state"])
	}
	if v := s.one(`SELECT latest_version FROM dashboards WHERE id = $1`, dash); v != int64(1) {
		t.Errorf("the revision saved version %v instead of proposing", v)
	}
}

func TestASavedAgentStopsWakingOnceItsMonthlyBudgetIsSpent(t *testing.T) {
	s := boot(t, dbtest.New(t))
	ada := s.member("Ada", "editor")
	folder := s.want(ada, "POST", "/folders", map[string]any{"title": "Payments"}, 201)["id"].(string)
	agent := s.want(ada, "POST", "/saved-agents", map[string]any{"name": "Checkout watcher", "instructions": "Watch checkout.", "folder_ids": []string{folder}, "monthly_cap_usd": 5, "cost_cap_usd": 1}, 201)
	if agent["monthly_cap_usd"] != float64(5) || agent["cost_cap_usd"] != float64(1) {
		t.Errorf("the agent keeps caps %v and %v", agent["monthly_cap_usd"], agent["cost_cap_usd"])
	}
	agentID := agent["id"].(string)
	woke := s.want(ada, "POST", "/saved-agents/"+agentID+"/run", nil, 202)
	c := s.claimBuiltIn(woke["run_id"].(string))
	s.mustTool(s.harness, "report_run", map[string]any{"run_id": c.runID, "attempt": c.attempt, "claim_epoch": c.epoch, "usage": map[string]any{"provider": "replay", "model": "replay", "input_tokens": 10, "output_tokens": 10, "cost_usd": 6}})
	s.finish(s.harness, c, "failed", "over budget")
	spent := s.as(ada, "POST", "/saved-agents/"+agentID+"/run", nil)
	if spent.status != 409 || spent.json(t)["code"] != "saved_agent_budget_spent" {
		t.Errorf("Run now after spending 6 of a 5 dollar month = %s", statusText(spent))
	}
}
