package studio

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func TestBudgetMovesFollowSpendAndCap(t *testing.T) {
	for _, c := range []struct {
		name  string
		state State
		spent float64
		cap   float64
		want  Action
		moves bool
	}{
		{"active under the cap stays", StateActive, 9.99, 10, "", false},
		{"active at the cap pauses", StateActive, 10, 10, ActionBudgetPause, true},
		{"active over the cap pauses", StateActive, 12, 10, ActionBudgetPause, true},
		{"budget paused still at the cap stays", StatePausedBudget, 10, 10, "", false},
		{"budget paused under a raised cap resumes", StatePausedBudget, 10, 11, ActionBudgetResume, true},
		{"budget paused in a new month resumes", StatePausedBudget, 0, 10, ActionBudgetResume, true},
		{"paused by its owner is left alone", StatePaused, 0, 10, "", false},
		{"paused by an Admin is left alone", StatePausedAdmin, 99, 10, "", false},
		{"stopped for lost access is left alone", StateStoppedLostAccess, 99, 10, "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, moves := budgetMoveOf(c.state, c.spent, c.cap)
			if moves != c.moves || got.action != c.want {
				t.Errorf("move %+v %v, want %q %v", got, moves, c.want, c.moves)
			}
		})
	}
}

func TestEachStateOffersTheActionsItsMachineAllows(t *testing.T) {
	owner := func(w lifecycle.Who) bool { return w == lifecycle.Requester }
	admin := func(w lifecycle.Who) bool { return w == lifecycle.Admin || w == lifecycle.Requester }
	for _, c := range []struct {
		state State
		can   func(lifecycle.Who) bool
		want  []Action
	}{
		{StateActive, owner, []Action{ActionUpdate, ActionPause, ActionRun, ActionDelete}},
		{StatePaused, owner, []Action{ActionUpdate, ActionResume, ActionDelete}},
		{StatePausedBudget, owner, []Action{ActionUpdate, ActionDelete}},
		{StatePausedAdmin, owner, []Action{ActionUpdate, ActionRun, ActionDelete}},
		{StatePausedAdmin, admin, []Action{ActionUpdate, ActionRun, ActionDelete, ActionResumeAll}},
		{StateActive, admin, []Action{ActionUpdate, ActionPause, ActionRun, ActionPauseAll, ActionDelete}},
		{StateStoppedLostAccess, owner, []Action{ActionUpdate, ActionResume, ActionDelete}},
	} {
		got := Machine.Allowed(c.state, c.can)
		if !sameActions(got, c.want) {
			t.Errorf("%s offers %v, want %v", c.state, got, c.want)
		}
	}
	if err := Machine.Check(); err != nil {
		t.Fatal(err)
	}
}

func sameActions(a, b []Action) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[Action]bool{}
	for _, x := range a {
		seen[x] = true
	}
	for _, x := range b {
		if !seen[x] {
			return false
		}
	}
	return true
}

func (e *env) at(now time.Time) {
	e.service.Now = func() time.Time { return now }
}

func (e *env) spend(agent Agent, status, usage, live string, created time.Time) {
	e.t.Helper()
	scope := fmt.Sprintf(`{"agent":{"id":%q,"name":"x","tools":[],"cost_cap_usd":1}}`, agent.ID)
	e.d.Exec(e.t, `INSERT INTO agent_requests (prompt, intent, requested_by_kind, requested_by_id, requested_by_name, status, state, scope, run_usage, created_at)
		VALUES ('p', 'ask', 'user', $1, 'Ed', $2, $2, $3::jsonb, NULLIF($4, '')::jsonb, $5)`, e.people["Ed"].ID, status, scope, usage, created)
	if live != "" {
		e.d.Exec(e.t, `INSERT INTO run_sessions (agent_request_id, attempt, state)
			SELECT id, GREATEST(attempts, 1), $1::jsonb FROM agent_requests WHERE created_at = $2`, live, created)
		e.d.Exec(e.t, `UPDATE agent_requests SET attempts = GREATEST(attempts, 1) WHERE created_at = $1`, created)
	}
}

var june = time.Date(2026, time.June, 15, 12, 0, 0, 0, time.UTC)

func TestSpentThisMonthCountsFinishedAndRunningRunsAndNeverAnUnpricedOneAsZero(t *testing.T) {
	e := newEnv(t)
	e.at(june)
	agent := e.create("Ed", basic("Checkout"))
	other := e.create("Ed", basic("Other"))
	e.spend(agent, "succeeded", `{"cost_usd":0.4,"model_calls":3}`, "", june.Add(-time.Hour))
	e.spend(agent, "succeeded", `{"cost_usd":null,"model_calls":2}`, "", june.Add(-2*time.Hour))
	e.spend(agent, "failed", `{"cost_usd":null,"model_calls":0}`, "", june.Add(-3*time.Hour))
	e.spend(agent, "running", "", `{"live":{"cost_usd":0.25,"model_calls":1}}`, june.Add(-4*time.Hour))
	e.spend(agent, "succeeded", `{"cost_usd":7,"model_calls":3}`, "", time.Date(2026, time.May, 31, 23, 59, 0, 0, time.UTC))
	e.spend(other, "succeeded", `{"cost_usd":3,"model_calls":3}`, "", june.Add(-time.Hour))

	got, err := e.service.Get(t.Context(), e.people["Ed"], e.id(agent))
	if err != nil {
		t.Fatal(err)
	}
	want := 0.4 + DefaultCostCapUSD + 0.25
	if got.SpentUSD < want-1e-9 || got.SpentUSD > want+1e-9 {
		t.Errorf("spent %v, want %v: a priced run at its cost, an unpriced run at its cap, a running run at its live cost, nothing from another month or agent", got.SpentUSD, want)
	}
	if got.MonthlyCapUSD != DefaultMonthlyCapUSD {
		t.Errorf("monthly cap %v, want the default %v", got.MonthlyCapUSD, DefaultMonthlyCapUSD)
	}
}

func TestTheBudgetJobPausesAtTheCapAndResumesWhenTheMonthTurnsOrTheCapIsRaised(t *testing.T) {
	e := newEnv(t)
	e.at(june)
	monthly := 2.0
	agent := e.create("Ed", Input{Name: "Checkout", Instructions: "x", MonthlyCapUSD: &monthly})
	id := e.id(agent)
	e.spend(agent, "succeeded", `{"cost_usd":1.5,"model_calls":3}`, "", june.Add(-time.Hour))

	if err := e.service.EnforceBudgets(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.service.Get(t.Context(), e.people["Ed"], id); got.State != StateActive {
		t.Fatalf("state %v under the cap, want active", got.State)
	}

	e.spend(agent, "succeeded", `{"cost_usd":0.5,"model_calls":3}`, "", june.Add(-30*time.Minute))
	if err := e.service.EnforceBudgets(t.Context()); err != nil {
		t.Fatal(err)
	}
	got, err := e.service.Get(t.Context(), e.people["Ed"], id)
	if err != nil || got.State != StatePausedBudget {
		t.Fatalf("state %v %v at the cap, want paused_budget", got.State, err)
	}
	events := e.d.AuditEvents(t, "saved_agent.pause_budget")
	if len(events) != 1 || events[0].TargetID != agent.ID || events[0].Data["monthly_cap_usd"] != 2.0 {
		t.Errorf("audit %+v, want one pause_budget event naming the cap", events)
	}
	if err := e.service.EnforceBudgets(t.Context()); err != nil {
		t.Fatal(err)
	}
	if events := e.d.AuditEvents(t, "saved_agent.pause_budget"); len(events) != 1 {
		t.Errorf("a second pass wrote %d pause events, want still 1", len(events))
	}

	e.at(time.Date(2026, time.July, 1, 0, 0, 1, 0, time.UTC))
	if err := e.service.EnforceBudgets(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.service.Get(t.Context(), e.people["Ed"], id); got.State != StateActive || got.SpentUSD != 0 {
		t.Fatalf("state %v spent %v in the next month, want active and 0", got.State, got.SpentUSD)
	}
	if events := e.d.AuditEvents(t, "saved_agent.resume_budget"); len(events) != 1 {
		t.Errorf("resume_budget events %d, want 1", len(events))
	}

	e.at(june)
	if err := e.service.EnforceBudgets(t.Context()); err != nil {
		t.Fatal(err)
	}
	raised := 10.0
	got, err = e.service.Update(t.Context(), e.people["Ed"], id, Patch{MonthlyCapUSD: &raised})
	if err != nil || got.State != StateActive {
		t.Fatalf("raising the cap: state %v %v, want active at once", got.State, err)
	}
	lowered := 1.0
	if _, err := e.service.Update(t.Context(), e.people["Ed"], id, Patch{CostCapUSD: &lowered, MonthlyCapUSD: &lowered}); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.service.Get(t.Context(), e.people["Ed"], id); got.State != StatePausedBudget {
		t.Errorf("state %v after lowering the cap under the spend, want paused_budget", got.State)
	}
}

func TestMonthlyCapIsValidatedAndKeptWithTheAgent(t *testing.T) {
	e := newEnv(t)
	for name, in := range map[string]Input{
		"zero":            {MonthlyCapUSD: ptr(0.0)},
		"above the limit": {MonthlyCapUSD: ptr(MaxMonthlyCapUSD + 1)},
		"under the run":   {CostCapUSD: ptr(5.0), MonthlyCapUSD: ptr(4.0)},
	} {
		in.Name, in.Instructions = name, "x"
		if _, err := e.service.Create(t.Context(), e.people["Ed"], in); err == nil {
			t.Errorf("%s: saved", name)
		} else {
			wantInvalid(t, err, CodeInvalid)
		}
	}
	agent := e.create("Ed", Input{Name: "a", Instructions: "x", MonthlyCapUSD: ptr(30.0)})
	if agent.MonthlyCapUSD != 30 {
		t.Errorf("monthly cap %v, want 30", agent.MonthlyCapUSD)
	}
	_, err := e.service.Update(t.Context(), e.people["Ed"], e.id(agent), Patch{CostCapUSD: ptr(31.0)})
	wantInvalid(t, err, CodeInvalid)
}

func ptr[T any](v T) *T { return &v }

func TestRunNowAtTheCapStartsNothingMovesTheAgentAndSaysWhy(t *testing.T) {
	e := newEnv(t)
	e.at(june)
	agent := e.create("Ed", Input{Name: "Checkout", Instructions: "x", MonthlyCapUSD: ptr(2.0)})
	e.spend(agent, "succeeded", `{"cost_usd":2.5,"model_calls":3}`, "", june.Add(-time.Hour))

	_, err := e.service.RunNow(t.Context(), e.people["Ed"], e.id(agent))
	wantInvalid(t, err, CodeBudgetSpent)
	if len(e.runs.started) != 0 {
		t.Error("a run started over its monthly budget")
	}
	if got, _ := e.service.Get(t.Context(), e.people["Ed"], e.id(agent)); got.State != StatePausedBudget {
		t.Errorf("state %v, want paused_budget at once", got.State)
	}
}

func TestARunIsCappedAtWhatIsLeftOfTheMonth(t *testing.T) {
	e := newEnv(t)
	e.at(june)
	agent := e.create("Ed", Input{Name: "Checkout", Instructions: "x", MonthlyCapUSD: ptr(2.0)})
	e.spend(agent, "succeeded", `{"cost_usd":1.7,"model_calls":3}`, "", june.Add(-time.Hour))

	if _, err := e.service.RunNow(t.Context(), e.people["Ed"], e.id(agent)); err != nil {
		t.Fatal(err)
	}
	if got := e.runs.scopes[0].CostCapUSD; got < 0.3-1e-9 || got > 0.3+1e-9 {
		t.Errorf("run cap %v, want the 0.30 left of the month", got)
	}
}

func TestARunOnAPausedAgentStartsNothingAndSaysWhy(t *testing.T) {
	for _, state := range []State{StatePaused, StatePausedBudget, StateStoppedLostAccess} {
		t.Run(string(state), func(t *testing.T) {
			e := newEnv(t)
			agent := e.create("Ed", basic("Checkout"))
			e.d.Exec(t, `UPDATE agents SET state = $2 WHERE id = $1`, e.id(agent), string(state))

			_, err := e.service.RunNow(t.Context(), e.people["Ed"], e.id(agent))
			var refusal *lifecycle.Refusal
			if !errors.As(err, &refusal) || refusal.Reason == "" || refusal.State != string(state) {
				t.Fatalf("error %v, want a refusal of state %s that gives a reason", err, state)
			}
			if want := "Checkout " + noRunReasons[state]; err.Error() != want {
				t.Errorf("message %q, want %q", err.Error(), want)
			}
			var gone *revisions.SavedAgentRefusal
			if err := e.service.Admit(t.Context(), agent.ID); !errors.As(err, &gone) {
				t.Errorf("admit: %v, want a refusal", err)
			}
			if len(e.runs.started) != 0 {
				t.Error("a run started")
			}
		})
	}
}

func TestAdmitRefusesAnAgentOverItsMonthlyBudget(t *testing.T) {
	e := newEnv(t)
	e.at(june)
	agent := e.create("Ed", Input{Name: "Checkout", Instructions: "x", MonthlyCapUSD: ptr(2.0)})
	e.spend(agent, "succeeded", `{"cost_usd":2,"model_calls":3}`, "", june.Add(-time.Hour))

	var refusal *revisions.SavedAgentRefusal
	if err := e.service.Admit(t.Context(), agent.ID); !errors.As(err, &refusal) {
		t.Fatalf("admit: %v, want a refusal", err)
	}
	if got, _ := e.service.Get(t.Context(), e.people["Ed"], e.id(agent)); got.State != StatePausedBudget {
		t.Errorf("state %v, want paused_budget", got.State)
	}
}

func TestPauseAllAndResumeAllAreForAdminsAndAudited(t *testing.T) {
	e := newEnv(t)
	active := e.create("Ed", basic("Active"))
	budget := e.create("Ed", basic("Budget"))
	paused := e.create("Ed", basic("Paused"))
	stopped := e.create("Ed", basic("Stopped"))
	e.d.Exec(t, `UPDATE agents SET state = 'paused_budget' WHERE id = $1`, e.id(budget))
	e.d.Exec(t, `UPDATE agents SET state = 'paused' WHERE id = $1`, e.id(paused))
	e.d.Exec(t, `UPDATE agents SET state = 'stopped_lost_access' WHERE id = $1`, e.id(stopped))

	for _, who := range []string{"Ed", "Vic"} {
		if _, err := e.service.PauseAll(t.Context(), e.people[who]); !errors.Is(err, folders.ErrForbidden) {
			t.Errorf("%s paused all: %v, want forbidden", who, err)
		}
		if _, err := e.service.ResumeAll(t.Context(), e.people[who]); !errors.Is(err, folders.ErrForbidden) {
			t.Errorf("%s resumed all: %v, want forbidden", who, err)
		}
	}
	changed, err := e.service.PauseAll(t.Context(), e.people["Ada"])
	if err != nil || changed != 2 {
		t.Fatalf("pause all: %d %v, want 2", changed, err)
	}
	states := func() map[string]State {
		out := map[string]State{}
		for _, a := range []Agent{active, budget, paused, stopped} {
			got, err := e.service.Get(t.Context(), e.people["Ada"], e.id(a))
			if err != nil {
				t.Fatal(err)
			}
			out[a.Name] = got.State
		}
		return out
	}
	want := map[string]State{"Active": StatePausedAdmin, "Budget": StatePausedAdmin, "Paused": StatePaused, "Stopped": StateStoppedLostAccess}
	for name, state := range states() {
		if state != want[name] {
			t.Errorf("after pause all %s is %s, want %s", name, state, want[name])
		}
	}
	got, _ := e.service.Get(t.Context(), e.people["Ed"], e.id(active))
	if contains(got.AllowedActions, ActionPauseAll) || contains(got.AllowedActions, ActionResumeAll) || !contains(got.AllowedActions, ActionRun) {
		t.Errorf("a paused_admin agent offers %v", got.AllowedActions)
	}
	if _, err := e.service.Resume(t.Context(), e.people["Ed"], e.id(active)); err == nil {
		t.Error("an owner resumed an agent an Admin paused")
	}

	if changed, err = e.service.ResumeAll(t.Context(), e.people["Ada"]); err != nil || changed != 2 {
		t.Fatalf("resume all: %d %v, want 2", changed, err)
	}
	want = map[string]State{"Active": StateActive, "Budget": StateActive, "Paused": StatePaused, "Stopped": StateStoppedLostAccess}
	for name, state := range states() {
		if state != want[name] {
			t.Errorf("after resume all %s is %s, want %s", name, state, want[name])
		}
	}
	for action, count := range map[string]float64{"saved_agent.pause_all": 2, "saved_agent.resume_all": 2} {
		events := e.d.AuditEvents(t, action)
		if len(events) != 1 || events[0].Data["count"] != count {
			t.Errorf("%s audit %+v, want one event counting %v", action, events, count)
		}
	}
}
