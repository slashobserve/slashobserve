package provision_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/datasource/provision"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func conn(url string) config.HTTPConnection { return config.HTTPConnection{URL: url} }

func TestBuildOpensEveryKindAndKeepsItsIdentity(t *testing.T) {
	t.Parallel()
	const url = "http://upstream.example:9090"
	search := &config.SearchDatasource{HTTPConnection: conn(url), Index: "logs-*"}
	spans := &config.SearchDatasource{HTTPConnection: conn(url), Index: "jaeger-span-*", Spans: config.SpansJaeger}
	sources := []config.Datasource{
		{UID: "prom", Name: "Metrics", GrafanaUIDs: []string{"g1"}, Audience: datasource.AudienceAdmins, Prometheus: &config.PrometheusDatasource{URL: url}},
		{UID: "ch", ClickHouse: &config.ClickHouseDatasource{Addr: "clickhouse.example:9000", Username: "reader"}},
		{UID: "loki", Loki: &config.LokiDatasource{HTTPConnection: conn(url), TenantID: "t"}},
		{UID: "tempo", Tempo: &config.TempoDatasource{HTTPConnection: conn(url)}},
		{UID: "jaeger", Jaeger: &config.JaegerDatasource{HTTPConnection: conn(url)}},
		{UID: "es", Elasticsearch: search},
		{UID: "os", OpenSearch: search},
		{UID: "spans", Elasticsearch: spans},
	}
	registry, err := provision.Build(nil, sources)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	ctx := datasource.WithAccess(t.Context(), datasource.Access{System: true})
	want := map[string]string{"prom": "prometheus", "ch": "clickhouse", "loki": "loki", "tempo": "tempo", "jaeger": "jaeger", "es": "elasticsearch", "os": "opensearch", "spans": "elasticsearch"}
	for uid, typ := range want {
		in, err := registry.For(ctx, uid)
		if err != nil {
			t.Fatalf("%s: %v", uid, err)
		}
		if in.Datasource.Type() != typ {
			t.Errorf("%s is %s, want %s", uid, in.Datasource.Type(), typ)
		}
	}
	prom, _ := registry.For(ctx, "prom")
	if prom.Name != "Metrics" || !reflect.DeepEqual(prom.GrafanaUIDs, []string{"g1"}) || prom.Audience != datasource.AudienceAdmins {
		t.Fatalf("got %+v", prom)
	}
	if _, ok := mustFor(t, registry, "spans").Datasource.(datasource.SpanIndexSource); !ok {
		t.Error("a Jaeger span index did not open as a span index")
	}
	if _, ok := mustFor(t, registry, "es").Datasource.(datasource.SpanIndexSource); ok {
		t.Error("a log index opened as a span index")
	}
}

func mustFor(t *testing.T, r *datasource.Registry, uid string) datasource.Instance {
	t.Helper()
	in, err := r.For(datasource.WithAccess(t.Context(), datasource.Access{System: true}), uid)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

func TestABuildFailureNamesTheDatasourceAndKeepsOnlyServerText(t *testing.T) {
	t.Parallel()
	ok := config.Datasource{UID: "ok", Prometheus: &config.PrometheusDatasource{URL: "http://p.example"}}
	cases := []struct {
		name    string
		src     config.Datasource
		message string
	}{
		{"no block", config.Datasource{UID: "empty"}, ""},
		{"clickhouse", config.Datasource{UID: "ch", ClickHouse: &config.ClickHouseDatasource{Addr: "c:9000"}}, "clickhouse username is required"},
		{"prometheus", config.Datasource{UID: "p", Prometheus: &config.PrometheusDatasource{URL: "http://p.example", ScrapeInterval: -1}}, "prometheus: scrape interval must not be negative"},
		{"elasticsearch", config.Datasource{UID: "es", Elasticsearch: &config.SearchDatasource{HTTPConnection: conn("http://e.example")}}, "elasticsearch: index is required"},
		{"opensearch", config.Datasource{UID: "os", OpenSearch: &config.SearchDatasource{HTTPConnection: conn("http://e.example")}}, "opensearch: index is required"},
	}
	for _, tc := range cases {
		_, err := provision.Build(nil, []config.Datasource{ok, tc.src})
		var buildErr *provision.BuildError
		if !errors.As(err, &buildErr) || buildErr.UID != tc.src.UID || buildErr.Message != tc.message || !errors.Is(errors.Unwrap(err), buildErr.Err) {
			t.Errorf("%s: got %#v", tc.name, err)
			continue
		}
		if want := `datasource "` + tc.src.UID + `": ` + buildErr.Err.Error(); err.Error() != want {
			t.Errorf("%s: got %q, want %q", tc.name, err, want)
		}
	}
	for _, src := range []config.Datasource{
		{UID: "l", Loki: &config.LokiDatasource{HTTPConnection: conn("::")}},
		{UID: "t", Tempo: &config.TempoDatasource{HTTPConnection: conn("::")}},
		{UID: "j", Jaeger: &config.JaegerDatasource{HTTPConnection: conn("::")}},
	} {
		if _, err := provision.Open(src); err == nil {
			t.Errorf("%s opened with a bad URL", src.UID)
		}
	}
}

func TestADuplicateUIDFailsTheRegistry(t *testing.T) {
	t.Parallel()
	p := &config.PrometheusDatasource{URL: "http://p.example"}
	_, err := provision.Build(nil, []config.Datasource{{UID: "a", Prometheus: p}, {UID: "a", Prometheus: p}})
	if err == nil || err.Error() != `duplicate datasource uid "a"` {
		t.Fatalf("got %v", err)
	}
}

func TestSecretHeadersAreSentAlongsidePlainOnes(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var got http.Header
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = r.Header.Clone()
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","data":{"resultType":"scalar","result":[0,"1"]}}`))
	}))
	t.Cleanup(upstream.Close)
	ds, err := provision.Open(config.Datasource{UID: "p", Prometheus: &config.PrometheusDatasource{
		URL:           upstream.URL,
		Headers:       map[string]string{"X-Plain": "a"},
		SecretHeaders: map[string]datasource.Secret{"X-Secret": datasource.NewSecret("s")},
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ds.Close() })
	if err := ds.CheckHealth(t.Context()); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if got.Get("X-Plain") != "a" || got.Get("X-Secret") != "s" {
		t.Fatalf("got %v", got)
	}
}

func TestWorkspaceFilesLandInOneWorkspaceAndABadOneStopsTheRest(t *testing.T) {
	t.Parallel()
	registry, err := provision.Build(nil, []config.Datasource{{UID: "everywhere", Prometheus: &config.PrometheusDatasource{URL: "http://upstream.example:9090"}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = registry.Close() })
	in := func(id string) context.Context {
		return datasource.WithAccess(workspace.With(t.Context(), workspace.Workspace{ID: uuid.MustParse(id)}), datasource.Access{System: true})
	}
	acme, globex := in("00000000-0000-0000-0000-0000000000a1"), in("00000000-0000-0000-0000-0000000000b2")
	sources := []config.Datasource{
		{UID: "acme-loki", Audience: datasource.AudienceAdmins, Loki: &config.LokiDatasource{HTTPConnection: conn("http://loki.example:3100")}},
		{UID: "acme-prom", Prometheus: &config.PrometheusDatasource{URL: "http://upstream.example:9090"}},
	}
	if err := provision.AddWorkspaceFiles(acme, registry, sources); err != nil {
		t.Fatal(err)
	}
	if got, err := registry.Describe(acme, "acme-loki"); err != nil || got.Source != datasource.SourceFile || got.Audience != datasource.AudienceAdmins {
		t.Errorf("acme reads %+v, %v", got, err)
	}
	if _, err := registry.Describe(globex, "acme-loki"); !errors.Is(err, datasource.ErrNotVisible) {
		t.Errorf("globex saw acme's datasource: %v", err)
	}
	if err := provision.AddWorkspaceFiles(globex, registry, []config.Datasource{{UID: "everywhere", Prometheus: &config.PrometheusDatasource{URL: "http://upstream.example:9090"}}}); err == nil {
		t.Error("a workspace file took a uid the server owns")
	}
	var built *provision.BuildError
	if err := provision.AddWorkspaceFiles(globex, registry, []config.Datasource{{UID: "empty"}}); !errors.As(err, &built) || built.UID != "empty" {
		t.Errorf("a datasource that cannot open = %v", err)
	}
}
