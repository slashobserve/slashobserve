package revisions_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func TestARunSummaryNamesItsToolsAndShowsSourcesOnlyToFullReaders(t *testing.T) {
	svc, d := newService(t, reviserFunc(func(context.Context, revisions.Request) (revisions.Result, error) {
		return revisions.Result{}, errors.New("unused")
	}))
	eve := auth.Principal{Kind: auth.KindUser, ID: strangerID, Name: "Eve", Role: auth.RoleEditor}
	dash := seedDashboard(t, d, 1)
	revise := startTurn(t, svc, user, revisions.StartRequest{Prompt: text("add a panel"), Kind: text(revisions.KindRevise), DashboardID: text(dash.String())})
	private := startTurn(t, svc, user, revisions.StartRequest{Prompt: text("why is it slow"), Kind: text(revisions.KindAsk), DashboardID: text(dash.String())})
	for _, run := range []string{revise.String(), private.String()} {
		d.Exec(t, `UPDATE agent_requests SET run_usage = '{"tool_calls": 4}'::jsonb,
			steps = jsonb_build_array(
				jsonb_build_object('at', now(), 'attempt', 1, 'phase', 'discover', 'tool', 'agent', 'status', 'ok', 'message', 'Routed', 'duration_ms', 0),
				jsonb_build_object('at', now(), 'attempt', 1, 'phase', 'query', 'tool', 'query_range', 'status', 'ok', 'message', 'Queried', 'duration_ms', 5),
				jsonb_build_object('at', now(), 'attempt', 1, 'phase', 'discover', 'tool', 'call_mcp_tool', 'source', 'source code', 'status', 'ok', 'message', 'Called', 'duration_ms', 5),
				jsonb_build_object('at', now(), 'attempt', 1, 'phase', 'discover', 'tool', 'call_mcp_tool', 'source', 'source code', 'status', 'ok', 'message', 'Called', 'duration_ms', 5),
				jsonb_build_object('at', now(), 'attempt', 1, 'phase', 'discover', 'tool', 'call_mcp_tool', 'source', 'tickets', 'status', 'error', 'message', 'Called', 'duration_ms', 5),
				jsonb_build_object('at', now(), 'attempt', 1, 'phase', 'discover', 'tool', 'report_run', 'status', 'ok', 'message', 'Reported', 'duration_ms', 0))
			WHERE id = $1::uuid`, run)
	}

	full := []revisions.RunTool{{Name: "query_range"}, {Name: "call_mcp_tool", Source: "source code"}, {Name: "call_mcp_tool", Source: "tickets"}}
	redacted := []revisions.RunTool{{Name: "query_range"}, {Name: "call_mcp_tool"}}
	for _, tc := range []struct {
		name  string
		who   auth.Principal
		run   string
		tools []revisions.RunTool
	}{
		{"the requester", user, revise.String(), full},
		{"an Admin", bea, private.String(), full},
		{"another editor of a chat revision", eve, revise.String(), redacted},
		{"another editor of a private ask", eve, private.String(), nil},
	} {
		summary, found, err := svc.RunSummary(reading(t.Context()), mustUUID(t, tc.run), tc.who)
		switch {
		case err != nil:
			t.Fatalf("%s: %v", tc.name, err)
		case tc.tools == nil:
			if found {
				t.Errorf("%s read the summary %+v of a run they cannot see", tc.name, summary)
			}
		case !found || summary.Calls != 4 || summary.AssignedKind != revisions.AssignBuiltin || !slices.Equal(summary.Tools, tc.tools):
			t.Errorf("%s: summary %+v found %v, want 4 calls by the built-in agent with %+v", tc.name, summary, found, tc.tools)
		}
	}

	for _, who := range []auth.Principal{user, eve} {
		rec := call(chatRunEngine(svc, who), http.MethodGet, "/api/v1/observe/"+revise.String(), "")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s read the run: %d %s", who.Name, rec.Code, rec.Body)
		}
		if shown := strings.Contains(rec.Body.String(), `"source":"source code"`); shown != (who.ID == user.ID) {
			t.Errorf("%s reads the step's source %v", who.Name, shown)
		}
	}
}
