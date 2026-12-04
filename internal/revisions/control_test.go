package revisions

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
)

func (w *world) failWith(id string, code FailureCode) {
	w.t.Helper()
	held := w.claim(builtin)
	if held.Request.ID != id {
		w.t.Fatalf("claimed %s, want %s", held.Request.ID, id)
	}
	if _, err := w.svc.End(w.t.Context(), held.Row, Ending{Failure: code, Message: string(code)}); err != nil {
		w.t.Fatal(err)
	}
}

func TestOnlyTheRequesterCancelsAndACanceledRunSettles(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada, grace, root := w.user("Ada", auth.RoleEditor), w.user("Grace", auth.RoleEditor), w.user("Root", auth.RoleAdmin)
	queued := w.ask(ada, "Queued question")
	w.want(grace, http.MethodPost, "/observe/"+queued+"/cancel", nil, http.StatusNotFound)
	w.want(root, http.MethodPost, "/observe/"+queued+"/cancel", nil, http.StatusNotFound)
	got := w.want(ada, http.MethodPost, "/observe/"+queued+"/cancel", nil, http.StatusOK)["request"].(map[string]any)
	if got["state"] != "canceled" || got["canceled_by"].(map[string]any)["name"] != "Ada" || got["can_cancel"] != false {
		t.Errorf("canceled queued run = %v", got)
	}
	if again := w.want(ada, http.MethodPost, "/observe/"+queued+"/cancel", nil, http.StatusOK)["request"].(map[string]any); again["state"] != "canceled" {
		t.Errorf("canceling twice = %v", again)
	}

	running := w.ask(ada, "Running question")
	held := w.claim(builtin)
	if got := w.want(ada, http.MethodPost, "/observe/"+running+"/cancel", nil, http.StatusOK)["request"].(map[string]any); got["state"] != "canceling" || got["cancel_requested_at"] == nil {
		t.Errorf("canceling a live run = %v", got)
	}
	if renewal, err := w.svc.RenewLease(t.Context(), held.Row); err != nil || !renewal.Canceled {
		t.Errorf("renewal = %+v, %v; want the cancel", renewal, err)
	}
	ended, err := w.svc.End(t.Context(), held.Row, Ending{Failure: FailureProviderError})
	if err != nil || ended.State != "canceled" || ended.FailureCode.String != string(FailureCanceled) {
		t.Errorf("a canceled run ends %s %s, %v", ended.State, ended.FailureCode.String, err)
	}

	stale := w.ask(ada, "Abandoned question")
	held = w.claim(builtin)
	w.expireLease(held.Row.ID)
	if got := w.want(ada, http.MethodPost, "/observe/"+stale+"/cancel", nil, http.StatusOK)["request"].(map[string]any); got["state"] != "canceled" {
		t.Errorf("canceling a run with an expired lease = %v", got)
	}

	done := w.ask(ada, "Finished question")
	w.failWith(done, FailureProviderError)
	got = w.want(ada, http.MethodPost, "/observe/"+done+"/cancel", nil, http.StatusConflict)
	if got["code"] != CodeRequestFinished || got["state"] != "failed" {
		t.Errorf("canceling a finished run = %v", got)
	}
	w.want(ada, http.MethodPost, "/observe/"+done+"/conclude", nil, http.StatusConflict)
	w.want(ada, http.MethodPost, "/observe/nope/cancel", nil, http.StatusBadRequest)
}

func TestAnInvestigationConcludesContinuesAndResumesOnlyAfterTheRightFailure(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada := w.user("Ada", auth.RoleEditor)
	investigate := func(prompt string) string {
		return w.start(ada, map[string]any{"prompt": prompt, "kind": "investigate"})["id"].(string)
	}

	live := investigate("Why did errors spike?")
	held := w.claim(builtin)
	first := w.want(ada, http.MethodPost, "/observe/"+live+"/conclude", nil, http.StatusOK)["request"].(map[string]any)
	if first["conclude_requested_at"] == nil || first["investigation"] != true {
		t.Fatalf("conclude = %v", first)
	}
	if again := w.want(ada, http.MethodPost, "/observe/"+live+"/conclude", nil, http.StatusOK)["request"].(map[string]any); again["conclude_requested_at"] != first["conclude_requested_at"] {
		t.Errorf("a second conclude moved the request time: %v", again)
	}
	if renewal, err := w.svc.RenewLease(t.Context(), held.Row); err != nil || !renewal.Conclude {
		t.Errorf("renewal = %+v, %v", renewal, err)
	}
	ended, err := w.svc.End(t.Context(), held.Row, Ending{})
	if err != nil || ended.FailureCode.String != string(FailureNoFinding) {
		t.Errorf("an investigation without a finding ends %s, %v", ended.FailureCode.String, err)
	}
	if got := w.want(ada, http.MethodPost, "/observe/"+live+"/resume", nil, http.StatusConflict); got["code"] != CodeNotContinuable || got["reason"] != ReasonFailureCode {
		t.Errorf("resuming after no_finding = %v", got)
	}

	budget := investigate("Why is p99 up?")
	w.failWith(budget, FailureCallCeiling)
	view := w.get(ada, budget)
	if got := fmt.Sprint(strs(view["allowed_actions"])); got != "[conclude continue retry rerun pin archive]" {
		t.Errorf("a budget stop offers %s", got)
	}
	for _, bad := range []string{`{"extra_calls":0}`, `{"extra_calls":21}`, `{"note":"` + strings.Repeat("n", 5000) + `"}`, `[`} {
		w.want(ada, http.MethodPost, "/observe/"+budget+"/continue", bad, http.StatusBadRequest)
	}
	next := w.want(ada, http.MethodPost, "/observe/"+budget+"/continue", map[string]any{"extra_calls": 3, "note": "look at the database"}, http.StatusCreated)["request"].(map[string]any)
	if next["continues_id"] != budget || next["extra_calls"] != 3.0 || next["continue_note"] != "look at the database" {
		t.Errorf("continued = %v", next)
	}
	if got := w.want(ada, http.MethodPost, "/observe/"+budget+"/conclude", nil, http.StatusConflict); got["reason"] != ReasonContinued {
		t.Errorf("concluding a continued run = %v", got)
	}
	w.want(ada, http.MethodPost, "/observe/"+next["id"].(string)+"/cancel", nil, http.StatusOK)

	concluding := investigate("Why is the queue deep?")
	w.failWith(concluding, FailureModelCallLimit)
	successor := w.want(ada, http.MethodPost, "/observe/"+concluding+"/conclude", nil, http.StatusCreated)["request"].(map[string]any)
	if successor["id"] == concluding || successor["conclude_requested_at"] == nil || successor["extra_calls"] != float64(ConcludeExtraCalls) {
		t.Errorf("conclude after a budget stop = %v", successor)
	}
	w.want(ada, http.MethodPost, "/observe/"+successor["id"].(string)+"/cancel", nil, http.StatusOK)

	provider := investigate("Why is disk full?")
	w.failWith(provider, FailureRateLimited)
	if got := w.want(ada, http.MethodPost, "/observe/"+provider+"/continue", nil, http.StatusConflict); got["reason"] != ReasonInvestigation {
		t.Errorf("continuing after a provider failure = %v", got)
	}
	resumed := w.want(ada, http.MethodPost, "/observe/"+provider+"/resume", `{"note":"try again"}`, http.StatusCreated)["request"].(map[string]any)
	if resumed["continues_id"] != provider || resumed["investigation"] != true {
		t.Errorf("resumed = %v", resumed)
	}
	w.want(ada, http.MethodPost, "/observe/"+provider+"/resume", nil, http.StatusConflict)
}

func TestAChatQuestionResumesOnlyAfterItMadeCalls(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada := w.user("Ada", auth.RoleEditor)
	id := w.ask(ada, "Why is checkout slow?")
	w.failWith(id, FailureProviderError)
	if got := w.want(ada, http.MethodPost, "/observe/"+id+"/resume", nil, http.StatusConflict); got["reason"] != ReasonNoCalls {
		t.Errorf("resuming a question that made no calls = %v", got)
	}
	if got := w.want(ada, http.MethodPost, "/observe/"+id+"/continue", map[string]any{"extra_calls": 2}, http.StatusBadRequest); !strings.Contains(got["error"].(string), "investigation") {
		t.Errorf("extra_calls on a question = %v", got)
	}
	if got := w.want(ada, http.MethodPost, "/observe/"+id+"/continue", nil, http.StatusConflict); got["reason"] != ReasonNoBuild {
		t.Errorf("continuing without a build = %v", got)
	}
}

func TestARerunChangesTheWindowAndNamesTheFirstRun(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada, root := w.user("Ada", auth.RoleEditor), w.user("Root", auth.RoleAdmin)
	id := w.start(ada, map[string]any{"prompt": "Why is checkout slow?", "from": "now-1h", "to": "now", "time_zone": "Europe/Berlin"})["id"].(string)
	w.want(ada, http.MethodPost, "/observe/"+id+"/rerun", map[string]any{"from": "now-2h", "to": "now"}, http.StatusConflict)
	w.failWith(id, FailureProviderError)
	for _, bad := range []string{`{}`, `{"from":"now-2h"}`, `{"time_zone":"Nowhere/Land"}`, `{"as_of":5}`} {
		w.want(ada, http.MethodPost, "/observe/"+id+"/rerun", bad, http.StatusBadRequest)
	}
	w.want(ada, http.MethodPost, "/observe/"+id+"/rerun", map[string]any{"as_of": "2026-01-01T00:00:00Z"}, http.StatusForbidden)
	first := w.want(ada, http.MethodPost, "/observe/"+id+"/rerun", map[string]any{"from": "now-6h", "to": "now-5h"}, http.StatusAccepted)["request"].(map[string]any)
	if first["rerun_of"] != id || first["scope"].(map[string]any)["from"] != "now-6h" || first["scope"].(map[string]any)["time_zone"] != "Europe/Berlin" {
		t.Errorf("rerun = %v", first)
	}
	w.failWith(first["id"].(string), FailureProviderError)
	second := w.want(ada, http.MethodPost, "/observe/"+first["id"].(string)+"/rerun", map[string]any{"time_zone": "UTC"}, http.StatusAccepted)["request"].(map[string]any)
	if second["rerun_of"] != id {
		t.Errorf("a rerun of a rerun names %v, want the first run", second["rerun_of"])
	}
	if versions := w.get(ada, id)["versions"].([]any); len(versions) != 3 {
		t.Errorf("versions = %v", versions)
	}
	w.want(root, http.MethodPost, "/observe/"+id+"/rerun", map[string]any{"time_zone": "UTC"}, http.StatusNotFound)
}
