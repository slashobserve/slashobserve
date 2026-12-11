package studio

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/a2a"
	"github.com/slashobserve/slashobserve/internal/a2a/a2atest"
	"github.com/slashobserve/slashobserve/internal/folders"
)

func TestAProposalAppliesAsTheDefinitionItWasDraftedFrom(t *testing.T) {
	e := newTriggerEnv(t)
	start := withTriggers(Input{Name: "Checkout", Instructions: "Watch checkout.", DatasourceUIDs: []string{"prom"}}, ruleInput("checkout", 5), schedule(300), eventInput("observation.created", "dashboard.created"))
	agent := e.create("Ed", start)
	base, err := e.service.ChangeBase(t.Context(), e.people["Ed"], e.id(agent))
	if err != nil {
		t.Fatal(err)
	}

	same := withTriggers(start, eventInput("dashboard.created", "observation.created", "dashboard.created"), ruleInput("checkout", 5), schedule(300))
	same.DatasourceUIDs = []string{"prom", "prom"}
	if p := base.Propose(same); !p.Change.Empty() || len(p.Fields) != 0 {
		t.Errorf("the same definition proposed %+v", p)
	}

	cheaper := 0.1
	wanted := withTriggers(start, ruleInput("checkout", 9), schedule(300), schedule(900))
	wanted.Instructions = "Watch checkout and cart."
	wanted.CostCapUSD = &cheaper
	p := base.Propose(wanted)
	if !slices.Equal(p.Fields, []string{"instructions", "budget", "triggers"}) || !slices.Equal(p.Added, []int{0, 2}) || len(p.Change.RemoveTriggers) != 2 || p.Change.BaseVersion != 1 {
		t.Fatalf("proposal %+v", p)
	}
	got, err := e.service.Apply(t.Context(), e.people["Ed"], e.id(agent), p.Change)
	if err != nil {
		t.Fatal(err)
	}
	if got.Version != 2 || got.Instructions != wanted.Instructions || got.CostCapUSD != cheaper || got.MonthlyCapUSD != agent.MonthlyCapUSD {
		t.Errorf("applied %+v", got)
	}
	after, err := e.service.ChangeBase(t.Context(), e.people["Ed"], e.id(agent))
	if err != nil {
		t.Fatal(err)
	}
	if p := after.Propose(wanted); !p.Change.Empty() {
		t.Errorf("after applying, the same definition still proposes %+v", p)
	}
	if len(after.Triggers) != 3 {
		t.Errorf("triggers %+v, want the kept schedule, the new rule and the new schedule", after.Triggers)
	}
	for _, tr := range after.Triggers {
		if back := TriggerRequestOf(tr).Input(); triggerKey(back.Kind, back.Event, back.Rule, back.Schedule, back.CooldownSeconds) != triggerKey(tr.Kind, tr.Event, tr.Rule, tr.Schedule, &tr.CooldownSeconds) {
			t.Errorf("trigger %+v does not survive a round trip as a request", tr)
		}
	}
}

func TestOnlyWhoMayEditAnAgentGetsABaseForAChange(t *testing.T) {
	e := newTriggerEnv(t)
	agent := e.create("Ed", basic("Checkout"))
	if _, err := e.service.ChangeBase(t.Context(), e.people["Ada"], e.id(agent)); err != nil {
		t.Errorf("an Admin: %v", err)
	}
	if _, err := e.service.ChangeBase(t.Context(), e.people["Eve"], e.id(agent)); !errors.Is(err, ErrNotFound) && !errors.Is(err, folders.ErrForbidden) {
		t.Errorf("another editor: %v", err)
	}
}

func TestCheckForAnAgentLetsItKeepItsOwnName(t *testing.T) {
	e := newTriggerEnv(t)
	agent := e.create("Ed", basic("Checkout"))
	other := e.create("Ed", basic("Payments"))
	if err := e.service.CheckFor(t.Context(), e.people["Ed"], e.id(agent), basic("Checkout")); err != nil {
		t.Errorf("keeping its name: %v", err)
	}
	wantInvalid(t, e.service.Check(t.Context(), e.people["Ed"], basic("Checkout")), CodeNameTaken)
	wantInvalid(t, e.service.CheckFor(t.Context(), e.people["Ed"], e.id(other), basic("Checkout")), CodeNameTaken)
}

func TestATriggerMatchesItsStoredFormWhateverTheDraftLeftOut(t *testing.T) {
	e := newTriggerEnv(t)
	board := e.scalar(`SELECT gen_random_uuid()::text`)
	onBoard := eventInput("dashboard.created")
	onBoard.Event.DashboardID = board
	unsetInterval := ruleInput("checkout", 5)
	unsetInterval.Rule.IntervalSeconds = 0
	agent := e.create("Ed", withTriggers(Input{Name: "Checkout", Instructions: "Watch checkout.", DatasourceUIDs: []string{"prom"}}, onBoard, unsetInterval, schedule(300)))
	base, err := e.service.ChangeBase(t.Context(), e.people["Ed"], e.id(agent))
	if err != nil {
		t.Fatal(err)
	}
	upper := eventInput("dashboard.created")
	upper.Event.DashboardID = strings.ToUpper(board)
	stray := schedule(300)
	stray.Event = &EventFilter{Types: []string{"observation.created"}}
	if p := base.Propose(withTriggers(Input{Name: "Checkout", Instructions: "Watch checkout.", DatasourceUIDs: []string{"prom"}}, upper, ruleInput("checkout", 5), stray)); !p.Change.Empty() {
		t.Errorf("the stored triggers in another form proposed %+v", p)
	}
}

func TestAChangeHasNoBaseForAMissingOrA2AAgent(t *testing.T) {
	e := newEnv(t)
	if _, err := e.service.ChangeBase(t.Context(), e.people["Ed"], e.id(Agent{ID: e.scalar(`SELECT gen_random_uuid()::text`)})); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing agent: %v", err)
	}
	fake := e.withA2A(a2atest.Script{Bearer: testSecret, Binding: a2a.BindingHTTPJSON})
	remote := e.create("Ada", a2aInput(fake, a2a.AuthBearer, testSecret))
	_, err := e.service.ChangeBase(t.Context(), e.people["Ada"], e.id(remote))
	wantInvalid(t, err, CodeInvalid)
}

func TestAProposalNamesEveryFieldThatMoves(t *testing.T) {
	folder := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	base := Base{Agent: Agent{Name: "Checkout", Instructions: "Watch checkout.", DatasourceUIDs: []string{"prom"}, Tools: []string{"query"}, Version: 3}}
	in := Input{Name: "Cart", Instructions: "Watch checkout.", DatasourceUIDs: []string{"loki"}, FolderIDs: []pgtype.UUID{folder}, Tools: []string{"query", "logs"}}
	p := base.Propose(in)
	if !slices.Equal(p.Fields, []string{"name", "datasources", "folders", "tools"}) || *p.Change.Patch.Name != "Cart" || p.Change.BaseVersion != 3 {
		t.Fatalf("proposal %+v", p)
	}
	if !slices.Equal(*p.Change.Patch.DatasourceUIDs, in.DatasourceUIDs) || !slices.Equal(*p.Change.Patch.FolderIDs, in.FolderIDs) || !slices.Equal(*p.Change.Patch.Tools, in.Tools) {
		t.Errorf("patch %+v", p.Change.Patch)
	}

	long := strings.Repeat("x", MaxNameRunes+1)
	if p := base.Propose(Input{Name: long, Instructions: "Watch checkout.", DatasourceUIDs: []string{"prom"}, Tools: []string{"query"}}); !slices.Equal(p.Fields, []string{"name"}) || *p.Change.Patch.Name != long {
		t.Errorf("a name the rules refuse is proposed as written, for the check to refuse: %+v", p)
	}
}

func TestAnUnsetScheduleIntervalMatchesTheShortestOne(t *testing.T) {
	unset, shortest := schedule(0), schedule(seconds(MinInterval))
	if triggerKey(unset.Kind, unset.Event, unset.Rule, unset.Schedule, unset.CooldownSeconds) != triggerKey(shortest.Kind, shortest.Event, shortest.Rule, shortest.Schedule, shortest.CooldownSeconds) {
		t.Error("an unset schedule interval does not match the shortest one")
	}
}
