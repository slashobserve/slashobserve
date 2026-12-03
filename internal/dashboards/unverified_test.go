package dashboards

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/queryproxy"
	"github.com/slashobserve/slashobserve/pkg/spec"
)

type testPanel struct {
	id, title, datasource, query string
	extraQuery                   string
	panelInterval                string
	queryInterval                string
	panelType                    string
	extraFields                  string
	x                            int
}

func testDashboard(t *testing.T, variables string, panels ...testPanel) *spec.Dashboard {
	t.Helper()
	var items []string
	for i, p := range panels {
		queries := fmt.Sprintf(`{"query":%q}`, p.query)
		if p.queryInterval != "" {
			queries = fmt.Sprintf(`{"query":%q,"interval":%q}`, p.query, p.queryInterval)
		}
		panelInterval := ""
		if p.panelInterval != "" {
			panelInterval = fmt.Sprintf(`,"interval":%q`, p.panelInterval)
		}
		if p.extraQuery != "" {
			queries += fmt.Sprintf(`,{"query":%q}`, p.extraQuery)
		}
		panelType := cmp.Or(p.panelType, "stat")
		extra := ""
		if p.extraFields != "" {
			extra = "," + p.extraFields
		}
		items = append(items, fmt.Sprintf(`{"id":%q,"type":%q,"title":%q,"gridPos":{"x":%d,"y":0,"w":6,"h":4},"datasource":%q%s%s,"queries":[%s]}`, p.id, panelType, p.title, i*6+p.x, p.datasource, panelInterval, extra, queries))
	}
	raw := fmt.Sprintf(`{"specVersion":"0","title":"t","time":{"from":"now-15m","to":"now"},"variables":[%s],"panels":[%s]}`, variables, strings.Join(items, ","))
	d, err := spec.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse test dashboard: %v", err)
	}
	return d
}

func issueAt(path string) spec.Issue {
	return spec.Issue{Path: path, Code: queryproxy.CodeQueryEmpty, Message: "empty"}
}

func panelIDs(u Unverified) []string {
	var ids []string
	for _, p := range u.Panels {
		ids = append(ids, p.PanelID)
	}
	return ids
}

func TestUnverifiedOfAttributesIssuesToTheLongestPointer(t *testing.T) {
	d := testDashboard(t, `{"name":"a","type":"custom","options":["x"]},{"name":"b","type":"custom","options":["y"]}`,
		testPanel{id: "p1", title: "One", datasource: "prom", query: "up"},
		testPanel{id: "p2", title: "Two", datasource: "prom", query: "up"},
	)
	row := spec.Dashboard{Panels: []spec.Panel{{ID: "r", Panels: []spec.Panel{{ID: "c"}}}, {ID: "z"}}}
	got, rest := UnverifiedOf(&row, []spec.Issue{issueAt("/panels/0/panels/0/queries/0/query"), issueAt("/panels/0/title"), issueAt("/time")})
	if ids := panelIDs(got); len(ids) != 2 || ids[0] != "r" || ids[1] != "c" {
		t.Fatalf("row child and row issues: panels %v", ids)
	}
	if len(rest) != 1 || rest[0].Path != "/time" {
		t.Fatalf("unattributed issues %v, want only /time", rest)
	}

	got, rest = UnverifiedOf(d, []spec.Issue{issueAt("/variables/1"), issueAt("/variables/1/query"), issueAt("/variables/12"), issueAt("/panels/1/queries"), issueAt("/panels/10/queries")})
	if len(got.Variables) != 1 || got.Variables[0].Name != "b" || len(got.Variables[0].Issues) != 2 {
		t.Fatalf("variables %+v, want variable b with 2 issues", got.Variables)
	}
	if ids := panelIDs(got); len(ids) != 1 || ids[0] != "p2" {
		t.Fatalf("panels %v, want [p2]", ids)
	}
	if len(rest) != 2 || rest[0].Path != "/variables/12" || rest[1].Path != "/panels/10/queries" {
		t.Fatalf("unattributed %v, want /variables/12 and /panels/10/queries in input order", rest)
	}
}

func TestCarryUnverifiedKeepsUnchangedFailingPanels(t *testing.T) {
	base := testDashboard(t, ``, testPanel{id: "up", title: "Up", datasource: "prom", query: "sum(up)"}, testPanel{id: "missing", title: "Missing", datasource: "prom", query: "sum(nope)", x: 6})
	prev := Unverified{Panels: []UnverifiedPanel{{PanelID: "missing", Issues: []spec.Issue{issueAt("/panels/1/queries")}}}}
	fails := []spec.Issue{issueAt("/panels/1/queries")}

	moved := testDashboard(t, ``, testPanel{id: "up", title: "Renamed", datasource: "prom", query: "sum(up)"}, testPanel{id: "missing", title: "Missing again", datasource: "prom", query: "sum(nope)", x: 9})
	carried, blocking := CarryUnverified(base, prev, moved, fails)
	if len(blocking) != 0 || len(carried.Panels) != 1 || carried.Panels[0].PanelID != "missing" {
		t.Fatalf("moved and retitled: carried %+v blocking %v, want missing carried", carried, blocking)
	}

	reordered := testDashboard(t, ``, testPanel{id: "missing", title: "Missing", datasource: "prom", query: "sum(nope)"}, testPanel{id: "up", title: "Up", datasource: "prom", query: "sum(up)", x: 6})
	carried, blocking = CarryUnverified(base, prev, reordered, []spec.Issue{issueAt("/panels/0/queries")})
	if len(blocking) != 0 || len(carried.Panels) != 1 || carried.Panels[0].Issues[0].Path != "/panels/0/queries" {
		t.Fatalf("reordered panels: carried %+v blocking %v, want the new path carried", carried, blocking)
	}

	_, blocking = CarryUnverified(base, Unverified{}, base, fails)
	if len(blocking) != 1 {
		t.Fatalf("empty previous list: blocking %v, want the strict rule", blocking)
	}
	_, blocking = CarryUnverified(nil, prev, base, fails)
	if len(blocking) != 1 {
		t.Fatalf("no previous spec: blocking %v, want the strict rule", blocking)
	}
}

func TestCarryUnverifiedBlocksChangedQueries(t *testing.T) {
	base := testDashboard(t, ``, testPanel{id: "m", title: "M", datasource: "prom", query: "sum(nope)", extraQuery: "sum(other)"})
	prev := Unverified{Panels: []UnverifiedPanel{{PanelID: "m", Issues: []spec.Issue{issueAt("/panels/0/queries")}}}}
	fails := []spec.Issue{issueAt("/panels/0/queries/0/query")}

	changes := map[string]*spec.Dashboard{
		"query text":   testDashboard(t, ``, testPanel{id: "m", title: "M", datasource: "prom", query: "sum(nope2)", extraQuery: "sum(other)"}),
		"datasource":   testDashboard(t, ``, testPanel{id: "m", title: "M", datasource: "ch", query: "sum(nope)", extraQuery: "sum(other)"}),
		"query count":  testDashboard(t, ``, testPanel{id: "m", title: "M", datasource: "prom", query: "sum(nope)"}),
		"query order":  testDashboard(t, ``, testPanel{id: "m", title: "M", datasource: "prom", query: "sum(other)", extraQuery: "sum(nope)"}),
		"new panel id": testDashboard(t, ``, testPanel{id: "n", title: "M", datasource: "prom", query: "sum(nope)", extraQuery: "sum(other)"}),
	}
	for name, next := range changes {
		carried, blocking := CarryUnverified(base, prev, next, fails)
		if len(blocking) != 1 || !carried.Empty() {
			t.Errorf("%s: carried %+v blocking %v, want the issue blocking", name, carried, blocking)
		}
	}

	moved := base.Panels[0]
	moved.Datasource = ""
	moved.Queries = append([]spec.Query(nil), moved.Queries...)
	moved.Queries[0].Datasource = "prom"
	moved.Queries[1].Datasource = "prom"
	next := *base
	next.Panels = []spec.Panel{moved}
	if carried, blocking := CarryUnverified(base, prev, &next, fails); len(blocking) != 0 || len(carried.Panels) != 1 {
		t.Errorf("datasource moved onto the queries: carried %+v blocking %v, want carried", carried, blocking)
	}
}

func TestCarryUnverifiedDropsPanelsThatPassOrVanish(t *testing.T) {
	base := testDashboard(t, ``, testPanel{id: "m", title: "M", datasource: "prom", query: "sum(nope)"})
	prev := Unverified{Panels: []UnverifiedPanel{{PanelID: "m", Issues: []spec.Issue{issueAt("/panels/0/queries")}}}}
	if carried, blocking := CarryUnverified(base, prev, base, nil); !carried.Empty() || blocking != nil {
		t.Fatalf("panel that now passes: carried %+v blocking %v, want nothing", carried, blocking)
	}
	if carried, blocking := CarryUnverified(base, prev, testDashboard(t, ``, testPanel{id: "other", title: "O", datasource: "prom", query: "up"}), nil); !carried.Empty() || blocking != nil {
		t.Fatalf("removed panel: carried %+v blocking %v, want nothing", carried, blocking)
	}
}

func TestCarryUnverifiedTreatsUnattributedIssuesAsBlocking(t *testing.T) {
	base := testDashboard(t, ``, testPanel{id: "m", title: "M", datasource: "prom", query: "sum(nope)"})
	prev := Unverified{Panels: []UnverifiedPanel{{PanelID: "m", Issues: []spec.Issue{issueAt("/panels/0/queries")}}}}
	carried, blocking := CarryUnverified(base, prev, base, []spec.Issue{issueAt("/time"), issueAt("/panels/0/queries")})
	if len(blocking) != 1 || blocking[0].Path != "/time" || len(carried.Panels) != 1 {
		t.Fatalf("carried %+v blocking %v, want /time blocking and the panel carried", carried, blocking)
	}
}

func TestCarryUnverifiedFollowsVariablesAPanelReaches(t *testing.T) {
	const inst = `{"name":"inst","type":"query","datasource":"prom","query":"label_values(nope, instance)"}`
	panel := testPanel{id: "by", title: "By", datasource: "prom", query: `sum(up{instance=~"$inst"})`}
	base := testDashboard(t, inst, panel)
	prev := Unverified{
		Panels:    []UnverifiedPanel{{PanelID: "by", Issues: []spec.Issue{issueAt("/panels/0/queries/0/query")}}},
		Variables: []UnverifiedVariable{{Name: "inst", Issues: []spec.Issue{issueAt("/variables/0")}}},
	}
	fails := []spec.Issue{issueAt("/panels/0/queries/0/query"), issueAt("/variables/0")}

	if carried, blocking := CarryUnverified(base, prev, base, fails); len(blocking) != 0 || len(carried.Panels) != 1 || len(carried.Variables) != 1 {
		t.Fatalf("unchanged: carried %+v blocking %v, want both carried", carried, blocking)
	}

	edited := testDashboard(t, `{"name":"inst","type":"query","datasource":"prom","query":"label_values(other, instance)"}`, panel)
	carried, blocking := CarryUnverified(base, prev, edited, fails)
	if len(blocking) != 2 || !carried.Empty() {
		t.Fatalf("edited variable: carried %+v blocking %v, want the variable and the panel that reads it blocking", carried, blocking)
	}

	dropped := *base
	dropped.Variables = nil
	if _, blocking := CarryUnverified(base, prev, &dropped, []spec.Issue{issueAt("/panels/0/queries/0/query")}); len(blocking) != 1 {
		t.Fatalf("variable no longer declared: blocking %v, want the panel blocking", blocking)
	}
}

func TestCarryUnverifiedFollowsTheIntervalVariableAMinStepNames(t *testing.T) {
	const resolution = `{"name":"iv","type":"interval","options":["30s","1m"]}`
	const changed = `{"name":"iv","type":"interval","options":["30s","5m"]}`
	cases := []struct {
		name  string
		panel testPanel
	}{
		{"panel interval", testPanel{id: "p", title: "P", datasource: "prom", query: "up", panelInterval: "${iv}"}},
		{"query interval", testPanel{id: "p", title: "P", datasource: "prom", query: "up", queryInterval: "${iv}"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := testDashboard(t, resolution, tc.panel)
			prev := Unverified{Panels: []UnverifiedPanel{{PanelID: "p", Issues: []spec.Issue{issueAt("/panels/0/queries/0/query")}}}}
			fails := []spec.Issue{issueAt("/panels/0/queries/0/query")}

			if carried, blocking := CarryUnverified(base, prev, base, fails); len(blocking) != 0 || len(carried.Panels) != 1 {
				t.Fatalf("unchanged variable: carried %+v blocking %v, want the panel carried", carried, blocking)
			}
			edited := testDashboard(t, changed, tc.panel)
			if carried, blocking := CarryUnverified(base, prev, edited, fails); len(blocking) != 1 || !carried.Empty() {
				t.Fatalf("edited variable: carried %+v blocking %v, want the panel blocking", carried, blocking)
			}
		})
	}
}

func TestCarryUnverifiedFollowsVariableQueriesAndSurvivesCycles(t *testing.T) {
	chain := func(leaf string) string {
		return `{"name":"b","type":"query","datasource":"prom","query":"label_values(up, ` + leaf + `)"},` +
			`{"name":"a","type":"query","datasource":"prom","query":"label_values(up{x=\"$b\"}, i)"}`
	}
	panel := testPanel{id: "p", title: "P", datasource: "prom", query: `sum(up{i="$a"})`}
	base := testDashboard(t, chain("j"), panel)
	prev := Unverified{Panels: []UnverifiedPanel{{PanelID: "p", Issues: []spec.Issue{issueAt("/panels/0/queries")}}}}
	fails := []spec.Issue{issueAt("/panels/0/queries")}

	if carried, blocking := CarryUnverified(base, prev, base, fails); len(blocking) != 0 || len(carried.Panels) != 1 {
		t.Fatalf("unchanged chain: carried %+v blocking %v", carried, blocking)
	}
	if _, blocking := CarryUnverified(base, prev, testDashboard(t, chain("k"), panel), fails); len(blocking) != 1 {
		t.Fatalf("variable two hops away changed: blocking %v, want the panel blocking", blocking)
	}

	cyclic := *base
	cyclic.Variables = []spec.Variable{
		{Name: "a", Type: spec.QueryVariable, Datasource: "prom", Query: "label_values(up{x=\"$b\"}, i)"},
		{Name: "b", Type: spec.QueryVariable, Datasource: "prom", Query: "label_values(up{y=\"$a\"}, j)"},
	}
	if carried, blocking := CarryUnverified(&cyclic, prev, &cyclic, fails); len(blocking) != 0 || len(carried.Panels) != 1 {
		t.Fatalf("cyclic variables: carried %+v blocking %v, want carried without looping", carried, blocking)
	}
}

func TestCarryUnverifiedCountsAdhocVariablesOnTheQueryDatasource(t *testing.T) {
	adhoc := func(datasource string) string {
		return `{"name":"filters","type":"adhoc","datasource":"` + datasource + `"}`
	}
	panel := testPanel{id: "p", title: "P", datasource: "prom", query: "sum(nope)"}
	base := testDashboard(t, adhoc("prom"), panel)
	prev := Unverified{Panels: []UnverifiedPanel{{PanelID: "p", Issues: []spec.Issue{issueAt("/panels/0/queries")}}}}
	fails := []spec.Issue{issueAt("/panels/0/queries")}

	if _, blocking := CarryUnverified(base, prev, testDashboard(t, ``, panel), fails); len(blocking) != 1 {
		t.Fatalf("adhoc variable on the datasource removed: blocking %v, want the panel blocking", blocking)
	}
	if carried, blocking := CarryUnverified(base, prev, testDashboard(t, adhoc("prom")+`,{"name":"other","type":"adhoc","datasource":"ch"}`, panel), fails); len(blocking) != 0 || len(carried.Panels) != 1 {
		t.Fatalf("adhoc variable on another datasource added: carried %+v blocking %v, want carried", carried, blocking)
	}
}

func TestCarryUnverifiedFollowsTheDatasourceVariableAPanelReferences(t *testing.T) {
	ds := func(extra string) string {
		return `{"name":"ds","type":"datasource","datasourceType":"prometheus","default":"prom"` + extra + `}`
	}
	panel := testPanel{id: "p", title: "P", datasource: "${ds}", query: "sum(nope)"}
	base := testDashboard(t, ds(``), panel)
	prev := Unverified{Panels: []UnverifiedPanel{{PanelID: "p", Issues: []spec.Issue{issueAt("/panels/0/queries")}}}}
	fails := []spec.Issue{issueAt("/panels/0/queries")}

	if carried, blocking := CarryUnverified(base, prev, base, fails); len(blocking) != 0 || len(carried.Panels) != 1 {
		t.Fatalf("unchanged datasource variable: carried %+v blocking %v, want carried", carried, blocking)
	}
	for name, changed := range map[string]string{
		"default": `{"name":"ds","type":"datasource","datasourceType":"prometheus","default":"prom2"}`,
		"regex":   ds(`,"regex":"/^prom/"`),
	} {
		if carried, blocking := CarryUnverified(base, prev, testDashboard(t, changed, panel), fails); len(blocking) != 1 || !carried.Empty() {
			t.Fatalf("changed %s: carried %+v blocking %v, want the panel blocking", name, carried, blocking)
		}
	}
	if _, blocking := CarryUnverified(base, prev, testDashboard(t, ds(``), testPanel{id: "p", title: "P", datasource: "prom", query: "sum(nope)"}), fails); len(blocking) != 1 {
		t.Fatalf("panel moved from the variable to a uid: blocking %v, want the panel blocking", blocking)
	}
}

func TestCarryUnverifiedCountsAdhocVariablesAgainstAReferencedDatasource(t *testing.T) {
	const ds = `{"name":"ds","type":"datasource","datasourceType":"prometheus","default":"prom"}`
	adhoc := func(datasource string) string {
		return `{"name":"filters","type":"adhoc","datasource":"` + datasource + `"}`
	}
	panel := testPanel{id: "p", title: "P", datasource: "${ds}", query: "sum(nope)"}
	base := testDashboard(t, ds+`,`+adhoc("prom"), panel)
	prev := Unverified{Panels: []UnverifiedPanel{{PanelID: "p", Issues: []spec.Issue{issueAt("/panels/0/queries")}}}}
	fails := []spec.Issue{issueAt("/panels/0/queries")}

	if carried, blocking := CarryUnverified(base, prev, base, fails); len(blocking) != 0 || len(carried.Panels) != 1 {
		t.Fatalf("unchanged adhoc variable: carried %+v blocking %v, want carried", carried, blocking)
	}
	if _, blocking := CarryUnverified(base, prev, testDashboard(t, ds+`,`+adhoc("prom2"), panel), fails); len(blocking) != 1 {
		t.Fatalf("adhoc variable changed: blocking %v, want the panel blocking", blocking)
	}
}

func TestCarryUnverifiedKeepsOnlyUnchangedFailingVariables(t *testing.T) {
	const inst = `{"name":"inst","type":"query","datasource":"prom","query":"label_values(nope, instance)"}`
	base := testDashboard(t, inst, testPanel{id: "p", title: "P", datasource: "prom", query: "up"})
	prev := Unverified{Variables: []UnverifiedVariable{{Name: "inst", Issues: []spec.Issue{issueAt("/variables/0")}}}}
	fails := []spec.Issue{issueAt("/variables/0")}

	if carried, blocking := CarryUnverified(base, prev, base, fails); len(blocking) != 0 || len(carried.Variables) != 1 {
		t.Fatalf("unchanged variable: carried %+v blocking %v, want carried", carried, blocking)
	}
	changed := testDashboard(t, `{"name":"inst","type":"query","datasource":"prom","query":"label_values(nope2, instance)"}`, testPanel{id: "p", title: "P", datasource: "prom", query: "up"})
	if carried, blocking := CarryUnverified(base, prev, changed, fails); len(blocking) != 1 || !carried.Empty() {
		t.Fatalf("changed variable: carried %+v blocking %v, want blocking", carried, blocking)
	}
}

func TestUnverifiedEmptyAndLookups(t *testing.T) {
	if !(Unverified{}).Empty() {
		t.Fatal("zero value must be empty")
	}
	u := Unverified{Panels: []UnverifiedPanel{{PanelID: "a"}}, Variables: []UnverifiedVariable{{Name: "v"}}}
	if u.Empty() {
		t.Fatal("non-empty list reported empty")
	}
	if _, ok := u.Panel("a"); !ok {
		t.Fatal("panel a not found")
	}
	if _, ok := u.Panel("b"); ok {
		t.Fatal("panel b found")
	}
	if _, ok := u.Variable("v"); !ok {
		t.Fatal("variable v not found")
	}
}

func TestUnverifiedOfReplacesNULInMessages(t *testing.T) {
	d := testDashboard(t, ``, testPanel{id: "p", title: "P", datasource: "prom", query: "up"})
	got, _ := UnverifiedOf(d, []spec.Issue{{Path: "/panels/0/queries", Code: queryproxy.CodeQueryEmpty, Message: "bad a\x00b"}})
	if msg := got.Panels[0].Issues[0].Message; strings.ContainsRune(msg, 0) || !strings.Contains(msg, "a\uFFFDb") {
		t.Fatalf("message %q, want the NUL replaced", msg)
	}
}

func expressionDashboard(t *testing.T, variables, expression string) *spec.Dashboard {
	t.Helper()
	raw := fmt.Sprintf(`{"specVersion":"0","title":"t","time":{"from":"now-15m","to":"now"},"variables":[%s],"panels":[{"id":"p","type":"timeseries","title":"P","gridPos":{"x":0,"y":0,"w":6,"h":4},"datasource":"prom","queries":[{"ref":"A","query":"up","datasource":"ch","hide":true},{"ref":"B","expression":%s}]}]}`, variables, expression)
	d, err := spec.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("parse test dashboard: %v", err)
	}
	return d
}

func TestReachedByPanelLetsAnExpressionReachOnlyWhatItsInputsReach(t *testing.T) {
	const double = `{"type":"math","math":"$A * 2"}`
	adhoc := func(datasource string) string {
		return `{"name":"filters","type":"adhoc","datasource":"` + datasource + `"}`
	}
	onPanelDatasource := expressionDashboard(t, adhoc("prom"), double)
	if got, ok := reachedByPanel(onPanelDatasource, &onPanelDatasource.Panels[0]); !ok || len(got) != 0 {
		t.Fatalf("reached = %v, %v; want nothing, because the expression adds no datasource of its own", got, ok)
	}
	onInputDatasource := expressionDashboard(t, adhoc("ch"), double)
	if got, ok := reachedByPanel(onInputDatasource, &onInputDatasource.Panels[0]); !ok || len(got) != 1 {
		t.Fatalf("reached = %v, %v; want the adhoc variable on the input's datasource", got, ok)
	}
}

func TestCarryUnverifiedBlocksAChangedExpression(t *testing.T) {
	prev := Unverified{Panels: []UnverifiedPanel{{PanelID: "p", Issues: []spec.Issue{issueAt("/panels/0/queries/1/expression")}}}}
	fails := []spec.Issue{issueAt("/panels/0/queries/1/expression")}
	base := expressionDashboard(t, ``, `{"type":"math","math":"$A * 2"}`)

	if carried, blocking := CarryUnverified(base, prev, expressionDashboard(t, ``, `{"type":"math","math":"$A * 2"}`), fails); len(blocking) != 0 || len(carried.Panels) != 1 {
		t.Fatalf("unchanged expression: carried %+v blocking %v, want carried", carried, blocking)
	}
	if _, blocking := CarryUnverified(base, prev, expressionDashboard(t, ``, `{"type":"math","math":"$A * 3"}`), fails); len(blocking) != 1 {
		t.Fatalf("changed expression: blocking %v, want the panel blocking", blocking)
	}
}

func TestCarryUnverifiedCountsGroupByVariablesOnTheQueryDatasource(t *testing.T) {
	groupBy := func(datasource string) string {
		return `{"name":"by","type":"groupby","datasource":"` + datasource + `"}`
	}
	panel := testPanel{id: "p", title: "P", datasource: "prom", query: "sum(nope)"}
	base := testDashboard(t, groupBy("prom"), panel)
	prev := Unverified{Panels: []UnverifiedPanel{{PanelID: "p", Issues: []spec.Issue{issueAt("/panels/0/queries")}}}}
	fails := []spec.Issue{issueAt("/panels/0/queries")}

	if _, blocking := CarryUnverified(base, prev, testDashboard(t, ``, panel), fails); len(blocking) != 1 {
		t.Fatalf("group by variable on the datasource removed: blocking %v, want the panel blocking", blocking)
	}
	if carried, blocking := CarryUnverified(base, prev, testDashboard(t, groupBy("prom")+`,{"name":"other","type":"groupby","datasource":"prom2"}`, panel), fails); len(blocking) != 0 || len(carried.Panels) != 1 {
		t.Fatalf("group by variable on another datasource added: carried %+v blocking %v, want carried", carried, blocking)
	}
}

func TestChangedSinceListsEditedPanelsAndVariablesOnly(t *testing.T) {
	const inst = `{"name":"inst","type":"query","datasource":"prom","query":"label_values(up, instance)"}`
	const other = `{"name":"other","type":"query","datasource":"prom","query":"label_values(up, job)"}`
	panels := func(second string) []testPanel {
		return []testPanel{
			{id: "by", title: "By", datasource: "prom", query: `sum(up{instance=~"$inst"})`},
			{id: "plain", title: "Plain", datasource: "prom", query: second},
		}
	}
	prev := testDashboard(t, inst+","+other, panels("sum(up)")...)

	same, sameVars := ChangedSince(prev, testDashboard(t, inst+","+other, panels("sum(up)")...))
	if len(same) != 0 || len(sameVars) != 0 {
		t.Fatalf("identical: panels %v variables %v, want none", same, sameVars)
	}

	edited, _ := ChangedSince(prev, testDashboard(t, inst+","+other, panels("sum(up) + 1")...))
	if len(edited) != 1 || edited[0] != "plain" {
		t.Fatalf("edited panel: %v, want [plain]", edited)
	}

	const instEdited = `{"name":"inst","type":"query","datasource":"prom","query":"label_values(up, pod)"}`
	gotPanels, gotVars := ChangedSince(prev, testDashboard(t, instEdited+","+other, panels("sum(up)")...))
	if len(gotPanels) != 1 || gotPanels[0] != "by" || len(gotVars) != 1 || gotVars[0] != "inst" {
		t.Fatalf("edited variable: panels %v variables %v, want [by] and [inst]", gotPanels, gotVars)
	}

	added, _ := ChangedSince(prev, testDashboard(t, inst+","+other, append(panels("sum(up)"), testPanel{id: "new", title: "New", datasource: "prom", query: "up"})...))
	if len(added) != 1 || added[0] != "new" {
		t.Fatalf("added panel: %v, want [new]", added)
	}

	all, allVars := ChangedSince(nil, prev)
	if len(all) != 2 || len(allVars) != 2 {
		t.Fatalf("no parent: panels %v variables %v, want everything", all, allVars)
	}
}

func TestCarryUnchangedKeepsUnchangedEntriesAndFollowsTheirPointers(t *testing.T) {
	const inst = `{"name":"inst","type":"query","datasource":"prom","query":"label_values(nope, instance)"}`
	const first = `{"name":"first","type":"custom","options":["x"]}`
	prev := testDashboard(t, first+","+inst,
		testPanel{id: "a", title: "A", datasource: "prom", query: "up"},
		testPanel{id: "b", title: "B", datasource: "prom", query: "sum(nope)"},
		testPanel{id: "c", title: "C", datasource: "prom", query: "sum(nope2)"},
	)
	prevUnverified := Unverified{
		Panels: []UnverifiedPanel{
			{PanelID: "b", Issues: []spec.Issue{issueAt("/panels/1/queries/0/query")}},
			{PanelID: "c", Issues: []spec.Issue{issueAt("/panels/2/queries/0/query")}},
		},
		Variables: []UnverifiedVariable{{Name: "inst", Issues: []spec.Issue{issueAt("/variables/1")}}},
	}
	next := testDashboard(t, inst,
		testPanel{id: "c", title: "C", datasource: "prom", query: "sum(nope2)"},
		testPanel{id: "b", title: "B", datasource: "prom", query: "sum(nope)"},
	)

	carried := CarryUnchanged(prev, prevUnverified, next, nil, nil)
	if ids := panelIDs(carried); len(ids) != 2 || ids[0] != "c" || ids[1] != "b" {
		t.Fatalf("panels %v, want [c b] in the new order", ids)
	}
	if got := carried.Panels[0].Issues[0].Path; got != "/panels/0/queries/0/query" {
		t.Fatalf("c path %q, want /panels/0/queries/0/query", got)
	}
	if got := carried.Panels[1].Issues[0].Path; got != "/panels/1/queries/0/query" {
		t.Fatalf("b path %q, want /panels/1/queries/0/query", got)
	}
	if len(carried.Variables) != 1 || carried.Variables[0].Issues[0].Path != "/variables/0" {
		t.Fatalf("variables %+v, want inst re-pointed to /variables/0", carried.Variables)
	}
	if prevUnverified.Panels[0].Issues[0].Path != "/panels/1/queries/0/query" {
		t.Fatal("the previous list was mutated")
	}

	narrowed := CarryUnchanged(prev, prevUnverified, next, []string{"b"}, []string{"inst"})
	if ids := panelIDs(narrowed); len(ids) != 1 || ids[0] != "c" || len(narrowed.Variables) != 0 {
		t.Fatalf("changed lists: panels %v variables %v, want only c", ids, narrowed.Variables)
	}

	gone := CarryUnchanged(prev, prevUnverified, testDashboard(t, ``, testPanel{id: "a", title: "A", datasource: "prom", query: "up"}), nil, nil)
	if !gone.Empty() {
		t.Fatalf("removed entries: %+v, want nothing", gone)
	}
	if !CarryUnchanged(nil, prevUnverified, next, nil, nil).Empty() {
		t.Fatal("no previous spec must carry nothing")
	}
}

func TestCarryUnchangedRepointsOnlyIssuesInsideTheEntry(t *testing.T) {
	prev := testDashboard(t, ``, testPanel{id: "a", title: "A", datasource: "prom", query: "up"}, testPanel{id: "b", title: "B", datasource: "prom", query: "sum(nope)"})
	next := testDashboard(t, ``, testPanel{id: "b", title: "B", datasource: "prom", query: "sum(nope)"})
	prevUnverified := Unverified{Panels: []UnverifiedPanel{{PanelID: "b", Issues: []spec.Issue{issueAt("/panels/1/queries/0/source/panel"), issueAt("/panels/10/queries")}}}}

	carried := CarryUnchanged(prev, prevUnverified, next, nil, nil)
	got := carried.Panels[0].Issues
	if got[0].Path != "/panels/0/queries/0/source/panel" || got[1].Path != "/panels/10/queries" {
		t.Fatalf("paths %q and %q, want the first moved and the second untouched", got[0].Path, got[1].Path)
	}
}

func TestChangedSinceCountsEveryPanelFieldTheCheckReads(t *testing.T) {
	base := testPanel{id: "p", title: "P", datasource: "prom", query: "up", extraFields: `"timeFrom":"now-1h","timeShift":"1h","maxDataPoints":100`, panelInterval: "1m"}
	cases := []struct {
		name  string
		edit  func(testPanel) testPanel
		moved bool
	}{
		{"timeFrom", func(p testPanel) testPanel {
			p.extraFields = `"timeFrom":"now-5m","timeShift":"1h","maxDataPoints":100`
			return p
		}, true},
		{"timeFrom added", func(p testPanel) testPanel {
			p.extraFields = `"timeShift":"1h","maxDataPoints":100`
			return p
		}, true},
		{"timeShift", func(p testPanel) testPanel {
			p.extraFields = `"timeFrom":"now-1h","timeShift":"2h","maxDataPoints":100`
			return p
		}, true},
		{"maxDataPoints", func(p testPanel) testPanel {
			p.extraFields = `"timeFrom":"now-1h","timeShift":"1h","maxDataPoints":50`
			return p
		}, true},
		{"type", func(p testPanel) testPanel {
			p.panelType = "alertlist"
			return p
		}, true},
		{"interval", func(p testPanel) testPanel {
			p.panelInterval = "5m"
			return p
		}, true},
		{"title", func(p testPanel) testPanel {
			p.title = "Renamed"
			return p
		}, false},
		{"gridPos", func(p testPanel) testPanel {
			p.x = 3
			return p
		}, false},
	}
	prev := testDashboard(t, "", base)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			next := testDashboard(t, "", tc.edit(base))
			changed, _ := ChangedSince(prev, next)
			if got := len(changed) == 1 && changed[0] == "p"; got != tc.moved {
				t.Fatalf("changed panels %v, want panel changed = %v", changed, tc.moved)
			}
			carried, blocking := CarryUnverified(prev, Unverified{Panels: []UnverifiedPanel{{PanelID: "p"}}}, next, []spec.Issue{issueAt("/panels/0/queries")})
			if kept := len(carried.Panels) == 1 && len(blocking) == 0; kept == tc.moved {
				t.Fatalf("carried %+v blocking %v, want carried = %v", carried, blocking, !tc.moved)
			}
			carriedAll := CarryUnchanged(prev, Unverified{Panels: []UnverifiedPanel{{PanelID: "p", Issues: []spec.Issue{issueAt("/panels/0/queries")}}}}, next, changed, nil)
			if kept := len(carriedAll.Panels) == 1; kept == tc.moved {
				t.Fatalf("CarryUnchanged kept = %v, want %v", kept, !tc.moved)
			}
		})
	}
}

func TestChangedSinceCountsAnEditToTheReusedSourcePanel(t *testing.T) {
	const reuse = `"queries":[{"source":{"panel":"src"}}]`
	build := func(sourceFields string) *spec.Dashboard {
		raw := fmt.Sprintf(`{"specVersion":"0","title":"t","time":{"from":"now-15m","to":"now"},"panels":[`+
			`{"id":"src","type":"stat","title":"Src","gridPos":{"x":0,"y":0,"w":6,"h":4},"datasource":"prom"%s,"queries":[{"query":"up"}]},`+
			`{"id":"view","type":"stat","title":"View","gridPos":{"x":6,"y":0,"w":6,"h":4},%s}]}`, sourceFields, reuse)
		d, err := spec.Parse([]byte(raw))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		return d
	}
	prev := build("")
	for _, edit := range []string{`,"timeFrom":"now-5m"`, `,"timeShift":"1h"`, `,"maxDataPoints":10`, `,"interval":"5m"`} {
		changed, _ := ChangedSince(prev, build(edit))
		if !slices.Contains(changed, "view") || !slices.Contains(changed, "src") {
			t.Fatalf("source edit %s: changed %v, want src and view", edit, changed)
		}
	}
	if changed, _ := ChangedSince(prev, build("")); len(changed) != 0 {
		t.Fatalf("identical: changed %v, want none", changed)
	}
}

func TestShownHidesOnlyAcceptedEmptyPanelsOfAProvisionedDashboard(t *testing.T) {
	empty := []spec.Issue{{Path: "/panels/0/queries", Code: queryproxy.CodeQueryEmpty}}
	failing := []spec.Issue{{Path: "/panels/1/queries", Code: "query_failed"}}
	mixed := append(slices.Clone(empty), failing...)
	u := Unverified{
		Panels:    []UnverifiedPanel{{PanelID: "quiet", Issues: empty}, {PanelID: "broken", Issues: failing}, {PanelID: "both", Issues: mixed}},
		Variables: []UnverifiedVariable{{Name: "quiet", Issues: empty}, {Name: "broken", Issues: failing}},
	}

	shown := u.Shown(true)
	if ids := panelIDs(shown); !slices.Equal(ids, []string{"broken", "both"}) {
		t.Errorf("panels shown for a provisioned dashboard: %v, want broken and both", ids)
	}
	if len(shown.Variables) != 1 || shown.Variables[0].Name != "broken" {
		t.Errorf("variables shown for a provisioned dashboard: %+v, want broken", shown.Variables)
	}
	if got := u.Shown(false); len(got.Panels) != 3 || len(got.Variables) != 2 {
		t.Errorf("an ordinary dashboard shows %+v, want everything", got)
	}
	if len(u.Panels) != 3 {
		t.Error("Shown changed the stored list")
	}
}

func TestCheckOfCountsTheChangedPanelsAndThoseThatReturnedData(t *testing.T) {
	base := testDashboard(t, ``, testPanel{id: "up", title: "Up", datasource: "prom", query: "sum(up)"}, testPanel{id: "missing", title: "Missing", datasource: "prom", query: "sum(nope)", x: 6})
	next := testDashboard(t, ``,
		testPanel{id: "up", title: "Up", datasource: "prom", query: "sum(up) by (job)"},
		testPanel{id: "missing", title: "Missing", datasource: "prom", query: "sum(nope)", x: 6},
		testPanel{id: "empty", title: "Empty", datasource: "prom", query: "sum(none)", x: -6})
	unverified := Unverified{Panels: []UnverifiedPanel{
		{PanelID: "missing", Reason: ReasonCarried},
		{PanelID: "empty", Reason: ReasonEmpty},
	}}

	if got := CheckOf(base, next, unverified); got != (QueryCheck{Checked: 2, WithData: 1}) {
		t.Fatalf("CheckOf = %+v, want the changed and the added panel checked and only the changed one with data", got)
	}
	if got := CheckOf(base, base, unverified); got != (QueryCheck{}) {
		t.Fatalf("CheckOf an unchanged spec = %+v, want nothing checked", got)
	}
	if got := CheckOf(nil, base, Unverified{}); got != (QueryCheck{Checked: 2, WithData: 2}) {
		t.Fatalf("CheckOf with no parent = %+v, want every panel", got)
	}
}
