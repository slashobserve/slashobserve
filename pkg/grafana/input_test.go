package grafana

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/pkg/spec"
)

func TestConvertRefusesInputThatIsNotADashboard(t *testing.T) {
	t.Parallel()
	tooMany := `{"panels":` + repeatJSON(`{"type":"text","gridPos":{"x":0,"y":0,"w":1,"h":1}}`, spec.MaxPanels+1) + `}`
	cases := []struct {
		name, raw string
		code      string
		message   string
	}{
		{"invalid UTF-8", "{\"title\":\"\xff\"}", "invalid_json", "the input is not valid UTF-8"},
		{"empty input", "  ", "invalid_json", "the input is empty"},
		{"cut-off JSON", "{\n  \"panels\": [", "invalid_json", "This is not valid JSON: the file ends early, at line 2, column 14. It may be cut off."},
		{"a syntax error", "{\n  \"panels\": é}", "invalid_json", "This is not valid JSON: unexpected text at line 2, column 13."},
		{"a wrong value type", `{"a":tru}`, "invalid_json", "This is not valid JSON: unexpected text at line 1, column 9."},
		{"data after the value", `{} {}`, "invalid_json", "the input has data after the JSON value"},
		{"not an object", `[1]`, "invalid_json", "the input must be one JSON object"},
		{"a v2 dashboard by API version", `{"apiVersion":"dashboard.grafana.app/v2","panels":[]}`, "unsupported_format", "Grafana v2 dashboards are not supported yet; export the classic JSON model"},
		{"a v2 dashboard by elements", `{"dashboard":{"spec":{"elements":{}}}}`, "unsupported_format", "Grafana v2 dashboards are not supported yet; export the classic JSON model"},
		{"no panels or rows", `{"title":"x"}`, "not_a_dashboard", "the JSON is not a Grafana dashboard: it has no panels or rows"},
		{"no panels at all", `{"panels":[1]}`, "not_a_dashboard", "the dashboard has no panels"},
		{"too many panels", tooMany, "too_many_panels", fmt.Sprintf("the dashboard has %d panels including rows; a SlashObserve dashboard holds at most %d", spec.MaxPanels+1, spec.MaxPanels)},
		{"an unknown mapping key", "", "invalid_mapping", `this dashboard does not use datasource "nope"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			raw, opts := []byte(c.raw), Options{Datasources: testDatasources}
			if c.raw == "" {
				raw, opts.Mapping = panelWith(t, `{}`), map[string]string{"nope": "prom"}
			}
			_, err := Convert(raw, opts)
			var ie *InputError
			if !errors.As(err, &ie) {
				t.Fatalf("got %v, want an InputError", err)
			}
			if string(ie.Code) != c.code || ie.Message != c.message || ie.Error() != c.message {
				t.Errorf("got %s %q, want %s %q", ie.Code, ie.Message, c.code, c.message)
			}
		})
	}
}

func TestConvertReadsTheFormatAndFolder(t *testing.T) {
	t.Parallel()
	dash := string(panelWith(t, `{}`))
	cases := []struct {
		name, raw, format, folder string
	}{
		{"classic", dash, "classic", ""},
		{"export", strings.Replace(dash, "{", `{"__inputs":[],`, 1), "export", ""},
		{"API with a folder", `{"meta":{"folderTitle":"  Team  "},"dashboard":` + dash + `}`, "api", "Team"},
		{"API with a control character in the folder", `{"meta":{"folderTitle":"a\u0007b"},"dashboard":` + dash + `}`, "api", ""},
		{"API with a long folder", `{"meta":{"folderTitle":"` + strings.Repeat("f", 101) + `"},"dashboard":` + dash + `}`, "api", ""},
		{"BOM-prefixed", "\xef\xbb\xbf" + dash, "classic", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := convertOK(t, []byte(c.raw))
			if string(r.Summary.Format) != c.format || r.Summary.FolderTitle != c.folder || r.Summary.Panels != 1 || r.Summary.Title != "D" {
				t.Errorf("summary = %+v, want format %s folder %q", r.Summary, c.format, c.folder)
			}
		})
	}
}

func TestDatasourceMappingChoosesOrRefuses(t *testing.T) {
	t.Parallel()
	two := append(slices.Clone(testDatasources), Datasource{UID: "prom2", Type: kindPrometheus, Aliases: []string{"Metrics"}}, Datasource{UID: "", Type: kindPrometheus}, Datasource{UID: "x", Type: "graphite"})
	cases := []struct {
		name    string
		panel   string
		opts    Options
		match   string
		by      string
		err     string
		ready   bool
		matched int
	}{
		{"one candidate matches as the only one", `{}`, Options{Datasources: testDatasources}, "prom", "only", "", true, 1},
		{"two candidates leave it unmatched", `{}`, Options{Datasources: two}, "", "", "", false, 0},
		{"a mapping picks a candidate", `{}`, Options{Datasources: two, Mapping: map[string]string{"p": "prom2"}}, "prom2", "mapping", "", true, 1},
		{"a uid that is ours matches by uid", `{"datasource":{"type":"prometheus","uid":"prom2"}}`, Options{Datasources: two}, "prom2", "uid", "", true, 1},
		{"an alias matches by name", `{"datasource":"Metrics"}`, Options{Datasources: two}, "prom2", "alias", "", true, 1},
		{"a mapping to an unknown datasource is refused", `{}`, Options{Datasources: two, Mapping: map[string]string{"p": "ch"}}, "", "", `mapping for "p" names "ch", which is not a configured prometheus datasource`, false, 0},
		{"a mapping of an unsupported datasource is refused", `{"datasource":{"type":"graphite","uid":"g"}}`, Options{Datasources: two, Mapping: map[string]string{"g": "x"}}, "", "", `datasource "g" is not supported yet and cannot be mapped`, false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r, err := Convert(panelWith(t, c.panel), c.opts)
			if c.err != "" {
				if err == nil || err.Error() != c.err {
					t.Fatalf("got %v, want %s", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			d := r.Datasources[0]
			if got := deref(d.Match); got != c.match || deref(d.MatchedBy) != c.by || r.ready != c.ready || (r.Spec != nil) != c.ready || d.Unmatched() == c.ready {
				t.Errorf("match %q by %q ready %v, want %q by %q ready %v", got, deref(d.MatchedBy), r.ready, c.match, c.by, c.ready)
			}
		})
	}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func TestChooseDatasourcePicksAMatch(t *testing.T) {
	t.Parallel()
	ours := []Datasource{{UID: "b", Type: kindLoki}, {UID: "a", Type: kindLoki, Aliases: []string{"Logs"}}, {UID: "a", Type: kindLoki}, {UID: "p", Type: kindPrometheus}}
	cases := []struct {
		name, uid, dsName, plugin string
		want                      DatasourceChoice
	}{
		{"an unsupported plugin has no candidates", "u", "", "graphite", DatasourceChoice{Candidates: []string{}}},
		{"an alias picks one", "u", "Logs", "loki", DatasourceChoice{Kind: kindLoki, Candidates: []string{"a", "b"}, Match: "a"}},
		{"a uid picks one", "b", "", "loki", DatasourceChoice{Kind: kindLoki, Candidates: []string{"a", "b"}, Match: "b"}},
		{"two candidates and no hint pick none", "", "", "loki", DatasourceChoice{Kind: kindLoki, Candidates: []string{"a", "b"}}},
		{"the only candidate is picked", "", "", "prometheus", DatasourceChoice{Kind: kindPrometheus, Candidates: []string{"p"}, Match: "p"}},
		{"VictoriaMetrics is Prometheus", "", "", "victoriametrics-metrics-datasource", DatasourceChoice{Kind: kindPrometheus, Candidates: []string{"p"}, Match: "p"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := ChooseDatasource(c.uid, c.dsName, c.plugin, ours)
			if got.Kind != c.want.Kind || got.Match != c.want.Match || !slices.Equal(got.Candidates, c.want.Candidates) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestDatasourceKindsAreInferredFromTargets(t *testing.T) {
	t.Parallel()
	cases := []struct{ target, want string }{
		{`{"queryType":"traceql"}`, "tempo"},
		{`{"bucketAggs":[]}`, "elasticsearch"},
		{`{"expr":"{a=\"b\"}"}`, "loki"},
		{`{"maxLines":10}`, "loki"},
		{`{"expr":"up"}`, "prometheus"},
		{`{"rawSql":"SELECT 1"}`, "grafana-clickhouse-datasource"},
		{`{"query":"SELECT 1","table":"t"}`, "vertamedia-clickhouse-datasource"},
		{`{"foo":1}`, ""},
	}
	for _, c := range cases {
		t.Run(c.target, func(t *testing.T) {
			t.Parallel()
			src, err := load(panelWith(t, `{"datasource":"Source","targets":[`+c.target+`]}`))
			if err != nil {
				t.Fatal(err)
			}
			r := newRegistry(src)
			if got := r.byKey["Source"].typ; got != c.want {
				t.Errorf("type = %q, want %q", got, c.want)
			}
		})
	}
}

func TestVerifyMarksPanelsAndVariablesUnverified(t *testing.T) {
	t.Parallel()
	raw := dashboardWith(t, `{"templating":{"list":[
		{"name":"ds","type":"datasource","query":"prometheus","current":{"value":"prom"}},
		{"name":"job","type":"custom","query":"a,b"}]},
		"panels":[`+basePanel+`,{"id":2,"type":"stat","title":"Q","gridPos":{"x":6,"y":0,"w":6,"h":4},"datasource":{"uid":"${ds}"},"targets":[{"refId":"A","expr":"up"},{"refId":"B","expr":"down"}]},
		{"id":3,"type":"row","title":"R","gridPos":{"x":0,"y":4,"w":24,"h":1}},
		{"id":4,"type":"stat","title":"S","gridPos":{"x":0,"y":5,"w":6,"h":4},"datasource":{"type":"prometheus","uid":"p"},"targets":[{"refId":"A","expr":"up"}]},
		{"id":5,"type":"weird-panel","title":"W","gridPos":{"x":6,"y":5,"w":6,"h":4}}]}`)
	r := convertOK(t, raw)
	r.Verify([]spec.Issue{
		{Path: "/panels/0/queries", Code: codeQueryEmpty, Message: "empty"},
		{Path: "/panels/1/queries/1/query", Message: "bad query"},
		{Path: "/panels/1/datasource", Message: "gone"},
		{Path: "/panels/2/panels/0/unit", Message: "odd unit"},
		{Path: "/variables/1/query", Message: "no values"},
		{Path: "/variables/9", Message: "ignored"},
		{Path: "/panels/2/panels/1/type", Message: "ignored"},
		{Path: "/time", Message: "time is off"},
	})
	want := []string{
		"panels[0] stat unverified: The queries returned no data for the dashboard's default time range.",
		"panels[1] stat unverified: Query B failed on prom: bad query | Datasource prom is not available.",
		"panels[3] stat unverified: odd unit",
		"panels[4] placeholder placeholder: Grafana panel type weird-panel is not supported yet.",
	}
	if got := panelLines(r); !slices.Equal(got, want) {
		t.Errorf("panels:\n got %q\nwant %q", got, want)
	}
	wantNotes := []string{"variable job: no values [templating.list[1]]", "dashboard: time is off []"}
	if got := noteLines(r); !slices.Equal(got, wantNotes) {
		t.Errorf("notes:\n got %q\nwant %q", got, wantNotes)
	}
	if !r.Report.Verified || r.Report.Counts != (Counts{Total: 4, Placeholder: 1, Unverified: 3}) {
		t.Errorf("verified %v counts %+v", r.Report.Verified, r.Report.Counts)
	}
	empty := &Result{}
	empty.Verify([]spec.Issue{{Path: "/panels/0"}})
	if !empty.Report.Verified || len(empty.Report.Notes) != 0 {
		t.Errorf("a result without a Spec: %+v", empty.Report)
	}
}
