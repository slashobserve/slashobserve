package signals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/queryproxy"
)

func TestMergeServicesKeysByNameAndPutsTheWidestFirst(t *testing.T) {
	lists := []queryproxy.Services{
		{Datasource: "tempo", Signal: datasource.SignalTraces, Services: []string{"payments", "checkout"}},
		{Datasource: "prom", Signal: datasource.SignalMetrics, Services: []string{"checkout", "frontend", ""}},
		{Datasource: "loki", Signal: datasource.SignalLogs, Services: []string{"checkout", "frontend"}},
		{Datasource: "ch", Signal: datasource.SignalLogs, Services: []string{"checkout"}},
	}
	got, truncated := MergeServices(lists, 10)
	if truncated {
		t.Error("truncated with room to spare")
	}
	want := []ServiceEntry{
		{Name: "checkout", Signals: []string{"metrics", "traces", "logs"}, Sources: []ServiceSource{{"ch", "logs"}, {"loki", "logs"}, {"prom", "metrics"}, {"tempo", "traces"}}},
		{Name: "frontend", Signals: []string{"metrics", "logs"}, Sources: []ServiceSource{{"loki", "logs"}, {"prom", "metrics"}}},
		{Name: "payments", Signals: []string{"traces"}, Sources: []ServiceSource{{"tempo", "traces"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("merged =\n%+v\nwant\n%+v", got, want)
	}
}

func TestMergeServicesCutsAtTheLimitAndCarriesASourceCut(t *testing.T) {
	got, truncated := MergeServices([]queryproxy.Services{{Datasource: "prom", Signal: "metrics", Services: []string{"c", "a", "b"}}}, 2)
	if !truncated || len(got) != 2 || got[0].Name != "a" || got[1].Name != "b" {
		t.Fatalf("cut = %+v, truncated %v", got, truncated)
	}
	if _, truncated := MergeServices([]queryproxy.Services{{Datasource: "prom", Signal: "metrics", Services: []string{"a"}, Truncated: true}}, 2); !truncated {
		t.Error("a source's own cut was dropped")
	}
}

type fakeDatasource struct {
	datasource.Datasource
	kind string
}

func (f fakeDatasource) Type() string { return f.kind }

type serviceDatasource struct{ fakeDatasource }

func (serviceDatasource) Services(context.Context, datasource.ServiceRequest) (datasource.ServiceList, error) {
	return datasource.ServiceList{}, nil
}

type fakeSources []datasource.Instance

func (f fakeSources) Visible(context.Context) []datasource.Instance { return f }

type fakeRunner struct {
	mu       sync.Mutex
	services map[string][]string
	fail     map[string]error
	asked    []string
}

func (f *fakeRunner) Services(_ context.Context, req queryproxy.ServicesRequest) (queryproxy.Services, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := req.Datasource + "/" + req.Signal
	f.asked = append(f.asked, key)
	if err := f.fail[key]; err != nil {
		return queryproxy.Services{}, err
	}
	return queryproxy.Services{Datasource: req.Datasource, Signal: req.Signal, Field: "service_name", Window: req.Window, Services: f.services[key]}, nil
}

func (f *fakeRunner) AcquireUpstreamBounded(context.Context, string) (func(), error) {
	return func() {}, nil
}

func instance(uid, kind string) datasource.Instance {
	return datasource.Instance{UID: uid, Datasource: serviceDatasource{fakeDatasource{kind: kind}}}
}

func TestServicesReadsEverySignalOfEveryVisibleSourceAndNamesTheOnesThatFailed(t *testing.T) {
	runner := &fakeRunner{
		services: map[string][]string{"prom/metrics": {"checkout"}, "ch/traces": {"checkout", "payments"}, "ch/logs": {"payments"}},
		fail:     map[string]error{"loki/logs": fmt.Errorf("dial 10.0.0.1: %w", datasource.ErrUnavailable)},
	}
	sources := fakeSources{instance("ch", "clickhouse"), instance("loki", "loki"), instance("prom", "prometheus"), {UID: "pg", Datasource: fakeDatasource{kind: "postgres"}}}
	s := New(Deps{Datasources: sources, Runner: runner})
	got, err := s.Services(t.Context(), ServicesRequest{})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(runner.asked)
	if want := []string{"ch/logs", "ch/traces", "loki/logs", "prom/metrics"}; !slices.Equal(runner.asked, want) {
		t.Errorf("asked %v, want %v", runner.asked, want)
	}
	if got.Window != time.Hour || len(got.Services) != 2 || got.Services[0].Name != "checkout" || got.Services[1].Name != "payments" {
		t.Errorf("services = %+v", got)
	}
	if want := []Unavailable{{Datasource: "loki", Signal: "logs", Code: CodeUnavailable, Message: "The datasource is not answering"}}; !reflect.DeepEqual(got.Unavailable, want) {
		t.Errorf("unavailable = %+v", got.Unavailable)
	}
	if len(got.Read) != 3 {
		t.Errorf("read = %+v", got.Read)
	}
	only, err := s.Services(t.Context(), ServicesRequest{Signal: "traces", Window: "15m"})
	if err != nil || len(only.Read) != 1 || only.Read[0].Datasource != "ch" || only.Window != 15*time.Minute {
		t.Errorf("traces only = %+v, %v", only, err)
	}
}

func TestServicesRefusesABadWindowOrSignal(t *testing.T) {
	s := New(Deps{Datasources: fakeSources{}, Runner: &fakeRunner{}})
	for _, req := range []ServicesRequest{{Window: "7h"}, {Window: "30s"}, {Window: "soon"}, {Signal: "profiles"}} {
		if _, err := s.Services(t.Context(), req); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: err = %v, want invalid", req, err)
		}
	}
}

func TestAnUnavailableMessageNeverCarriesTheErrorText(t *testing.T) {
	for _, err := range []error{
		fmt.Errorf("dial 10.0.0.1: %w", datasource.ErrUnavailable),
		fmt.Errorf("user ada@10.0.0.1: %w", datasource.ErrAuthFailed),
		errors.New("something at 10.0.0.1"),
		fmt.Errorf("wait: %w", context.DeadlineExceeded),
		queryproxy.ErrUpstreamBusy,
	} {
		u := unavailableOf("ds", "logs", err)
		if u.Code == "" || u.Message == "" || slices.Contains([]string{u.Code, u.Message}, err.Error()) {
			t.Errorf("%v: %+v", err, u)
		}
	}
}

func TestACallerHasAtMostTwoReadsInFlight(t *testing.T) {
	s := New(Deps{Datasources: fakeSources{}, Runner: &fakeRunner{}})
	first, ok1 := s.admit("ada")
	_, ok2 := s.admit("ada")
	_, ok3 := s.admit("ada")
	_, other := s.admit("bob")
	if !ok1 || !ok2 || ok3 || !other {
		t.Fatalf("admitted %v %v %v, other caller %v", ok1, ok2, ok3, other)
	}
	first()
	if _, ok := s.admit("ada"); !ok {
		t.Error("a released slot was not reused")
	}
}

func serve(t *testing.T, s *Service, target string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	group := engine.Group("/api/v1", func(c *gin.Context) {
		ctx := auth.WithPrincipal(c.Request.Context(), auth.Principal{Kind: auth.KindUser, ID: "u1", Role: auth.RoleViewer})
		c.Request = c.Request.WithContext(datasource.WithAccess(ctx, datasource.Access{}))
	})
	NewHandler(s, nil).Register(auth.NewRoutes(group))
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestTheServicesRouteAnswersTheMergedList(t *testing.T) {
	runner := &fakeRunner{services: map[string][]string{"prom/metrics": {"checkout"}}}
	s := New(Deps{Datasources: fakeSources{instance("prom", "prometheus")}, Runner: runner})
	rec := serve(t, s, "/api/v1/signals/services?window=30m")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["window_seconds"] != float64(1800) || fmt.Sprint(body["services"]) != "[map[name:checkout signals:[metrics] sources:[map[datasource:prom signal:metrics]]]]" {
		t.Errorf("body = %s", rec.Body)
	}
	for _, target := range []string{"/api/v1/signals/services?when=1h", "/api/v1/signals/services?window=1h&window=2h", "/api/v1/signals/services?window=9h"} {
		if rec := serve(t, s, target); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status %d", target, rec.Code)
		}
	}
}
