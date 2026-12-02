package elasticsearch_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/datasource/elasticsearch"
	"github.com/slashobserve/slashobserve/internal/datasource/macros"
	"github.com/slashobserve/slashobserve/pkg/grafana"
)

func TestImportedAggregationQueriesExpandVariablesAsLucene(t *testing.T) {
	const lucene = `service:$service AND NOT level:$level`
	target, _ := json.Marshal(map[string]any{
		"refId": "A", "timeField": "@timestamp", "query": lucene,
		"metrics":    []any{map[string]any{"id": "1", "type": "avg", "field": "duration"}},
		"bucketAggs": []any{map[string]any{"id": "2", "type": "terms", "field": "host", "settings": map[string]any{"size": "5"}}},
	})
	doc := `{"title":"Search","schemaVersion":39,"templating":{"list":[{"name":"service","type":"custom","query":"a,b","multi":true,"includeAll":true},{"name":"level","type":"custom","query":"debug,info"}]},"panels":[{"id":1,"type":"table","title":"Hosts","gridPos":{"x":0,"y":0,"w":12,"h":8},"datasource":{"type":"elasticsearch","uid":"es"},"targets":[` + string(target) + `]}]}`
	res, err := grafana.Convert([]byte(doc), grafana.Options{Datasources: []grafana.Datasource{{UID: "es", Type: "elasticsearch"}}})
	if err != nil || !res.Ready() || len(res.Spec.Panels) != 1 || len(res.Spec.Panels[0].Queries) != 1 {
		t.Fatalf("Convert = %+v, %v", res, err)
	}
	imported := res.Spec.Panels[0].Queries[0].Query
	if form, _ := elasticsearch.Classify(imported, elasticsearch.QueryLanguageKQL); form != elasticsearch.FormDSL {
		t.Fatalf("imported %q as %s, want a Query DSL body", imported, form)
	}
	cases := []struct {
		name, want string
		service    datasource.Variable
	}{
		{"one value", `service:"checkout" AND NOT level:"debug"`, datasource.Variable{Name: "service", Values: []string{"checkout"}}},
		{"several values", `service:("a" OR "b") AND NOT level:"debug"`, datasource.Variable{Name: "service", Values: []string{"a", "b"}}},
		{"all", `service:("a" OR "b") AND NOT level:"debug"`, datasource.Variable{Name: "service", Values: []string{"a", "b"}, All: true}},
		{"a value with a space", `service:"my svc" AND NOT level:"debug"`, datasource.Variable{Name: "service", Values: []string{"my svc"}}},
		{"a value with lucene operators", `service:"x\" OR NOT level:debug \\" AND NOT level:"debug"`, datasource.Variable{Name: "service", Values: []string{`x" OR NOT level:debug \`}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := macros.Env{
				Range:     datasource.TimeRange{From: rangeEnd.Add(-time.Hour), To: rangeEnd},
				Interval:  time.Minute,
				Variables: []datasource.Variable{tc.service, {Name: "level", Values: []string{"debug"}}},
			}
			exp, err := macros.Expand(macros.Elasticsearch, imported, env)
			if err != nil {
				t.Fatalf("Expand(%q): %v", imported, err)
			}
			var body struct {
				Query struct {
					QueryString struct {
						Query string `json:"query"`
					} `json:"query_string"`
				} `json:"query"`
			}
			if err := json.Unmarshal([]byte(exp.Text), &body); err != nil {
				t.Fatalf("expanded body %q is not JSON: %v", exp.Text, err)
			}
			if got := body.Query.QueryString.Query; got != tc.want {
				t.Errorf("query_string = %s\nwant           %s", got, tc.want)
			}
			plain, err := macros.Expand(macros.Elasticsearch, "lucene:"+lucene, env)
			if err != nil {
				t.Fatal(err)
			}
			if _, luceneBody := elasticsearch.Classify(plain.Text, elasticsearch.QueryLanguageKQL); luceneBody != body.Query.QueryString.Query {
				t.Errorf("query_string = %s, the lucene form expands to %s", body.Query.QueryString.Query, luceneBody)
			}
		})
	}
}
