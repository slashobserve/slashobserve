package actor

import (
	"context"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/origin"
)

const (
	userID = "11111111-1111-1111-1111-111111111111"
	runID  = "22222222-2222-2222-2222-222222222222"
)

func TestTheLabelIsObserverForARunAndThePersonOtherwise(t *testing.T) {
	t.Parallel()
	cases := []struct {
		a    Actor
		want string
	}{
		{Actor{Name: "Ada"}, "Ada"},
		{Actor{}, "Unknown"},
		{Actor{Name: "Ada", RunID: runID, Origin: origin.Origin{Kind: origin.MCP}}, "Observer"},
		{Actor{Name: "Ada", Origin: origin.Origin{Kind: origin.MCP, Client: " claude-code "}}, "Ada"},
		{Actor{Origin: origin.Origin{Kind: origin.MCP}}, "Unknown"},
	}
	for _, c := range cases {
		if got := c.a.Label(); got != c.want {
			t.Errorf("Label(%+v) = %q, want %q", c.a, got, c.want)
		}
	}
	long := []struct {
		a    Actor
		want string
	}{
		{Actor{Name: "Ada"}, "Ada"},
		{Actor{}, "Unknown"},
		{Actor{Name: "Ada", RunID: runID, Origin: origin.Origin{Kind: origin.MCP}}, "Observer for Ada"},
		{Actor{Name: "Ada", Origin: origin.Origin{Kind: origin.MCP, Client: " claude-code "}}, "Ada (via Claude Code)"},
		{Actor{Name: "Ada", Origin: origin.Origin{Kind: origin.MCP}}, "Ada (via MCP)"},
	}
	for _, c := range long {
		if got := c.a.LongLabel(); got != c.want {
			t.Errorf("LongLabel(%+v) = %q, want %q", c.a, got, c.want)
		}
	}
	for raw, want := range map[string]string{"Cursor-VSCode": "Cursor", "Visual Studio Code": "VS Code", "codex-mcp-client": "Codex", "  other ": "other"} {
		if got := ClientName(raw); got != want {
			t.Errorf("ClientName(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestAConnectedAgentIsNeverAttributedToTheRunInItsContext(t *testing.T) {
	t.Parallel()
	p := auth.Principal{Kind: auth.KindUser, ID: userID, Email: "ada@example.com"}
	ctx := origin.With(WithRun(context.Background(), runID), origin.Origin{Kind: origin.Web})
	if RunIn(ctx) != runID || RunIn(context.Background()) != "" {
		t.Fatalf("RunIn is wrong")
	}
	want := Actor{Kind: auth.KindUser, ID: userID, Name: "ada@example.com", Origin: origin.Origin{Kind: origin.Web}, RunID: runID}
	if got := In(ctx, p, ""); got != want {
		t.Errorf("In(run) = %+v, want %+v", got, want)
	}
	want.RunID = "explicit"
	if got := In(AsConnectedAgent(ctx), p, "explicit"); got != want {
		t.Errorf("In(connected) = %+v, want %+v", got, want)
	}
	want.RunID = ""
	if got := In(AsConnectedAgent(ctx), p, ""); got != want {
		t.Errorf("In(connected, no run) = %+v, want %+v", got, want)
	}
	p.Name = "Ada"
	if got := Of(p, origin.Origin{}, "").Name; got != "Ada" {
		t.Errorf("Of prefers the name: %q", got)
	}
}

func TestColumnsRoundTripAndFeedTheAuditLog(t *testing.T) {
	t.Parallel()
	a := Actor{Kind: auth.KindServiceAccount, ID: userID, Name: "ci", Origin: origin.Origin{Kind: origin.MCP, Client: "zed"}, RunID: runID}
	c, err := a.Columns()
	if err != nil {
		t.Fatal(err)
	}
	if got := FromColumns(c); got != a {
		t.Errorf("FromColumns = %+v, want %+v", got, a)
	}
	by := c.AuditBy()
	want := &audit.By{
		Actor:  audit.Actor{Kind: "service_account", ID: uuid.NullUUID{UUID: uuid.MustParse(userID), Valid: true}, Name: "ci"},
		Origin: audit.Origin{Kind: "mcp", Client: "zed"},
		RunID:  uuid.NullUUID{UUID: uuid.MustParse(runID), Valid: true},
	}
	if !reflect.DeepEqual(by, want) {
		t.Errorf("AuditBy = %+v, want %+v", by, want)
	}
	noRun, err := Actor{Kind: auth.KindUser, ID: userID}.Columns()
	if err != nil || noRun.RunID.Valid || noRun.Origin.Valid {
		t.Errorf("no run columns = %+v, %v", noRun, err)
	}
	if got := FromColumns(Columns{ID: pgtype.UUID{}}); got.Origin != (origin.Origin{}) {
		t.Errorf("null origin = %+v", got.Origin)
	}
	if _, err := (Actor{ID: "nope"}).Columns(); err == nil {
		t.Errorf("a bad id was accepted")
	}
	if _, err := (Actor{ID: userID, RunID: "nope"}).Columns(); err == nil {
		t.Errorf("a bad run id was accepted")
	}
}

func TestTheJSONNamesTheAgentAndWhoItActedFor(t *testing.T) {
	t.Parallel()
	s := func(v string) *string { return &v }
	cases := []struct {
		a    Actor
		want JSON
	}{
		{
			Actor{Kind: auth.KindUser, ID: userID, Name: "Ada", Origin: origin.Origin{Kind: origin.MCP, Client: "cursor"}},
			JSON{
				Kind: "user", ID: userID, Name: "Ada", Origin: s("mcp"), Client: s("Cursor"), Label: "Ada",
				ActingFor: &ActingForJSON{Kind: "user", ID: userID, Name: "Ada"},
				Agent:     &AgentJSON{Kind: "mcp", Name: "Cursor", Client: s("Cursor")},
			},
		},
		{
			Actor{Kind: auth.KindServiceAccount, ID: userID, Name: "ci", Origin: origin.Origin{Kind: origin.MCP}},
			JSON{
				Kind: "service_account", ID: userID, Name: "ci", Origin: s("mcp"), Label: "ci",
				ActingFor: &ActingForJSON{Kind: "service_account", ID: userID, Name: "ci"},
				Agent:     &AgentJSON{Kind: "service_account", Name: "ci"},
			},
		},
		{
			Actor{Kind: auth.KindServiceAccount, ID: userID, Origin: origin.Origin{Kind: origin.MCP}},
			JSON{
				Kind: "service_account", ID: userID, Origin: s("mcp"), Label: "Unknown",
				ActingFor: &ActingForJSON{Kind: "service_account", ID: userID, Name: "Unknown"},
				Agent:     &AgentJSON{Kind: "service_account", Name: "Service account"},
			},
		},
		{
			Actor{Kind: auth.KindUser, ID: userID, Name: "Ada", RunID: runID, Origin: origin.Origin{Kind: origin.Web}, Agent: Agent{Kind: AgentBuiltin, Name: "Observer"}},
			JSON{
				Kind: "user", ID: userID, Name: "Ada", Origin: s("web"), RunID: s(runID), Label: "Observer",
				ActingFor: &ActingForJSON{Kind: "user", ID: userID, Name: "Ada"},
				Agent:     &AgentJSON{Kind: "builtin", Name: "Observer"},
			},
		},
		{
			Actor{Kind: auth.KindUser, ID: userID, Name: "Ada", RunID: runID, Origin: origin.Origin{Kind: origin.Web}, Agent: Agent{Kind: AgentSaved, Name: "Checkout watcher"}},
			JSON{
				Kind: "user", ID: userID, Name: "Ada", Origin: s("web"), RunID: s(runID), Label: "Checkout watcher",
				ActingFor: &ActingForJSON{Kind: "user", ID: userID, Name: "Ada"},
				Agent:     &AgentJSON{Kind: "saved", Name: "Checkout watcher"},
			},
		},
		{
			Actor{Kind: auth.KindUser, ID: userID, Name: "Ada", RunID: runID, Origin: origin.Origin{Kind: origin.Web}, Agent: Agent{Kind: AgentA2A, Name: "Incident bot"}},
			JSON{
				Kind: "user", ID: userID, Name: "Ada", Origin: s("web"), RunID: s(runID), Label: "Incident bot",
				ActingFor: &ActingForJSON{Kind: "user", ID: userID, Name: "Ada"},
				Agent:     &AgentJSON{Kind: "a2a", Name: "Incident bot"},
			},
		},
		{
			Actor{Kind: auth.KindServiceAccount, ID: userID, Name: "pager", RunID: runID, Origin: origin.Origin{Kind: origin.Web}, Agent: Agent{Kind: AgentServiceAccount, Name: "pager"}},
			JSON{
				Kind: "service_account", ID: userID, Name: "pager", Origin: s("web"), RunID: s(runID), Label: "pager",
				ActingFor: &ActingForJSON{Kind: "service_account", ID: userID, Name: "pager"},
				Agent:     &AgentJSON{Kind: "service_account", Name: "pager"},
			},
		},
		{
			Actor{Kind: auth.KindUser, ID: userID, Name: "Ada", RunID: runID, Origin: origin.Origin{Kind: origin.MCP, Client: "cursor"}, Agent: Agent{Kind: AgentMCP, Name: "Cursor"}},
			JSON{
				Kind: "user", ID: userID, Name: "Ada", Origin: s("mcp"), Client: s("Cursor"), RunID: s(runID), Label: "Ada",
				ActingFor: &ActingForJSON{Kind: "user", ID: userID, Name: "Ada"},
				Agent:     &AgentJSON{Kind: "mcp", Name: "Cursor", Client: s("Cursor")},
			},
		},
		{
			Actor{Kind: auth.KindUser, ID: userID, Name: "Ada", RunID: runID, Origin: origin.Origin{Kind: origin.Web, Client: "cursor"}},
			JSON{
				Kind: "user", ID: userID, Name: "Ada", Origin: s("web"), RunID: s(runID), Label: "Observer",
				ActingFor: &ActingForJSON{Kind: "user", ID: userID, Name: "Ada"},
				Agent:     &AgentJSON{Kind: "builtin", Name: "Observer"},
			},
		},
		{
			Actor{Kind: auth.KindUser, ID: userID, Name: "Ada"},
			JSON{Kind: "user", ID: userID, Name: "Ada", Label: "Ada"},
		},
	}
	for _, c := range cases {
		if got := c.a.JSON(); !reflect.DeepEqual(got, c.want) {
			t.Errorf("JSON(%+v) = %+v, want %+v", c.a, got, c.want)
		}
	}
}

func TestTheLabelNamesTheAgentOfARunByKind(t *testing.T) {
	t.Parallel()
	on := func(kind, name string) Actor {
		return Actor{Name: "Ada", RunID: runID, Agent: Agent{Kind: kind, Name: name}}
	}
	cases := []struct {
		a           Actor
		label, long string
	}{
		{on(AgentBuiltin, "Observer"), "Observer", "Observer for Ada"},
		{on(AgentSaved, "Checkout watcher"), "Checkout watcher", "Checkout watcher"},
		{on(AgentA2A, "Incident bot"), "Incident bot", "Incident bot"},
		{on(AgentServiceAccount, "pager"), "pager", "pager"},
		{on(AgentMCP, "Cursor"), "Ada", "Ada"},
		{on(AgentSaved, ""), "Ada", "Ada"},
	}
	for _, c := range cases {
		if got := c.a.Label(); got != c.label {
			t.Errorf("Label(%+v) = %q, want %q", c.a.Agent, got, c.label)
		}
		if got := c.a.LongLabel(); got != c.long {
			t.Errorf("LongLabel(%+v) = %q, want %q", c.a.Agent, got, c.long)
		}
	}
}

func TestColumnsCarryTheAgentOfTheRun(t *testing.T) {
	t.Parallel()
	var id pgtype.UUID
	if err := id.Scan(runID); err != nil {
		t.Fatal(err)
	}
	got := FromColumns(Columns{Kind: "user", Name: "Ada", RunID: id, AgentKind: AgentSaved, AgentName: "Checkout watcher"})
	if got.Agent != (Agent{Kind: AgentSaved, Name: "Checkout watcher"}) || got.RunID != runID {
		t.Errorf("enriched = %+v", got)
	}
	if bare := FromColumns(Columns{Kind: "user", Name: "Ada", RunID: id}); bare.Agent != (Agent{}) || bare.Label() != "Observer" {
		t.Errorf("a run with no agent read = %+v", bare)
	}
}
