package studio

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders/foldertest"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func (e *env) version(agent Agent) int {
	e.t.Helper()
	got, err := e.service.Get(e.t.Context(), e.people["Ada"], e.id(agent))
	if err != nil {
		e.t.Fatal(err)
	}
	return got.Version
}

func (e *env) versions(as string, agent Agent, page httpapi.PageRequest) VersionListing {
	e.t.Helper()
	got, err := e.service.Versions(e.t.Context(), e.people[as], e.id(agent), page)
	if err != nil {
		e.t.Fatalf("versions: %v", err)
	}
	return got
}

func (e *env) userID(name string) pgtype.UUID {
	e.t.Helper()
	var id pgtype.UUID
	if err := id.Scan(e.people[name].ID); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func TestEachDefinitionChangeRaisesTheVersionOnce(t *testing.T) {
	e := newEnv(t)
	agent := e.create("Ed", basic("Checkout"))
	if got := e.version(agent); got != 1 {
		t.Fatalf("a new agent is at version %d, want 1", got)
	}
	shared := foldertest.Open(t, e.d, "Shared")
	str := func(s string) *string { return &s }
	num := func(n float64) *float64 { return &n }
	for name, patch := range map[string]Patch{
		"name":            {Name: str("Checkout 2")},
		"instructions":    {Instructions: str("Watch payments instead.")},
		"datasource_uids": {DatasourceUIDs: &[]string{"loki"}},
		"folder_ids":      {FolderIDs: &[]pgtype.UUID{shared}},
		"tools":           {Tools: &[]string{"query_range"}},
		"tell_user_ids":   {TellUserIDs: &[]pgtype.UUID{e.userID("Ada")}},
		"model":           {Model: str("small")},
		"effort":          {Effort: str("high")},
		"cost_cap_usd":    {CostCapUSD: num(2)},
		"monthly_cap_usd": {MonthlyCapUSD: num(60)},
	} {
		before := e.version(agent)
		events := len(e.d.AuditEvents(t, "saved_agent.update"))
		if _, err := e.service.Update(t.Context(), e.people["Ed"], e.id(agent), patch); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := e.version(agent); got != before+1 {
			t.Errorf("%s: version %d, want %d", name, got, before+1)
		}
		if got := len(e.d.AuditEvents(t, "saved_agent.update")); got != events+1 {
			t.Errorf("%s: %d update events, want %d", name, got, events+1)
		}
	}
}

func TestAnUpdateThatChangesNothingKeepsTheVersion(t *testing.T) {
	e := newEnv(t)
	agent := e.create("Ed", basic("Checkout"))
	same := agent.Instructions
	if _, err := e.service.Update(t.Context(), e.people["Ed"], e.id(agent), Patch{Instructions: &same}); err != nil {
		t.Fatal(err)
	}
	if got := e.version(agent); got != 1 {
		t.Errorf("version %d after an update that changed nothing, want 1", got)
	}
	if n := len(e.d.AuditEvents(t, "saved_agent.update")); n != 0 {
		t.Errorf("%d update events, want none", n)
	}
}

func TestPauseResumeAndTriggerSwitchesLeaveTheVersion(t *testing.T) {
	e := newTriggerEnv(t)
	agent := e.create("Ed", basic("Checkout"))
	id := e.id(agent)
	if _, err := e.service.Pause(t.Context(), e.people["Ed"], id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.service.Resume(t.Context(), e.people["Ed"], id); err != nil {
		t.Fatal(err)
	}
	made := e.trigger("Ed", agent, schedule(60))
	if got := e.version(agent); got != 2 {
		t.Fatalf("version %d after adding a trigger, want 2", got)
	}
	for _, state := range []string{TriggerPaused, TriggerActive} {
		if _, err := e.service.UpdateTrigger(t.Context(), e.people["Ed"], id, mustUUID(t, made.ID), TriggerPatch{State: &state}); err != nil {
			t.Fatalf("switch to %s: %v", state, err)
		}
	}
	if got := e.version(agent); got != 2 {
		t.Errorf("version %d after pause, resume and two trigger switches, want 2", got)
	}
	if n := len(e.d.AuditEvents(t, "saved_agent.update")); n != 1 {
		t.Errorf("%d update events, want only the one for the added trigger", n)
	}
}

func TestAddingAndRemovingATriggerEachRaiseTheVersionOnce(t *testing.T) {
	e := newTriggerEnv(t)
	agent := e.create("Ed", basic("Checkout"))
	made := e.trigger("Ed", agent, schedule(60))
	if err := e.service.DeleteTrigger(t.Context(), e.people["Ed"], e.id(agent), mustUUID(t, made.ID)); err != nil {
		t.Fatal(err)
	}
	if got := e.version(agent); got != 3 {
		t.Errorf("version %d after adding and removing a trigger, want 3", got)
	}
	listing := e.versions("Ed", agent, httpapi.PageRequest{Limit: 10})
	if listing.Total != 2 || len(listing.Versions) != 2 {
		t.Fatalf("versions %+v, want two", listing)
	}
	removed, added := listing.Versions[0], listing.Versions[1]
	if removed.Version == nil || *removed.Version != 3 || len(removed.Before.Triggers) != 1 || len(removed.After.Triggers) != 0 {
		t.Errorf("removal %+v: want version 3, one trigger before and none after", removed)
	}
	if added.Version == nil || *added.Version != 2 || len(added.Before.Triggers) != 0 || len(added.After.Triggers) != 1 || added.After.Triggers[0].ID != made.ID {
		t.Errorf("addition %+v: want version 2, none before and the trigger after", added)
	}
	if len(added.Changed) != 1 || added.Changed[0] != "triggers" {
		t.Errorf("addition changed %v, want [triggers]", added.Changed)
	}
}

func TestTheAuditRowHoldsTheWholeDefinitionBeforeAndAfter(t *testing.T) {
	e := newTriggerEnv(t)
	in := withTriggers(basic("Checkout"), schedule(300))
	in.DatasourceUIDs = []string{"loki"}
	agent := e.create("Ed", in)
	instructions := "Watch payments instead."
	if _, err := e.service.Update(t.Context(), e.people["Ed"], e.id(agent), Patch{Instructions: &instructions}); err != nil {
		t.Fatal(err)
	}
	events := e.d.AuditEvents(t, "saved_agent.update")
	if len(events) != 1 {
		t.Fatalf("%d update events, want 1", len(events))
	}
	data := events[0].Data
	before, after := data["before"].(map[string]any), data["after"].(map[string]any)
	if before["instructions"] != agent.Instructions || after["instructions"] != instructions {
		t.Errorf("instructions before %q, after %q", before["instructions"], after["instructions"])
	}
	for _, side := range []map[string]any{before, after} {
		if side["name"] != "Checkout" || len(side["datasource_uids"].([]any)) != 1 || len(side["triggers"].([]any)) != 1 || side["cost_cap_usd"] != DefaultCostCapUSD {
			t.Errorf("definition %v is not whole", side)
		}
	}
	if data["version"] != 2.0 || len(data["changed"].([]any)) != 1 || data["from_name"] != "Checkout" {
		t.Errorf("event data %v", data)
	}
}

func TestVersionsPageNewestFirstWithTheirTotal(t *testing.T) {
	e := newEnv(t)
	agent := e.create("Ed", basic("Checkout"))
	for _, text := range []string{"one", "two", "three"} {
		if _, err := e.service.Update(t.Context(), e.people["Ed"], e.id(agent), Patch{Instructions: &text}); err != nil {
			t.Fatal(err)
		}
	}
	first := e.versions("Ed", agent, httpapi.PageRequest{Limit: 2})
	if first.Total != 3 || len(first.Versions) != 2 || *first.Versions[0].Version != 4 || *first.Versions[1].Version != 3 {
		t.Fatalf("first page %+v, want versions 4 and 3 of 3", first)
	}
	body := VersionsJSONOf(first)
	if body.NextCursor == nil || body.TotalCount != 3 {
		t.Fatalf("page %+v, want a next cursor and a total of 3", body.Page)
	}
	second := e.versions("Ed", agent, httpapi.PageRequest{Limit: 2, Cursor: *body.NextCursor})
	if len(second.Versions) != 1 || *second.Versions[0].Version != 2 || second.Versions[0].After.Instructions != "one" {
		t.Errorf("second page %+v, want the first change", second)
	}
	byOffset := e.versions("Ed", agent, httpapi.PageRequest{Limit: 1, Offset: 1})
	if len(byOffset.Versions) != 1 || *byOffset.Versions[0].Version != 3 {
		t.Errorf("offset page %+v, want version 3", byOffset)
	}
	if _, err := e.service.Versions(t.Context(), e.people["Ed"], e.id(agent), httpapi.PageRequest{Limit: 2, Cursor: "!!"}); !errors.Is(err, ErrInvalidCursor) {
		t.Errorf("a bad cursor: %v", err)
	}
}

func TestVersionsAreForWhoeverCanSeeTheAgent(t *testing.T) {
	e := newEnv(t)
	agent := e.create("Ed", basic("Checkout"))
	text := "Changed."
	if _, err := e.service.Update(t.Context(), e.people["Ed"], e.id(agent), Patch{Instructions: &text}); err != nil {
		t.Fatal(err)
	}
	for _, who := range []string{"Eve", "Vic"} {
		if _, err := e.service.Versions(t.Context(), e.people[who], e.id(agent), httpapi.PageRequest{Limit: 10}); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v, want not found", who, err)
		}
	}
	for _, who := range []string{"Ed", "Ada"} {
		if got := e.versions(who, agent, httpapi.PageRequest{Limit: 10}); got.Total != 1 {
			t.Errorf("%s sees %d versions, want 1", who, got.Total)
		}
	}
	shared := foldertest.Open(t, e.d, "Shared")
	e.d.Exec(t, `UPDATE observations SET folder_id = $1 WHERE id = $2::uuid`, shared, agent.ObservationID)
	if got := e.versions("Vic", agent, httpapi.PageRequest{Limit: 10}); got.Total != 1 {
		t.Errorf("a viewer of the agent's observation sees %d versions, want 1", got.Total)
	}
	var unknown pgtype.UUID
	_ = unknown.Scan("11111111-1111-4111-8111-111111111111")
	if _, err := e.service.Versions(t.Context(), e.people["Ada"], unknown, httpapi.PageRequest{Limit: 10}); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown agent: %v", err)
	}
}

func TestAnOlderUpdateRowWithoutBeforeAndAfterStillShows(t *testing.T) {
	e := newEnv(t)
	agent := e.create("Ed", basic("Checkout"))
	row, err := e.service.store.get(t.Context(), e.id(agent))
	if err != nil {
		t.Fatal(err)
	}
	err = e.d.InTx(t.Context(), func(q *dbsqlc.Queries) error {
		return audit.Record(context.Background(), q, audit.Event{
			Action: auditUpdate, Target: auditTarget(row),
			Data: map[string]any{"name": "Checkout", "changed": []string{"instructions", "tools"}, "from_name": "Checkout"},
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	listing := e.versions("Ed", agent, httpapi.PageRequest{Limit: 10})
	if len(listing.Versions) != 1 {
		t.Fatalf("%d versions, want the older row", len(listing.Versions))
	}
	old := listing.Versions[0]
	if old.Version != nil || old.Before != nil || old.After != nil || len(old.Changed) != 2 {
		t.Errorf("older row %+v, want changed fields and nothing else", old)
	}
	body := VersionsJSONOf(listing).Versions[0]
	if body.Version != nil || body.Before != nil || body.After != nil || body.Actor.Kind == "" {
		t.Errorf("older row as JSON %+v", body)
	}
}

func TestTheVersionsRouteAnswersWhoCanSeeTheAgent(t *testing.T) {
	e := newEnv(t)
	created := decodeBody(t, e.do("Ed", http.MethodPost, "/saved-agents", `{"name":"Checkout","instructions":"Watch it"}`), http.StatusCreated)
	id := created["id"].(string)
	if created["version"] != 1.0 {
		t.Errorf("created at version %v, want 1", created["version"])
	}
	decodeBody(t, e.do("Ed", http.MethodPatch, "/saved-agents/"+id, `{"instructions":"Watch it closely"}`), http.StatusOK)
	if got := decodeBody(t, e.do("Ed", http.MethodGet, "/saved-agents/"+id, ""), http.StatusOK); got["version"] != 2.0 {
		t.Errorf("agent at version %v, want 2", got["version"])
	}

	page := decodeBody(t, e.do("Ed", http.MethodGet, "/saved-agents/"+id+"/versions?limit=1", ""), http.StatusOK)
	versions := page["versions"].([]any)
	if len(versions) != 1 || page["total_count"] != 1.0 || page["next_cursor"] != nil {
		t.Fatalf("page %v", page)
	}
	latest := versions[0].(map[string]any)
	after := latest["after"].(map[string]any)
	if latest["version"] != 2.0 || after["instructions"] != "Watch it closely" || latest["before"].(map[string]any)["instructions"] != "Watch it" {
		t.Errorf("version %v", latest)
	}
	decodeBody(t, e.do("Ada", http.MethodGet, "/saved-agents/"+id+"/versions", ""), http.StatusOK)
	decodeBody(t, e.do("Eve", http.MethodGet, "/saved-agents/"+id+"/versions", ""), http.StatusNotFound)
	decodeBody(t, e.do("Ed", http.MethodGet, "/saved-agents/"+id+"/versions?limit=0", ""), http.StatusBadRequest)
	decodeBody(t, e.do("Ed", http.MethodGet, "/saved-agents/"+id+"/versions?cursor=!!", ""), http.StatusBadRequest)
}

func (e *env) updateTogether(agent Agent, patches ...Patch) {
	e.t.Helper()
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make([]error, len(patches))
	for i, p := range patches {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, errs[i] = e.service.Update(e.t.Context(), e.people["Ed"], e.id(agent), p)
		}()
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			e.t.Fatalf("concurrent update %d: %v", i, err)
		}
	}
}

func TestConcurrentEditsOfDifferentFieldsAreBothKept(t *testing.T) {
	e := newEnv(t)
	for round := range 8 {
		agent := e.create("Ed", basic("Checkout "+string(rune('a'+round))))
		instructions, model := "Watch payments instead.", "small"
		e.updateTogether(agent, Patch{Instructions: &instructions}, Patch{Model: &model})

		got, err := e.service.Get(t.Context(), e.people["Ed"], e.id(agent))
		if err != nil {
			t.Fatal(err)
		}
		if got.Instructions != instructions || got.Model == nil || *got.Model != model || got.Version != 3 {
			t.Fatalf("round %d: agent %q model %v at version %d, want both edits at version 3", round, got.Instructions, got.Model, got.Version)
		}
		listing := e.versions("Ed", agent, httpapi.PageRequest{Limit: 10})
		if listing.Total != 2 {
			t.Fatalf("round %d: %d versions, want 2", round, listing.Total)
		}
		second, first := listing.Versions[0], listing.Versions[1]
		if len(first.Changed) != 1 || len(second.Changed) != 1 || first.Changed[0] == second.Changed[0] {
			t.Fatalf("round %d: versions changed %v then %v, want one different field each", round, first.Changed, second.Changed)
		}
		if !reflect.DeepEqual(second.Before, first.After) {
			t.Fatalf("round %d: version 3 starts from %+v, not from the end of version 2 %+v", round, second.Before, first.After)
		}
	}
}

func TestAnIdenticalConcurrentEditRecordsOneVersion(t *testing.T) {
	e := newEnv(t)
	for round := range 8 {
		agent := e.create("Ed", basic("Checkout "+string(rune('a'+round))))
		instructions := "Watch payments instead."
		e.updateTogether(agent, Patch{Instructions: &instructions}, Patch{Instructions: &instructions})
		if got := e.version(agent); got != 2 {
			t.Fatalf("round %d: version %d, want 2", round, got)
		}
		if listing := e.versions("Ed", agent, httpapi.PageRequest{Limit: 10}); listing.Total != 1 {
			t.Fatalf("round %d: %d versions, want 1", round, listing.Total)
		}
	}
}

func TestVersionsFollowTheirNumberNotTheClock(t *testing.T) {
	e := newEnv(t)
	agent := e.create("Ed", basic("Checkout"))
	insert := func(version int, at string) {
		e.d.Exec(t, `INSERT INTO audit_events (workspace_id, id, occurred_at, category, action, outcome, actor_kind, initiator, origin, target_kind, target_id, target_name, data, server_id, server_version)
			VALUES ($1, gen_random_uuid(), $2::timestamptz, 'content', 'saved_agent.update', 'success', 'system', 'system', 'job', 'saved_agent', $3, 'Checkout', jsonb_build_object('version', $4::int, 'changed', jsonb_build_array('name')), 'test', 'test')`,
			workspace.DefaultID, at, agent.ID, version)
	}
	now := time.Now().UTC()
	insert(2, now.Format(time.RFC3339Nano))
	insert(3, now.Add(-time.Millisecond).Format(time.RFC3339Nano))
	listing := e.versions("Ed", agent, httpapi.PageRequest{Limit: 10})
	if len(listing.Versions) != 2 || *listing.Versions[0].Version != 3 || *listing.Versions[1].Version != 2 {
		t.Errorf("versions %+v, want 3 then 2 although version 3 is stamped earlier", listing.Versions)
	}
}
