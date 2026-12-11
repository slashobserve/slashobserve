package studio

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/folders/foldertest"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
	"github.com/slashobserve/slashobserve/internal/links"
	"github.com/slashobserve/slashobserve/internal/observations"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

type fakeTools struct{ refuse map[string]string }

func (f fakeTools) Check(_ context.Context, _ auth.Principal, names []string) error {
	for _, n := range names {
		if why, bad := f.refuse[n]; bad {
			return errors.New(why)
		}
	}
	return nil
}

type fakePrincipals map[string]auth.Principal

func (f fakePrincipals) Principal(_ context.Context, _ auth.PrincipalKind, id string) (auth.Principal, error) {
	p, ok := f[id]
	if !ok {
		return auth.Principal{}, auth.ErrPrincipalGone
	}
	return p, nil
}

type env struct {
	t        *testing.T
	d        *dbtest.Database
	service  *Service
	notes    *observations.Service
	people   map[string]auth.Principal
	hidden   map[string]bool
	tools    fakeTools
	choice   error
	racing   *racingObservations
	runs     *fakeRuns
	known    fakePrincipals
	lookup   error
	members  Principals
	unpriced bool
}

type racingObservations struct {
	Observations
	beforeInsert func()
}

func (r *racingObservations) CreateWith(ctx context.Context, by auth.Principal, in observations.CreateInput, alsoInTx func(q *dbsqlc.Queries, id pgtype.UUID) error) (observations.Observation, error) {
	return r.Observations.CreateWith(ctx, by, in, func(q *dbsqlc.Queries, id pgtype.UUID) error {
		if r.beforeInsert != nil {
			r.beforeInsert()
		}
		return alsoInTx(q, id)
	})
}

func newEnv(t *testing.T) *env {
	d := dbtest.New(t)
	access := folders.NewAccess(d.DB)
	e := &env{t: t, d: d, people: map[string]auth.Principal{}, hidden: map[string]bool{}, tools: fakeTools{refuse: map[string]string{}}}
	e.notes = observations.New(d.DB, access, nil, links.Base{}, slog.Default())
	e.racing = &racingObservations{Observations: e.notes}
	principals := fakePrincipals{}
	e.known, e.runs = principals, &fakeRuns{}
	e.service = New(Config{
		DB:           d.DB,
		Access:       access,
		Observations: e.racing,
		Tools: toolsFunc(func(ctx context.Context, owner auth.Principal, names []string) error {
			return e.tools.Check(ctx, owner, names)
		}),
		Principals: principalsFunc(func(ctx context.Context, kind auth.PrincipalKind, id string) (auth.Principal, error) {
			if e.lookup != nil {
				return auth.Principal{}, e.lookup
			}
			if e.members != nil {
				return e.members.Principal(ctx, kind, id)
			}
			return principals.Principal(ctx, kind, id)
		}),
		Runs:      e.runs,
		AgentRuns: revisions.NewService(d.DB, slog.New(slog.DiscardHandler)),
		DatasourceReadable: func(_ context.Context, _ auth.Principal, uid string) bool {
			return uid != "gone" && !e.hidden[uid]
		},
		Choice: func(context.Context, *string, *string) (string, error) { return "", e.choice },
		Priced: func(context.Context, *string) (bool, error) { return !e.unpriced, nil },
		Logger: slog.New(slog.DiscardHandler),
	})
	for _, p := range []struct {
		name string
		role auth.Role
	}{{"Ada", auth.RoleAdmin}, {"Ed", auth.RoleEditor}, {"Eve", auth.RoleEditor}, {"Vic", auth.RoleViewer}} {
		id := e.scalar(`WITH u AS (INSERT INTO users (oidc_issuer, oidc_subject, email, name, role) VALUES ('t', $1, $1 || '@example.com', $1, $2) RETURNING id, role), m AS (INSERT INTO workspace_members (workspace_id, user_id, role) SELECT '00000000-0000-0000-0000-000000000001', id, role FROM u) SELECT id::text FROM u`, p.name, string(p.role))
		who := auth.Principal{Kind: auth.KindUser, ID: id, Name: p.name, Role: p.role}
		e.people[p.name] = who
		principals[id] = who
	}
	return e
}

type principalsFunc func(context.Context, auth.PrincipalKind, string) (auth.Principal, error)

func (f principalsFunc) Principal(ctx context.Context, kind auth.PrincipalKind, id string) (auth.Principal, error) {
	return f(ctx, kind, id)
}

type toolsFunc func(context.Context, auth.Principal, []string) error

func (f toolsFunc) Check(ctx context.Context, owner auth.Principal, names []string) error {
	return f(ctx, owner, names)
}

func (f toolsFunc) Allowable(_ context.Context, owner auth.Principal) []ToolInfo {
	tools := []ToolInfo{{Name: "query_range", Description: "Run a range query."}}
	if owner.Name == "Ed" {
		tools = append(tools, ToolInfo{Name: "only_for_ed", Description: "A tool only Ed's sources offer."})
	}
	return tools
}

func (e *env) scalar(query string, args ...any) string {
	e.t.Helper()
	conn, err := e.d.SQLDB(e.t).Conn(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	var v string
	if err := conn.QueryRowContext(context.Background(), query, args...).Scan(&v); err != nil {
		e.t.Fatalf("%s: %v", query, err)
	}
	return v
}

func (e *env) create(as string, in Input) Agent {
	e.t.Helper()
	got, err := e.service.Create(e.t.Context(), e.people[as], in)
	if err != nil {
		e.t.Fatalf("create: %v", err)
	}
	return got
}

func (e *env) id(a Agent) pgtype.UUID {
	e.t.Helper()
	var id pgtype.UUID
	if err := id.Scan(a.ID); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func basic(name string) Input {
	return Input{Name: name, Instructions: "Watch checkout for errors and report a spike."}
}

func wantInvalid(t *testing.T, err error, code string) {
	t.Helper()
	var invalid *InvalidInputError
	if !errors.As(err, &invalid) || invalid.Code != code {
		t.Fatalf("error %v, want invalid input %s", err, code)
	}
}

func TestCreateMakesOneObservationNamedAfterTheAgent(t *testing.T) {
	e := newEnv(t)
	got := e.create("Ed", basic("Checkout watcher"))

	if got.State != StateActive || got.Activation != ActivationManual || got.CostCapUSD != DefaultCostCapUSD {
		t.Errorf("created agent %+v: want active, manual, default cap", got)
	}
	if got.Owner.Kind != auth.KindUser || got.Owner.ID != e.people["Ed"].ID || got.Owner.Name != "Ed" {
		t.Errorf("owner %+v, want Ed", got.Owner)
	}
	var obsID pgtype.UUID
	if err := obsID.Scan(got.ObservationID); err != nil || !obsID.Valid {
		t.Fatalf("observation id %q: %v", got.ObservationID, err)
	}
	obs, err := e.notes.Get(t.Context(), e.people["Ed"], obsID)
	if err != nil || obs.Title != "Checkout watcher" {
		t.Fatalf("observation %+v: %v, want one named after the agent", obs, err)
	}
	if n := e.scalar(`SELECT count(*)::text FROM observations`); n != "1" {
		t.Errorf("%s observations, want exactly 1", n)
	}
	events := e.d.AuditEvents(t, "saved_agent.create")
	if len(events) != 1 || events[0].TargetID != got.ID || events[0].Data["name"] != "Checkout watcher" {
		t.Errorf("audit events %+v, want one create for the agent", events)
	}
}

func TestCreateRefusesWhatCannotBeSaved(t *testing.T) {
	e := newEnv(t)
	long := strings.Repeat("x", MaxNameRunes+1)
	costCap := 0.0
	tooBig := MaxCostCapUSD + 1
	for name, in := range map[string]Input{
		"no name":         {Instructions: "x"},
		"long name":       {Name: long, Instructions: "x"},
		"no instructions": {Name: "a"},
		"cap of zero":     {Name: "a", Instructions: "x", CostCapUSD: &costCap},
		"cap too large":   {Name: "a", Instructions: "x", CostCapUSD: &tooBig},
		"too many tools":  {Name: "a", Instructions: "x", Tools: manyNames(MaxTools + 1)},
		"empty folder id": {Name: "a", Instructions: "x", FolderIDs: []pgtype.UUID{{}}},
	} {
		if _, err := e.service.Create(t.Context(), e.people["Ed"], in); err == nil {
			t.Errorf("%s: saved", name)
		} else {
			wantInvalid(t, err, CodeInvalid)
		}
	}
	if _, err := e.service.Create(t.Context(), e.people["Vic"], basic("Viewer's")); !errors.Is(err, folders.ErrForbidden) {
		t.Errorf("a viewer's create: %v, want forbidden", err)
	}
	if n := e.scalar(`SELECT count(*)::text FROM observations`); n != "0" {
		t.Errorf("%s observations after refused creates, want 0", n)
	}
}

func manyNames(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "tool_" + strings.Repeat("a", i%5) + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	return out
}

func TestNamesAreUniqueIgnoringCase(t *testing.T) {
	e := newEnv(t)
	e.create("Ed", basic("Checkout"))
	_, err := e.service.Create(t.Context(), e.people["Eve"], basic("checkout"))
	wantInvalid(t, err, CodeNameTaken)
	if n := e.scalar(`SELECT count(*)::text FROM observations`); n != "1" {
		t.Errorf("%s observations, want 1: a refused name must not leave an observation", n)
	}
}

func TestARaceOnTheNameRollsBackTheObservation(t *testing.T) {
	e := newEnv(t)
	e.racing.beforeInsert = func() {
		e.d.Exec(t, `INSERT INTO agents (workspace_id, name, owner_kind, owner_id, instructions, cost_cap_usd)
			VALUES ($1, 'Raced', 'user', $2, 'x', 1)`, workspace.DefaultID, e.people["Ed"].ID)
	}
	_, err := e.service.Create(t.Context(), e.people["Ed"], basic("Raced"))
	wantInvalid(t, err, CodeNameTaken)
	if n := e.scalar(`SELECT count(*)::text FROM observations`); n != "0" {
		t.Errorf("%s observations after a lost name race, want 0", n)
	}
}

func TestScopeIsCheckedAgainstWhatTheOwnerCanRead(t *testing.T) {
	e := newEnv(t)
	e.hidden["audit"] = true
	_, err := e.service.Create(t.Context(), e.people["Ed"], Input{Name: "a", Instructions: "x", DatasourceUIDs: []string{"audit"}})
	wantInvalid(t, err, CodeScopeNotRead)

	closed := foldertest.Restricted(t, e.d, "Platform", "platform")
	_, err = e.service.Create(t.Context(), e.people["Ed"], Input{Name: "a", Instructions: "x", FolderIDs: []pgtype.UUID{closed}})
	wantInvalid(t, err, CodeScopeNotRead)

	open := foldertest.Open(t, e.d, "Shared")
	got := e.create("Ed", Input{Name: "a", Instructions: "x", DatasourceUIDs: []string{"loki", "loki"}, FolderIDs: []pgtype.UUID{open}})
	if len(got.DatasourceUIDs) != 1 || len(got.FolderIDs) != 1 || got.FolderIDs[0] != open.String() {
		t.Errorf("scope %v %v, want one datasource and the folder", got.DatasourceUIDs, got.FolderIDs)
	}
}

func TestToolsAndModelAreCheckedLikeARun(t *testing.T) {
	e := newEnv(t)
	e.tools.refuse["grafana_query"] = "grafana_query is not open to its owner"
	in := basic("a")
	in.Tools = []string{"query_metrics", "grafana_query"}
	_, err := e.service.Create(t.Context(), e.people["Ed"], in)
	wantInvalid(t, err, CodeToolNotAllow)

	e.choice = revisions.ErrModelNotAllowed
	model := "nope"
	in = basic("a")
	in.Model = &model
	_, err = e.service.Create(t.Context(), e.people["Ed"], in)
	wantInvalid(t, err, revisions.CodeModelNotAllowed)

	e.choice = revisions.ErrEffortNotAllowed
	effort := "extreme"
	in = basic("a")
	in.Effort = &effort
	_, err = e.service.Create(t.Context(), e.people["Ed"], in)
	wantInvalid(t, err, revisions.CodeEffortNotAllowed)
}

func TestOnlyThoseWhoCanSeeTheObservationOrOwnItSeeAnAgent(t *testing.T) {
	e := newEnv(t)
	mine := e.create("Ed", basic("Ed's"))
	id := e.id(mine)

	if _, err := e.service.Get(t.Context(), e.people["Ed"], id); err != nil {
		t.Errorf("the owner: %v", err)
	}
	if _, err := e.service.Get(t.Context(), e.people["Ada"], id); err != nil {
		t.Errorf("an Admin: %v", err)
	}
	for _, who := range []string{"Eve", "Vic"} {
		if _, err := e.service.Get(t.Context(), e.people[who], id); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s: %v, want not found", who, err)
		}
	}

	var obs pgtype.UUID
	_ = obs.Scan(mine.ObservationID)
	open := foldertest.Open(t, e.d, "Shared")
	if _, err := e.notes.Move(t.Context(), e.people["Ed"], obs, open); err != nil {
		t.Fatalf("move the observation: %v", err)
	}
	if _, err := e.service.Get(t.Context(), e.people["Vic"], id); err != nil {
		t.Errorf("a viewer of the observation's folder: %v", err)
	}
}

func TestListShowsWhatTheCallerMaySeeNewestFirstInPages(t *testing.T) {
	e := newEnv(t)
	for _, n := range []string{"one", "two", "three"} {
		e.create("Ed", basic(n))
	}
	e.create("Eve", basic("eves"))

	names := func(as string, filter ListFilter, page httpapi.PageRequest) ([]string, Listing) {
		got, err := e.service.List(t.Context(), e.people[as], filter, page)
		if err != nil {
			t.Fatalf("list as %s: %v", as, err)
		}
		out := make([]string, len(got.Agents))
		for i, a := range got.Agents {
			out[i] = a.Name
		}
		return out, got
	}
	first, listing := names("Ed", ListFilter{}, httpapi.PageRequest{Limit: 2})
	if strings.Join(first, ",") != "three,two" || listing.NextCursor == "" || listing.Total != 3 {
		t.Fatalf("first page %v %+v", first, listing)
	}
	second, listing := names("Ed", ListFilter{}, httpapi.PageRequest{Limit: 2, Cursor: listing.NextCursor})
	if strings.Join(second, ",") != "one" || listing.NextCursor != "" || listing.Total != 3 {
		t.Errorf("second page %v %+v", second, listing)
	}
	if byOffset, listing := names("Ed", ListFilter{}, httpapi.PageRequest{Limit: 2, Offset: 1}); strings.Join(byOffset, ",") != "two,one" || listing.NextCursor != "" || listing.Total != 3 {
		t.Errorf("an offset page %v %+v", byOffset, listing)
	}
	if beyond, listing := names("Ed", ListFilter{}, httpapi.PageRequest{Limit: 2, Offset: 6}); len(beyond) != 0 || listing.Total != 3 {
		t.Errorf("a page past the end %v %+v", beyond, listing)
	}
	if all, listing := names("Ada", ListFilter{}, httpapi.PageRequest{Limit: 10}); len(all) != 4 || listing.Total != 4 {
		t.Errorf("an Admin sees %v of %d, want all 4", all, listing.Total)
	}
	if none, listing := names("Vic", ListFilter{}, httpapi.PageRequest{Limit: 10}); len(none) != 0 || listing.Total != 0 {
		t.Errorf("a viewer sees %v of %d, want none", none, listing.Total)
	}
	if active, listing := names("Ed", ListFilter{State: StateActive}, httpapi.PageRequest{Limit: 10}); len(active) != 3 || listing.Total != 3 {
		t.Errorf("the active filter counts %v of %d", active, listing.Total)
	}
	if paused, listing := names("Ed", ListFilter{State: StatePaused}, httpapi.PageRequest{Limit: 10}); len(paused) != 0 || listing.Total != 0 {
		t.Errorf("the paused filter counts %v of %d", paused, listing.Total)
	}
	if _, err := e.service.List(t.Context(), e.people["Ed"], ListFilter{State: "bogus"}, httpapi.PageRequest{Limit: 5}); err == nil {
		t.Error("an unknown state filter was accepted")
	}
	if _, err := e.service.List(t.Context(), e.people["Ed"], ListFilter{}, httpapi.PageRequest{Limit: 5, Cursor: "!!"}); !errors.Is(err, ErrInvalidCursor) {
		t.Errorf("a bad cursor: %v", err)
	}
}

func TestUpdateChangesFieldsAndRenamesTheObservation(t *testing.T) {
	e := newEnv(t)
	a := e.create("Ed", basic("Before"))
	id := e.id(a)
	name, instructions := "After", "Now watch payments."
	costCap := 2.5
	got, err := e.service.Update(t.Context(), e.people["Ed"], id, Patch{Name: &name, Instructions: &instructions, CostCapUSD: &costCap})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "After" || got.Instructions != instructions || got.CostCapUSD != 2.5 {
		t.Errorf("updated %+v", got)
	}
	var obs pgtype.UUID
	_ = obs.Scan(a.ObservationID)
	if o, err := e.notes.Get(t.Context(), e.people["Ed"], obs); err != nil || o.Title != "After" {
		t.Errorf("observation %q (%v), want renamed with the agent", o.Title, err)
	}
	events := e.d.AuditEvents(t, "saved_agent.update")
	if len(events) != 1 || events[0].Data["from_name"] != "Before" {
		t.Errorf("audit events %+v", events)
	}

	if _, err := e.service.Update(t.Context(), e.people["Ed"], id, Patch{}); !errors.Is(err, ErrNothingChanged) {
		t.Errorf("an empty patch: %v", err)
	}
	empty := ""
	model := "m"
	if _, err := e.service.Update(t.Context(), e.people["Ed"], id, Patch{Model: &model}); err != nil {
		t.Fatal(err)
	}
	cleared, err := e.service.Update(t.Context(), e.people["Ed"], id, Patch{Model: &empty})
	if err != nil || cleared.Model != nil {
		t.Errorf("clearing the model: %+v %v", cleared.Model, err)
	}
}

func TestUpdateChecksScopeAndNameAgainstTheOwner(t *testing.T) {
	e := newEnv(t)
	a := e.create("Ed", basic("Mine"))
	e.create("Eve", basic("Taken"))
	e.hidden["secret"] = true

	taken := "taken"
	_, err := e.service.Update(t.Context(), e.people["Ed"], e.id(a), Patch{Name: &taken})
	wantInvalid(t, err, CodeNameTaken)

	scope := []string{"secret"}
	_, err = e.service.Update(t.Context(), e.people["Ada"], e.id(a), Patch{DatasourceUIDs: &scope})
	wantInvalid(t, err, CodeScopeNotRead)

	other := "x"
	if _, err := e.service.Update(t.Context(), e.people["Eve"], e.id(a), Patch{Name: &other}); !errors.Is(err, ErrNotFound) {
		t.Errorf("someone who cannot see it: %v, want not found", err)
	}
	if got, err := e.service.Update(t.Context(), e.people["Ada"], e.id(a), Patch{Name: &other}); err != nil || got.Name != "x" {
		t.Errorf("an Admin renaming: %+v %v", got, err)
	}
}

func TestPauseAndResumeFollowTheMachine(t *testing.T) {
	e := newEnv(t)
	a := e.create("Ed", basic("a"))
	id := e.id(a)

	paused, err := e.service.Pause(t.Context(), e.people["Ed"], id)
	if err != nil || paused.State != StatePaused {
		t.Fatalf("pause: %+v %v", paused, err)
	}
	var refusal *lifecycle.Refusal
	if _, err := e.service.Pause(t.Context(), e.people["Ed"], id); !errors.As(err, &refusal) {
		t.Errorf("pausing a paused agent: %v, want a refusal", err)
	}
	if !contains(paused.AllowedActions, ActionResume) || contains(paused.AllowedActions, ActionRun) {
		t.Errorf("allowed actions of a paused agent: %v", paused.AllowedActions)
	}
	resumed, err := e.service.Resume(t.Context(), e.people["Ada"], id)
	if err != nil || resumed.State != StateActive {
		t.Fatalf("resume: %+v %v", resumed, err)
	}
	for _, action := range []string{"saved_agent.pause", "saved_agent.resume"} {
		if got := e.d.AuditEvents(t, action); len(got) != 1 {
			t.Errorf("%s audit events %+v, want 1", action, got)
		}
	}
}

func TestAStoppedAgentResumesOnlyOnceItsOwnerReadsTheScopeAgain(t *testing.T) {
	e := newEnv(t)
	a := e.create("Ed", Input{Name: "a", Instructions: "x", DatasourceUIDs: []string{"loki"}})
	id := e.id(a)
	e.d.Exec(t, `UPDATE agents SET state = 'stopped_lost_access' WHERE id = $1`, id)
	e.hidden["loki"] = true

	_, err := e.service.Resume(t.Context(), e.people["Ed"], id)
	wantInvalid(t, err, CodeScopeNotRead)

	e.hidden["loki"] = false
	got, err := e.service.Resume(t.Context(), e.people["Ed"], id)
	if err != nil || got.State != StateActive {
		t.Errorf("resume once readable: %+v %v", got, err)
	}
}

func TestDeleteKeepsTheObservationAndNeedsTheOwnerOrAnAdmin(t *testing.T) {
	e := newEnv(t)
	a := e.create("Ed", basic("a"))
	id := e.id(a)
	e.d.Exec(t, `INSERT INTO messages (workspace_id, conversation_id, kind, author_kind, author_id, author_name, body)
		SELECT $1, c.id, 'wake', 'agent', $2, 'a', 'Run now by Ed' FROM conversations c WHERE c.subject_kind = 'agent' AND c.agent_id = $2`, workspace.DefaultID, id)
	if err := e.service.Delete(t.Context(), e.people["Eve"], id); !errors.Is(err, ErrNotFound) {
		t.Errorf("a stranger: %v, want not found", err)
	}
	if err := e.service.Delete(t.Context(), e.people["Ed"], id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.service.Get(t.Context(), e.people["Ed"], id); !errors.Is(err, ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
	var obs pgtype.UUID
	_ = obs.Scan(a.ObservationID)
	if _, err := e.notes.Get(t.Context(), e.people["Ed"], obs); err != nil {
		t.Errorf("the observation went with the agent: %v", err)
	}
	if got := e.d.AuditEvents(t, "saved_agent.delete"); len(got) != 1 {
		t.Errorf("audit events %+v, want 1", got)
	}
	var chats int
	if err := e.d.SQLDB(t).QueryRowContext(t.Context(), `SELECT count(*) FROM conversations WHERE subject_kind = 'agent'`).Scan(&chats); err != nil || chats != 0 {
		t.Errorf("the agent's chat outlived it: %d %v", chats, err)
	}
}

func TestOpeningADeletedAgentsConversationIsNotFoundAndLeavesNoConversation(t *testing.T) {
	e := newEnv(t)
	id := e.id(e.create("Ed", basic("a")))
	if err := e.service.Delete(t.Context(), e.people["Ed"], id); err != nil {
		t.Fatal(err)
	}
	if _, err := e.service.conversationOf(t.Context(), id); !errors.Is(err, ErrNotFound) {
		t.Errorf("conversationOf a deleted agent = %v, want not found", err)
	}
	var chats int
	if err := e.d.SQLDB(t).QueryRowContext(t.Context(), `SELECT count(*) FROM conversations WHERE subject_kind = 'agent'`).Scan(&chats); err != nil || chats != 0 {
		t.Errorf("a conversation was opened for a deleted agent: %d %v", chats, err)
	}
}

func TestDeletingTheObservationLeavesTheAgentWithout(t *testing.T) {
	e := newEnv(t)
	a := e.create("Ed", basic("a"))
	var obs pgtype.UUID
	_ = obs.Scan(a.ObservationID)
	if err := e.notes.Delete(t.Context(), e.people["Ed"], obs); err != nil {
		t.Fatal(err)
	}
	got, err := e.service.Get(t.Context(), e.people["Ed"], e.id(a))
	if err != nil || got.ObservationID != "" {
		t.Errorf("agent %+v (%v), want no observation id", got.ObservationID, err)
	}
}

func contains(actions []Action, want Action) bool {
	for _, a := range actions {
		if a == want {
			return true
		}
	}
	return false
}

func TestAnUpdateCountsOnlyFieldsWhoseValueDiffers(t *testing.T) {
	e := newEnv(t)
	model, cost := "fast", 3.0
	a := e.create("Ed", Input{
		Name: "Checkout", Instructions: "Watch checkout.", DatasourceUIDs: []string{"loki"}, Tools: []string{"query_range"},
		Model: &model, CostCapUSD: &cost,
	})
	id := e.id(a)
	e.hidden["loki"] = true
	e.tools.refuse["query_range"] = "not allowed any more"
	e.choice = errors.New("unknown model")

	same := Patch{
		Name: &a.Name, Instructions: &a.Instructions, DatasourceUIDs: &a.DatasourceUIDs, Tools: &a.Tools,
		Model: &model, CostCapUSD: &cost,
	}
	got, err := e.service.Update(t.Context(), e.people["Ed"], id, same)
	if err != nil || got.Name != "Checkout" {
		t.Fatalf("resending every stored value: %v, want it accepted without rechecking anything", err)
	}
	if events := e.d.AuditEvents(t, "saved_agent.update"); len(events) != 0 {
		t.Errorf("%d update events for an update that changed nothing", len(events))
	}

	e.hidden["loki"], e.choice = false, nil
	delete(e.tools.refuse, "query_range")
	instructions := "Watch checkout and payments."
	same.Instructions = &instructions
	if _, err := e.service.Update(t.Context(), e.people["Ed"], id, same); err != nil {
		t.Fatal(err)
	}
	events := e.d.AuditEvents(t, "saved_agent.update")
	if len(events) != 1 {
		t.Fatalf("%d update events, want 1", len(events))
	}
	if changed, _ := events[0].Data["changed"].([]any); len(changed) != 1 || changed[0] != "instructions" {
		t.Errorf("audit changed %v, want only instructions", events[0].Data["changed"])
	}
}

func TestAModelWithoutAPriceCannotBeSavedBecauseTheBudgetCannotBeEnforced(t *testing.T) {
	e := newEnv(t)
	e.unpriced = true
	model := "local"
	_, err := e.service.Create(t.Context(), e.people["Ed"], Input{Name: "a", Instructions: "x", Model: &model})
	wantInvalid(t, err, CodeModelUnpriced)
	if !strings.Contains(err.Error(), "budget cannot be enforced") {
		t.Errorf("message %q", err.Error())
	}
	if _, err := e.service.Create(t.Context(), e.people["Ed"], basic("b")); err == nil {
		t.Error("an agent on the default model was saved while it has no price")
	}

	e.unpriced = false
	a := e.create("Ed", basic("c"))
	e.unpriced = true
	other := "other"
	_, err = e.service.Update(t.Context(), e.people["Ed"], e.id(a), Patch{Model: &other})
	wantInvalid(t, err, CodeModelUnpriced)
	name := "renamed"
	if _, err := e.service.Update(t.Context(), e.people["Ed"], e.id(a), Patch{Name: &name}); err != nil {
		t.Errorf("a rename that leaves the model alone: %v", err)
	}
}

func TestAnAgentWhoseModelLostItsPriceDoesNotRunAndIsNotStopped(t *testing.T) {
	e := newEnv(t)
	a := e.create("Ed", basic("Checkout"))
	e.unpriced = true

	_, err := e.service.RunNow(t.Context(), e.people["Ed"], e.id(a))
	wantInvalid(t, err, CodeModelUnpriced)
	var refusal *revisions.SavedAgentRefusal
	if err := e.service.Admit(t.Context(), a.ID); !errors.As(err, &refusal) || !strings.Contains(refusal.Message, "no price") {
		t.Errorf("admit: %v, want a refusal naming the missing price", err)
	}
	if len(e.runs.started) != 0 {
		t.Error("a run started for an unpriced model")
	}
	e.unpriced = false
	if got, _ := e.service.Get(t.Context(), e.people["Ed"], e.id(a)); got.State != StateActive {
		t.Errorf("state %v, want active: a missing price is not lost access", got.State)
	}
	if err := e.service.Admit(t.Context(), a.ID); err != nil {
		t.Errorf("admit once priced: %v", err)
	}
}

func TestTellMustNameExistingPeopleAndTeamsAndAnUnavailableOneIsKept(t *testing.T) {
	e := newEnv(t)
	uuid := func(s string) pgtype.UUID {
		var id pgtype.UUID
		if err := id.Scan(s); err != nil {
			t.Fatal(err)
		}
		return id
	}
	ada, vic := uuid(e.people["Ada"].ID), uuid(e.people["Vic"].ID)
	team := uuid(e.scalar(`INSERT INTO teams (name, workspace_id) VALUES ('Payments', $1) RETURNING id::text`, workspace.DefaultID))
	stranger := uuid("0190a5c0-0000-7000-8000-0000000000aa")

	_, err := e.service.Create(t.Context(), e.people["Ed"], Input{Name: "a", Instructions: "x", TellUserIDs: []pgtype.UUID{stranger}})
	wantInvalid(t, err, CodeInvalid)
	_, err = e.service.Create(t.Context(), e.people["Ed"], Input{Name: "a", Instructions: "x", TellTeamIDs: []pgtype.UUID{stranger}})
	wantInvalid(t, err, CodeInvalid)

	a := e.create("Ed", Input{Name: "a", Instructions: "x", TellUserIDs: []pgtype.UUID{ada, vic}, TellTeamIDs: []pgtype.UUID{team}})
	if len(a.Tell.Users) != 2 || a.Tell.Users[0].Name != "Ada" || len(a.Tell.Teams) != 1 || a.Tell.Teams[0].Name != "Payments" {
		t.Fatalf("tell %+v", a.Tell)
	}

	e.d.Exec(t, `UPDATE users SET deactivated_at = now() WHERE id = $1`, e.people["Vic"].ID)
	got, err := e.service.Get(t.Context(), e.people["Ed"], e.id(a))
	if err != nil || len(got.Tell.Users) != 2 || got.Tell.Users[1].ID != e.people["Vic"].ID || got.Tell.Users[1].Name != "" {
		t.Fatalf("tell %+v (%v), want the deactivated person kept with no name", got.Tell, err)
	}

	same := []pgtype.UUID{ada, vic}
	instructions := "Watch more."
	if _, err := e.service.Update(t.Context(), e.people["Ed"], e.id(a), Patch{Instructions: &instructions, TellUserIDs: &same}); err != nil {
		t.Errorf("saving a list that still holds a deactivated person: %v", err)
	}
	eve := uuid(e.people["Eve"].ID)
	e.d.Exec(t, `UPDATE users SET deactivated_at = now() WHERE id = $1`, e.people["Eve"].ID)
	added := []pgtype.UUID{ada, vic, eve}
	_, err = e.service.Update(t.Context(), e.people["Ed"], e.id(a), Patch{TellUserIDs: &added})
	wantInvalid(t, err, CodeInvalid)
	missing := []pgtype.UUID{stranger}
	_, err = e.service.Update(t.Context(), e.people["Ed"], e.id(a), Patch{TellTeamIDs: &missing})
	wantInvalid(t, err, CodeInvalid)
}
