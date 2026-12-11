package tools

import (
	"bytes"
	"encoding/json"
	"flag"
	"io/fs"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/agent/route"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/config"
)

var update = flag.Bool("update", false, "rewrite spec/examples/agent/route/task-tools.json")

const taskToolsFile = "../../../spec/examples/agent/route/task-tools.json"

var placeholderPattern = regexp.MustCompile(`\{[a-z_]+\}`)

func registry(ledger bool) *Registry { return New(Deps{LedgerTool: ledger}) }

func toolNames(ts []Tool, keep func(Tool) bool) []string {
	var names []string
	for _, t := range ts {
		if keep(t) {
			names = append(names, t.Name)
		}
	}
	return names
}

func toolByName(t *testing.T, r *Registry, name string) Tool {
	t.Helper()
	for _, tl := range r.List() {
		if tl.Name == name {
			return tl
		}
	}
	t.Fatalf("no tool %s", name)
	return Tool{}
}

func readDoc(t *testing.T, rel string) string {
	t.Helper()
	raw, err := fs.ReadFile(os.DirFS("../../.."), rel)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func backticked(s string) []string {
	var names []string
	for _, m := range regexp.MustCompile("`([a-z_]+)`").FindAllStringSubmatch(s, -1) {
		names = append(names, m[1])
	}
	slices.Sort(names)
	return names
}

func runShapes() []Run {
	var runs []Run
	for _, mode := range []Mode{ModeCreate, ModeRevise, ModeSuggest, ModeInvestigate} {
		runs = append(runs,
			Run{Mode: mode},
			Run{Mode: mode, ChatID: "c"},
			Run{Mode: mode, ChatID: "c", ThreadAsk: true},
			Run{Mode: mode, ChatID: "c", Investigation: true},
			Run{Mode: mode, DashboardID: "d", Observations: []string{"o"}, ChatID: "c"},
			Run{Mode: mode, Task: route.Logs},
		)
	}
	return runs
}

func TestSurfacesDifferOnlyByNamedVariants(t *testing.T) {
	t.Parallel()
	allowed := map[string]map[string]bool{}
	defined := map[string]bool{}
	for _, v := range variants {
		for _, p := range v.placeholders() {
			defined[p] = true
			for _, tool := range v.tools {
				if allowed[tool] == nil {
					allowed[tool] = map[string]bool{}
				}
				allowed[tool][p] = true
			}
		}
	}
	usedBy := map[string][]string{}
	raw := map[string]bool{}
	for _, e := range (&Registry{deps: Deps{LedgerTool: true}}).baseEntries() {
		used := placeholderPattern.FindAllString(e.tool.Description+string(e.tool.InputSchema), -1)
		raw[e.tool.Name] = len(used) > 0
		for _, p := range used {
			if !allowed[e.tool.Name][p] {
				t.Errorf("%s uses %s, which no variant naming it fills", e.tool.Name, p)
			}
			usedBy[p] = append(usedBy[p], e.tool.Name)
		}
	}
	for p := range defined {
		if len(usedBy[p]) == 0 {
			t.Errorf("variant placeholder %s is used by no tool", p)
		}
	}
	for _, v := range variants {
		for _, tool := range v.tools {
			if !slices.ContainsFunc(v.placeholders(), func(p string) bool { return slices.Contains(usedBy[p], tool) }) {
				t.Errorf("variant %q names %s, which uses none of its placeholders", v.name, tool)
			}
		}
	}

	for _, tl := range registry(true).List() {
		texts := map[string]string{"mcp description": tl.Description, "agent description": tl.AgentDescription, "mcp schema": string(tl.InputSchema), "agent schema": string(tl.AgentInputSchema)}
		for surface, text := range texts {
			if left := placeholderPattern.FindString(text); left != "" {
				t.Errorf("%s %s keeps %s", tl.Name, surface, left)
			}
		}
		if !json.Valid(tl.InputSchema) || !json.Valid(tl.AgentInputSchema) {
			t.Errorf("%s has a schema that is not JSON", tl.Name)
		}
		if !raw[tl.Name] && (tl.Description != tl.AgentDescription || !bytes.Equal(tl.InputSchema, tl.AgentInputSchema)) {
			t.Errorf("%s differs between surfaces without a variant", tl.Name)
		}
		if len(tl.Description) >= 2000 || len(tl.AgentDescription) >= 2000 {
			t.Errorf("%s description is %d bytes over MCP and %d for the agent, over the 2000-byte cap", tl.Name, len(tl.Description), len(tl.AgentDescription))
		}
		for _, mode := range []Mode{ModeCreate, ModeRevise, ModeSuggest, ModeInvestigate} {
			for _, investigation := range []bool{false, true} {
				run := tl.ForRun(mode, investigation)
				if left := placeholderPattern.FindString(run.Description + string(run.InputSchema)); left != "" || !json.Valid(run.InputSchema) || len(run.Description) >= 2000 {
					t.Errorf("%s for a %s run (investigation %v) keeps %q, valid %v, %d bytes", tl.Name, mode, investigation, left, json.Valid(run.InputSchema), len(run.Description))
				}
			}
		}
	}
}

func TestToolsLeftOutOfRuns(t *testing.T) {
	t.Parallel()
	want := []string{
		"apply_suggested_change", "backtest_agent_trigger", "cancel_run", "claim_draft", "claim_model_list", "claim_run", "conclude_run", "continue_run",
		"create_agent_trigger", "create_public_link", "create_saved_agent", "draft_agent", "draft_query", "duplicate_dashboard", "edit_comment", "finish_draft", "finish_model_list",
		"finish_run", "get_run_brief", "get_saved_agent", "list_agent_triggers", "list_agent_versions", "list_agent_wakes", "list_agents", "list_models", "list_public_links", "list_saved_agents", "make_dashboard", "merge_agent_draft", "merge_proposal", "open_chat", "open_thread", "pause_saved_agent", "post_message", "preview_share_answer",
		"release_run", "reopen_thread", "reply_to_comment", "report_run", "rerun_run", "resolve_thread",
		"restore_dashboard_version", "resume_saved_agent", "retry_run", "run_dashboard_health", "run_saved_agent", "save_run_answer", "set_chat_scope", "set_chat_state",
		"share_answer", "show_panel", "start_run", "update_agent_trigger", "update_saved_agent",
	}
	if got := slices.Sorted(maps.Keys(leftOutOfRuns)); !slices.Equal(got, want) {
		t.Errorf("left out of runs = %v\nwant %v", got, want)
	}
	for name, reason := range leftOutOfRuns {
		if strings.TrimSpace(reason) == "" {
			t.Errorf("%s is left out of runs with no reason", name)
		}
	}
	r := registry(true)
	if got := toolNames(r.List(), func(t Tool) bool { return t.MCPOnly }); !slices.Equal(got, want) {
		t.Errorf("MCPOnly tools = %v", got)
	}
	for _, run := range runShapes() {
		for _, name := range want {
			if toolByName(t, r, name).OfferedInRun(run) {
				t.Errorf("%s is offered in %+v", name, run)
			}
		}
	}
}

func TestRunsOfferEveryToolNotLeftOut(t *testing.T) {
	t.Parallel()
	for _, tl := range registry(true).List() {
		if leftOutOfRuns[tl.Name] != "" {
			continue
		}
		if !slices.ContainsFunc(runShapes(), tl.OfferedInRun) {
			t.Errorf("%s is neither offered in a run nor left out", tl.Name)
		}
	}
}

func TestAgentDocsStateTheToolCountsOfTheRegistry(t *testing.T) {
	t.Parallel()
	doc := readDoc(t, "docs/concepts/agent.md")
	match := func(pattern string) []string {
		t.Helper()
		m := regexp.MustCompile(pattern).FindStringSubmatch(doc)
		if m == nil {
			t.Fatalf("docs/concepts/agent.md has no line matching %s", pattern)
		}
		return m[1:]
	}
	number := func(s string) int {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	offers := func(r *Registry, run Run) int {
		return len(toolNames(r.List(), func(t Tool) bool { return t.OfferedInMode(run) }))
	}
	agentOnly := func(t Tool) bool { return t.AgentOnly }
	notAgentOnly := func(t Tool) bool { return !t.AgentOnly }
	base, loop := registry(false), registry(true)

	m := match("The server has (\\d+) tools: MCP clients get (\\d+), every one except (.+?), which only a run offers, and (.+?), which only the server's own agent calls")
	if got := []int{len(base.List()), len(toolNames(base.List(), notAgentOnly))}; got[0] != number(m[0]) || got[1] != number(m[1]) {
		t.Errorf("server and MCP counts = %v, docs say %s and %s", got, m[0], m[1])
	}
	if got, want := toolNames(base.List(), agentOnly), slices.Sorted(slices.Values(append(backticked(m[2]), backticked(m[3])...))); !slices.Equal(got, want) {
		t.Errorf("agent-only tools = %v, docs name %v", got, want)
	}

	m = match("A run offers (\\d+) of them in a new-dashboard or revision request, (\\d+) in an investigation and (\\d+) in a suggestion")
	for i, mode := range []Mode{ModeCreate, ModeInvestigate, ModeSuggest} {
		if got := offers(base, Run{Mode: mode}); got != number(m[i]) {
			t.Errorf("a %s run offers %d tools, docs say %s", mode, got, m[i])
		}
	}
	if offers(base, Run{Mode: ModeRevise}) != number(m[0]) {
		t.Errorf("a revise run offers %d tools, docs say %s", offers(base, Run{Mode: ModeRevise}), m[0])
	}

	m = match("the server has (\\d+) tools, MCP clients outside a run still get (\\d+) and an investigation offers (\\d+)")
	if got := []int{len(loop.List()), len(toolNames(loop.List(), notAgentOnly)), offers(loop, Run{Mode: ModeInvestigate})}; got[0] != number(m[0]) || got[1] != number(m[1]) || got[2] != number(m[2]) {
		t.Errorf("with the loop on: %v, docs say %v", got, m)
	}

	m = match("so it offers (\\d+) tools: the (\\d+) and these three")
	if got := offers(base, Run{Mode: ModeCreate, ChatID: "c"}); got != number(m[0]) || number(m[1])+len(contextReads) != got {
		t.Errorf("a chat question offers %d tools, docs say %s (the %s and three)", got, m[0], m[1])
	}

	m = match("The other (\\d+) tools are left out of every run")
	if number(m[0]) != len(leftOutOfRuns) {
		t.Errorf("%d tools are left out of runs, docs say %s", len(leftOutOfRuns), m[0])
	}
	_, section, _ := strings.Cut(doc, m[0]+" tools are left out")
	section, _, _ = strings.Cut(section, "\n\n[")
	var listed []string
	for _, line := range strings.Split(section, "\n")[1:] {
		names, _, _ := strings.Cut(line, ": ")
		listed = append(listed, backticked(names)...)
	}
	slices.Sort(listed)
	if got := slices.Sorted(maps.Keys(leftOutOfRuns)); !slices.Equal(listed, got) {
		t.Errorf("docs list the left out tools %v, registry has %v", listed, got)
	}
}

func TestTheMCPDocsListEveryToolWithItsLowestRole(t *testing.T) {
	t.Parallel()
	doc := readDoc(t, "docs/use/mcp.md")
	start := strings.Index(doc, "| Tool | Lowest role |\n")
	if start < 0 {
		t.Fatal("docs/use/mcp.md has no roles table")
	}
	table, _, _ := strings.Cut(doc[start:], "\n\n")
	rows := map[string]string{}
	row := regexp.MustCompile("^\\| `([a-z_]+)` \\| (Viewer|Commenter|Editor|Admin) \\|$")
	for _, line := range strings.Split(table, "\n")[2:] {
		m := row.FindStringSubmatch(line)
		if m == nil {
			t.Errorf("roles table row %q is not a tool and a role", line)
			continue
		}
		if _, dup := rows[m[1]]; dup {
			t.Errorf("%s has two rows", m[1])
		}
		rows[m[1]] = strings.ToLower(m[2])
	}
	for _, tl := range registry(true).List() {
		role, listed := rows[tl.Name]
		switch {
		case tl.AgentOnly && listed:
			t.Errorf("%s is listed, but MCP clients never get it", tl.Name)
		case !tl.AgentOnly && !listed:
			t.Errorf("%s has no row", tl.Name)
		case listed && role != string(tl.MinRole):
			t.Errorf("%s is listed as %s, its MinRole is %s", tl.Name, role, tl.MinRole)
		}
		delete(rows, tl.Name)
	}
	for name := range rows {
		t.Errorf("the roles table lists %s, which is not a tool", name)
	}
}

func TestToolRoles(t *testing.T) {
	t.Parallel()
	exceptions := map[string]auth.Role{
		"save_answer":            auth.RoleEditor,
		"run_dashboard_health":   auth.RoleAdmin,
		"aggregate_audit_events": auth.RoleAdmin,
		"get_audit_event":        auth.RoleAdmin,
		"get_audit_histogram":    auth.RoleAdmin,
		"list_audit_facets":      auth.RoleAdmin,
		"list_audit_fields":      auth.RoleAdmin,
		"search_audit_events":    auth.RoleAdmin,
	}
	for _, tl := range registry(true).List() {
		want, ok := exceptions[tl.Name]
		if !ok {
			want = auth.RoleViewer
		}
		if tl.MinRole != want {
			t.Errorf("%s MinRole = %s, want %s", tl.Name, tl.MinRole, want)
		}
	}
}

func TestARegistryRefusesAToolWithoutARoleOrRegisteredTwice(t *testing.T) {
	for _, tc := range []struct {
		change func(*Tool)
		panic  string
	}{
		{func(tl *Tool) { tl.MinRole = "" }, "tools: zz_probe has no MinRole"},
		{func(tl *Tool) { tl.Name = nameGetDashboard }, "tools: get_dashboard registered twice"},
	} {
		if got := registerProbe(tc.change); got != tc.panic {
			t.Errorf("New panicked with %v, want %q", got, tc.panic)
		}
	}
}

func registerProbe(change func(*Tool)) (panicked any) {
	builders := entryBuilders
	defer func() {
		entryBuilders = builders
		panicked = recover()
	}()
	entryBuilders = append(slices.Clone(builders), func(r *Registry) []entry {
		probe := Tool{Name: "zz_probe", Description: "probe", InputSchema: json.RawMessage(schemaEmpty), ReadOnly: true, MinRole: auth.RoleViewer}
		change(&probe)
		return []entry{{tool: probe}}
	})
	New(Deps{})
	return nil
}

func TestEveryToolHintFollowsWhatItDoes(t *testing.T) {
	t.Parallel()
	reads := []string{"aggregate", "backtest", "call", "compare", "describe", "diff", "draft", "find", "get", "lint", "list", "log", "logs", "measure", "note", "preview", "query", "read", "recheck", "sample", "search", "show", "trace"}
	writes := []string{"add", "apply", "archive", "claim", "conclude", "continue", "create", "duplicate", "finish", "import", "keep", "make", "move", "open", "pause", "pin", "post", "publish", "react", "release", "reopen", "reply", "report", "request", "rerun", "resolve", "resume", "retry", "run", "save", "share", "start", "unpin", "unreact"}
	overwrites := []string{"arrange", "cancel", "clear", "discard", "edit", "merge", "rename", "restore", "set", "update"}
	deletes := regexp.MustCompile(`(^|_)(delete|remove|drop|purge|destroy|revoke|erase)(_|$)`)

	var destructive []string
	for _, tl := range registry(true).List() {
		verb, _, _ := strings.Cut(tl.Name, "_")
		switch {
		case deletes.MatchString(tl.Name):
			t.Errorf("%s deletes, and no tool may", tl.Name)
		case slices.Contains(reads, verb):
			if !tl.ReadOnly || tl.Destructive {
				t.Errorf("%s reads but ReadOnly=%v Destructive=%v", tl.Name, tl.ReadOnly, tl.Destructive)
			}
		case slices.Contains(writes, verb):
			if tl.ReadOnly || tl.Destructive {
				t.Errorf("%s adds without overwriting but ReadOnly=%v Destructive=%v", tl.Name, tl.ReadOnly, tl.Destructive)
			}
		case slices.Contains(overwrites, verb):
			if tl.ReadOnly || !tl.Destructive {
				t.Errorf("%s overwrites or discards saved work but ReadOnly=%v Destructive=%v", tl.Name, tl.ReadOnly, tl.Destructive)
			}
		default:
			t.Errorf("%s starts with %q, a verb this test does not know; classify it", tl.Name, verb)
		}
		if tl.Destructive != destructiveTools[tl.Name] {
			t.Errorf("%s Destructive = %v, destructiveTools says %v", tl.Name, tl.Destructive, destructiveTools[tl.Name])
		}
		if tl.Destructive {
			destructive = append(destructive, tl.Name)
		}
	}
	if got := slices.Sorted(maps.Keys(destructiveTools)); !slices.Equal(got, destructive) {
		t.Errorf("destructiveTools = %v, registered destructive tools = %v", got, destructive)
	}
	doc := readDoc(t, "docs/use/mcp.md")
	line := regexp.MustCompile(`(?m)^Those tools are (.+)\.$`).FindStringSubmatch(doc)
	if line == nil || !slices.Equal(backticked(line[1]), destructive) {
		t.Errorf("docs/use/mcp.md names destructive tools %v, want %v", line, destructive)
	}
}

func TestToolsOfferedInInvestigationsAndChatQuestionsOnly(t *testing.T) {
	t.Parallel()
	if got := slices.Sorted(maps.Keys(contextReads)); !slices.Equal(got, []string{"call_mcp_tool", "find_mcp_tools", "list_mcp_sources"}) {
		t.Errorf("contextReads = %v", got)
	}
	r := registry(true)
	if got := toolNames(r.List(), func(t Tool) bool { return t.AlsoInChats }); !slices.Equal(got, slices.Sorted(maps.Keys(contextReads))) {
		t.Errorf("tools offered in chats besides their mode = %v", got)
	}
	for name := range contextReads {
		tl := toolByName(t, r, name)
		for _, run := range runShapes() {
			want := run.Mode == ModeInvestigate || run.Chat()
			if got := tl.OfferedInRun(run); got != want {
				t.Errorf("%s offered in %+v = %v, want %v", name, run, got, want)
			}
		}
	}
	res, ok := offered(toolByName(t, r, nameListMCPSources), Run{Mode: ModeCreate}, true)
	if ok || !strings.Contains(res.Content.(errorBody).Message, "works only in an investigation or a chat question") {
		t.Errorf("list_mcp_sources in a build = %+v", res)
	}
}

func TestATaskTypeNeverWidensWhatItsModeOffers(t *testing.T) {
	t.Parallel()
	r := registry(true)
	for _, task := range append([]route.Task{route.Full}, route.Tasks...) {
		for _, shape := range runShapes() {
			for _, all := range []bool{false, true} {
				run := shape
				run.Task, run.AllTools = task, all
				for _, tl := range r.List() {
					if tl.OfferedInRun(run) && !tl.OfferedInMode(run) {
						t.Errorf("%s task widens %+v with %s", task.Name(), run, tl.Name)
					}
					if run.Mode != ModeInvestigate && tl.OfferedInRun(run) != tl.OfferedInMode(run) {
						t.Errorf("%s task narrows a %s run by %s", task.Name(), run.Mode, tl.Name)
					}
				}
			}
		}
	}
}

type taskToolsCase struct {
	Task    string `json:"task"`
	Subject struct {
		Dashboard   bool `json:"dashboard"`
		Observation bool `json:"observation"`
	} `json:"subject"`
	Want []string `json:"want"`
}

type taskToolsDoc struct {
	All   []string        `json:"all"`
	Cases []taskToolsCase `json:"cases"`
}

func TestEachTaskTypeOffersItsOwnTools(t *testing.T) {
	r := registry(true)
	doc := taskToolsDoc{All: toolNames(r.List(), func(t Tool) bool { return t.OfferedInMode(Run{Mode: ModeInvestigate}) })}
	for _, task := range append([]route.Task{route.Full}, route.Tasks...) {
		for _, subject := range []bool{false, true} {
			run := Run{Mode: ModeInvestigate, Task: task}
			c := taskToolsCase{Task: string(task)}
			if subject {
				run.DashboardID, run.Observations = "d", []string{"o"}
				c.Subject.Dashboard, c.Subject.Observation = true, true
			}
			c.Want = toolNames(r.List(), func(t Tool) bool { return t.OfferedInRun(run) })
			for _, own := range append(slices.Clone(taskTools[task]), subjectTools(run)...) {
				if !slices.Contains(c.Want, own) {
					t.Errorf("the %s task does not offer its own %s", task.Name(), own)
				}
			}
			if (task != route.Full) != slices.Contains(c.Want, nameListMoreTools) {
				t.Errorf("the %s task offers list_more_tools = %v", task.Name(), !slices.Contains(c.Want, nameListMoreTools))
			}
			doc.Cases = append(doc.Cases, c)
		}
	}
	got, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *update {
		if err := os.WriteFile(taskToolsFile, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(taskToolsFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s is stale; run go test -run TestEachTaskTypeOffersItsOwnTools -update", taskToolsFile)
	}
}

func TestTheLedgerToolIsRegisteredOnlyWhenTheLoopIsOn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		env  map[string]string
		want bool
	}{
		{map[string]string{}, true},
		{map[string]string{"SLASHOBSERVE_AGENT_INVESTIGATION_LOOP": "true"}, true},
		{map[string]string{"SLASHOBSERVE_AGENT_INVESTIGATION_LOOP": "false"}, false},
	} {
		cfg, _ := config.Load(func(k string) (string, bool) { v, ok := tc.env[k]; return v, ok })
		r := New(Deps{LedgerTool: cfg.Agent.InvestigationLoop})
		has := slices.Contains(toolNames(r.List(), func(Tool) bool { return true }), nameNoteHypotheses)
		if has != tc.want {
			t.Errorf("with %v the registry has note_hypotheses = %v", tc.env, has)
		}
		if !has {
			continue
		}
		tl := toolByName(t, r, nameNoteHypotheses)
		if !tl.AgentOnly || !tl.ReadOnly || tl.OnlyIn != ModeInvestigate || Phase(nameNoteHypotheses) != PhaseLedger {
			t.Errorf("note_hypotheses = %+v, phase %s", tl, Phase(nameNoteHypotheses))
		}
		for _, run := range runShapes() {
			if tl.OfferedInRun(run) != (run.Mode == ModeInvestigate) {
				t.Errorf("note_hypotheses offered in %+v = %v", run, tl.OfferedInRun(run))
			}
		}
	}
}

func TestEveryWriteARunCanCallNamesItsTarget(t *testing.T) {
	t.Parallel()
	var writes []string
	for _, tl := range registry(true).List() {
		if !tl.MCPOnly && phaseOf(tl) == PhaseWrite {
			writes = append(writes, tl.Name)
			if _, ok := writeTargets[tl.Name]; !ok {
				t.Errorf("%s is offered in runs but declares no write target", tl.Name)
			}
		}
	}
	if got := slices.Sorted(maps.Keys(writeTargets)); !slices.Equal(got, writes) {
		t.Errorf("writeTargets = %v, run writes = %v", got, writes)
	}
	for name := range webActions {
		if _, ok := writeTargets[name]; !ok {
			t.Errorf("webActions names %s, which is not a run write", name)
		}
	}
	for name := range personStateWrites {
		if _, ok := writeTargets[name]; !ok {
			t.Errorf("personStateWrites names %s, which is not a run write", name)
		}
	}
}
