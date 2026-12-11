package tools_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/agent/tools"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func TestASavedAgentRunCallsOnlyItsAllowlist(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)
	req := w.request(w.editor, "ask", nil)
	run := tools.Run{Mode: tools.ModeInvestigate, RequestID: req, SavedAgent: "a1", Tools: []string{"list_dashboards"}}

	w.okIn(w.editor, run, "list_dashboards", nil)
	o := w.callIn(w.editor, run, "query_instant", map[string]any{"datasource": "prom", "query": "vector(1)"})
	wantCode(t, o, tools.CodeToolNotAllowed)
	wantIn(t, o, "query_instant is not on this saved agent's tool list", "list_dashboards", "save_answer")

	plain := tools.Run{Mode: tools.ModeInvestigate, RequestID: req}
	w.okIn(w.editor, plain, "query_instant", map[string]any{"datasource": "prom", "query": "vector(1)"})

	none := tools.Run{Mode: tools.ModeInvestigate, RequestID: req, SavedAgent: "a1"}
	wantCode(t, w.callIn(w.editor, none, "list_dashboards", nil), tools.CodeToolNotAllowed)
}

func TestAnAllowlistHidesTheToolsItLeavesOut(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)
	run := tools.Run{Mode: tools.ModeInvestigate, SavedAgent: "a1", Tools: []string{"list_dashboards", "query_range"}}
	var offered []string
	for _, tl := range w.reg.List() {
		if tl.OfferedInRun(run) {
			offered = append(offered, tl.Name)
		}
	}
	slices.Sort(offered)
	if want := []string{"list_dashboards", "query_range", "react", "save_answer", "unreact", "whats_changed"}; !slices.Equal(offered, want) {
		t.Errorf("a run offers %v, want %v", offered, want)
	}
}

func TestAFolderScopeNarrowsWhatARunSees(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)
	inside := w.folder(w.editor, "Inside")
	outside := w.folder(w.editor, "Outside")
	w.dashboard(w.editor, inside, "Seen")
	w.dashboard(w.editor, outside, "Hidden")
	req := w.request(w.editor, "ask", nil)

	titles := func(run tools.Run) []string {
		var got []string
		for _, item := range w.okIn(w.editor, run, "list_dashboards", nil).list("dashboards") {
			got = append(got, item.(map[string]any)["title"].(string))
		}
		return got
	}
	open := tools.Run{Mode: tools.ModeInvestigate, RequestID: req}
	if got := titles(open); !slices.Contains(got, "Seen") || !slices.Contains(got, "Hidden") {
		t.Fatalf("without a folder scope a run sees %v", got)
	}
	scoped := tools.Run{Mode: tools.ModeInvestigate, RequestID: req, SavedAgent: "a1", Tools: []string{"list_dashboards"}, Folders: []pgtype.UUID{inside}}
	if got := titles(scoped); !slices.Equal(got, []string{"Seen"}) {
		t.Errorf("with a folder scope a run sees %v, want only Seen", got)
	}
}

func TestTheAllowlistIsCheckedAgainstTheOwner(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)
	ctx := w.t.Context()
	for _, tc := range []struct {
		name  string
		names []string
		want  string
	}{
		{"fine", []string{"list_dashboards", "query_range", "save_answer"}, ""},
		{"unknown", []string{"nope"}, `unknown tool "nope"`},
		{"a write tool", []string{"create_dashboard"}, "not a tool an investigation can use"},
		{"above the owner's role", []string{"search_audit_events"}, "needs the role admin and its owner's role is editor"},
		{"an MCP source nobody opened", []string{"call_mcp_tool"}, "no source is open to its owner"},
	} {
		err := w.reg.CheckAllowlist(ctx, w.editor, tc.names)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: %v, want it to say %q", tc.name, err, tc.want)
		}
	}
	if err := w.reg.CheckAllowlist(ctx, w.admin, []string{"search_audit_events"}); err != nil {
		t.Errorf("an Admin owner: %v", err)
	}
}

func TestAllowableToolsAreTheOnesTheOwnerMayPick(t *testing.T) {
	t.Parallel()
	w := newWorld(t, nil)
	names := func(list []tools.AllowableTool) []string {
		out := make([]string, len(list))
		for i, tl := range list {
			out[i] = tl.Name
			if tl.Description == "" {
				t.Errorf("%s has no description", tl.Name)
			}
		}
		return out
	}
	editor := names(w.reg.AllowableTools(w.t.Context(), w.editor))
	for _, want := range []string{"list_dashboards", "query_range"} {
		if !slices.Contains(editor, want) {
			t.Errorf("an editor may not pick %s: %v", want, editor)
		}
	}
	for _, not := range []string{"save_answer", "create_dashboard", "search_audit_events", "call_mcp_tool"} {
		if slices.Contains(editor, not) {
			t.Errorf("an editor may pick %s", not)
		}
	}
	if admin := names(w.reg.AllowableTools(w.t.Context(), w.admin)); !slices.Contains(admin, "search_audit_events") {
		t.Errorf("an Admin may not pick search_audit_events: %v", admin)
	}
}

func TestRunForCarriesTheSavedAgentOfARequest(t *testing.T) {
	t.Parallel()
	const folder = "6f1b2f2e-0000-4000-8000-000000000001"
	req := revisions.Request{
		ID: "0190a5c0-0000-7000-8000-00000000abcd", Intent: revisions.IntentAsk, Investigation: true,
		SavedAgent: &revisions.AgentScope{ID: "a1", Tools: []string{"query_range"}, FolderIDs: []string{folder}},
	}
	run, err := tools.RunFor(req)
	if err != nil {
		t.Fatal(err)
	}
	if run.SavedAgent != "a1" || !slices.Equal(run.Tools, []string{"query_range"}) || len(run.Folders) != 1 || run.Folders[0].String() != folder {
		t.Errorf("run = %+v", run)
	}
	req.SavedAgent.FolderIDs = []string{"not a uuid"}
	if _, err := tools.RunFor(req); !errors.Is(err, tools.ErrInvariant) {
		t.Errorf("a bad folder id: %v", err)
	}
	if plain, err := tools.RunFor(revisions.Request{ID: req.ID, Intent: revisions.IntentAsk}); err != nil || plain.SavedAgent != "" {
		t.Errorf("a plain run: %+v %v", plain, err)
	}
}
