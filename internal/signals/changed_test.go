package signals

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/datasource"
)

func TestTheSpanMetricQueriesReadBothWindowsInOneQuery(t *testing.T) {
	m := spanMetrics{calls: "traces_span_metrics_calls_total", duration: durationMetric{"traces_span_metrics_duration_milliseconds_bucket", 1}}
	if got, want := callsQuery(m, time.Hour, true),
		`topk(200, sum by (service_name) (increase(traces_span_metrics_calls_total{span_kind="SPAN_KIND_SERVER",status_code="STATUS_CODE_ERROR"}[3600s]))) or `+
			`label_replace(topk(200, sum by (service_name) (increase(traces_span_metrics_calls_total{span_kind="SPAN_KIND_SERVER",status_code="STATUS_CODE_ERROR"}[3600s] offset 3600s))), "window", "previous", "", "")`; got != want {
		t.Errorf("errors query =\n%s\nwant\n%s", got, want)
	}
	if got := p95Query(m, 5*time.Minute); !strings.Contains(got, `histogram_quantile(0.95, sum by (service_name, le) (rate(traces_span_metrics_duration_milliseconds_bucket{span_kind="SPAN_KIND_SERVER"}[300s] offset 300s)))`) {
		t.Errorf("p95 query = %s", got)
	}
	if got, want := probeQuery(), `group by (__name__) ({__name__=~"traces_span_metrics_calls_total|traces_span_metrics_duration_milliseconds_bucket|traces_span_metrics_duration_seconds_bucket|traces_spanmetrics_calls_total|traces_spanmetrics_latency_bucket|traces_spanmetrics_duration_seconds_bucket|calls_total|duration_milliseconds_bucket|duration_seconds_bucket"})`; got != want {
		t.Errorf("probe = %s", got)
	}
}

func TestPickSpanMetricsTakesTheFirstFamilyWithCalls(t *testing.T) {
	got, ok := pickSpanMetrics(map[string]bool{"calls_total": true, "duration_seconds_bucket": true, "traces_spanmetrics_latency_bucket": true})
	if !ok || got.calls != "calls_total" || got.duration.name != "duration_seconds_bucket" || got.duration.toMs != 1000 {
		t.Errorf("picked %+v %v", got, ok)
	}
	if _, ok := pickSpanMetrics(map[string]bool{"traces_span_metrics_duration_milliseconds_bucket": true}); ok {
		t.Error("picked a family without its calls metric")
	}
}

func TestTheOnsetStepIsAboutAThirtiethOfTheWindowAndAtLeastAMinute(t *testing.T) {
	for window, want := range map[time.Duration]time.Duration{time.Hour: 2 * time.Minute, 5 * time.Minute: time.Minute, 24 * time.Hour: 48 * time.Minute} {
		if got := (readSpan{mid: readMid, to: readMid.Add(window)}).onsetStep(); got != want {
			t.Errorf("step for %s = %s, want %s", window, got, want)
		}
	}
}

func TestTheSpansQueryReadsBothWindowsOfServerSpans(t *testing.T) {
	span := readSpan{from: readMid.Add(-time.Hour), mid: readMid, to: readTo}
	got := windowsQuery(span)
	mid := fmt.Sprintf("toDateTime64(%d, 9, 'UTC')", readMid.Unix())
	for _, want := range []string{
		"toFloat64(countIf(Timestamp >= " + mid + " AND lower(StatusCode) IN ('error', 'status_code_error'))) AS errors_current",
		"quantileIf(0.95)(Duration, Timestamp < " + mid + ") / 1000000",
		"FROM otel_traces WHERE Timestamp >= " + fmt.Sprintf("toDateTime64(%d, 9, 'UTC')", span.from.Unix()),
		"lower(toString(SpanKind)) IN ('server', 'span_kind_server')",
		"LIMIT 201",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("query lacks %q:\n%s", want, got)
		}
	}
}

func series(labels map[string]string, values ...float64) datasource.Frame {
	f := datasource.Frame{Labels: labels, Fields: []datasource.Field{{Name: "Time", Type: datasource.FieldTime}, {Name: "Value", Type: datasource.FieldNumber}}}
	for i, v := range values {
		f.Fields[0].Values = append(f.Fields[0].Values, readMid.Add(time.Duration(i+1)*2*time.Minute))
		f.Fields[1].Values = append(f.Fields[1].Values, datasource.Number(v))
	}
	return f
}

func current(service string, v float64) datasource.Frame {
	return series(map[string]string{"service_name": service}, v)
}

func previous(service string, v float64) datasource.Frame {
	return series(map[string]string{"service_name": service, "window": "previous"}, v)
}

type scriptedDatasource struct {
	kind    string
	answer  func(text string) ([]datasource.Frame, error)
	queries atomic.Int32
	mu      sync.Mutex
	texts   []string
}

func (s *scriptedDatasource) Type() string                      { return s.kind }
func (s *scriptedDatasource) CheckHealth(context.Context) error { return nil }
func (s *scriptedDatasource) Close() error                      { return nil }
func (s *scriptedDatasource) Lint(context.Context, string) ([]datasource.Diagnostic, error) {
	return nil, nil
}

func (s *scriptedDatasource) Discover(context.Context, datasource.DiscoverRequest) (*datasource.Catalog, error) {
	return nil, errors.New("not used")
}

func (s *scriptedDatasource) VariableValues(context.Context, datasource.Query, datasource.TimeRange) ([]string, error) {
	return nil, errors.New("not used")
}

func (s *scriptedDatasource) run(q datasource.Query) ([]datasource.Frame, error) {
	s.queries.Add(1)
	s.mu.Lock()
	s.texts = append(s.texts, q.Text)
	s.mu.Unlock()
	if q.Limits != readLimits {
		return nil, fmt.Errorf("limits %+v", q.Limits)
	}
	return s.answer(q.Text)
}

func (s *scriptedDatasource) QueryInstant(_ context.Context, q datasource.Query, _ datasource.TimeRange) ([]datasource.Frame, error) {
	return s.run(q)
}

func (s *scriptedDatasource) QueryRange(_ context.Context, q datasource.Query, _ datasource.TimeRange, _ time.Duration) ([]datasource.Frame, error) {
	return s.run(q)
}

func shopPrometheus() *scriptedDatasource {
	return &scriptedDatasource{kind: "prometheus", answer: func(text string) ([]datasource.Frame, error) {
		switch {
		case strings.HasPrefix(text, "group by (__name__)"):
			return []datasource.Frame{{Name: "traces_span_metrics_calls_total"}, {Name: "traces_span_metrics_duration_milliseconds_bucket"}}, nil
		case strings.Contains(text, "* 60"):
			return []datasource.Frame{series(map[string]string{"service_name": "payment"}, 10, 10, 60, 60)}, nil
		case strings.Contains(text, "STATUS_CODE_ERROR"):
			return []datasource.Frame{current("payment", 2160), previous("payment", 600)}, nil
		case strings.HasPrefix(text, "histogram_quantile"), strings.Contains(text, "histogram_quantile"):
			return []datasource.Frame{current("checkout", 360), previous("checkout", 200), current("payment", 80), previous("payment", 80)}, nil
		}
		return []datasource.Frame{current("checkout", 3600), previous("checkout", 3600), current("payment", 6000), previous("payment", 6000)}, nil
	}}
}

func TestChangedReadsSpanMetricsAndCachesTheReading(t *testing.T) {
	prom := shopPrometheus()
	loki := &scriptedDatasource{kind: "loki"}
	sources := fakeSources{{UID: "loki", Datasource: loki}, {UID: "prom", Datasource: prom}}
	s := New(Deps{Datasources: sources, Runner: &fakeRunner{}, Now: func() time.Time { return readTo.Add(30 * time.Second) }})
	got, err := s.Changed(t.Context(), ChangedRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Moves) != 2 || got.Moves[0].Service != "payment" || got.Moves[0].Measure != MeasureErrors || got.Moves[0].Change() != "up 3.6x" ||
		got.Moves[1].Service != "checkout" || got.Moves[1].Measure != MeasureLatency {
		t.Fatalf("moves = %+v", got.Moves)
	}
	if since := got.Moves[0].Since; since == nil || !since.Equal(readMid.Add(4*time.Minute)) {
		t.Errorf("since = %v", since)
	}
	if len(got.Read) != 1 || got.Read[0].Datasource != "prom" || got.Read[0].Source != "traces_span_metrics_calls_total" || !got.Read[0].To.Equal(readTo) || !got.Read[0].Mid.Equal(readMid) {
		t.Errorf("read = %+v", got.Read)
	}
	if len(got.Unavailable) != 1 || got.Unavailable[0].Datasource != "loki" || got.Unavailable[0].Code != CodeUnsupported {
		t.Errorf("unavailable = %+v", got.Unavailable)
	}
	asked := prom.queries.Load()
	if asked != 6 {
		t.Errorf("queries = %d, want the probe, calls, errors, p95, error steps and versions", asked)
	}
	if _, err := s.Changed(t.Context(), ChangedRequest{}); err != nil || prom.queries.Load() != asked {
		t.Errorf("a second read within the cache window queried again: %d -> %d, %v", asked, prom.queries.Load(), err)
	}
	scopedAnswer, err := s.Changed(t.Context(), ChangedRequest{Services: []string{"checkout"}, Limit: 1})
	if err != nil || len(scopedAnswer.Moves) != 1 || scopedAnswer.Moves[0].Service != "checkout" {
		t.Errorf("scoped to checkout = %+v, %v", scopedAnswer.Moves, err)
	}
	onlyLoki, err := s.Changed(t.Context(), ChangedRequest{Datasources: []string{"loki"}})
	if err != nil || len(onlyLoki.Read) != 0 || len(onlyLoki.Unavailable) != 1 {
		t.Errorf("only loki = %+v, %v", onlyLoki, err)
	}
}

func TestChangedLeavesOutASourceThatCannotAnswerAndRemembersTheFailureBriefly(t *testing.T) {
	down := &scriptedDatasource{kind: "prometheus", answer: func(string) ([]datasource.Frame, error) {
		return nil, fmt.Errorf("dial 10.0.0.9: %w", datasource.ErrUnavailable)
	}}
	empty := &scriptedDatasource{kind: "clickhouse", answer: func(string) ([]datasource.Frame, error) {
		return []datasource.Frame{{Fields: []datasource.Field{{Name: "service", Type: datasource.FieldString}}}}, nil
	}}
	s := New(Deps{Datasources: fakeSources{{UID: "ch", Datasource: empty}, {UID: "prom", Datasource: down}}, Runner: &fakeRunner{}})
	got, err := s.Changed(t.Context(), ChangedRequest{Window: "15m"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Moves) != 0 || len(got.Read) != 0 || len(got.Unavailable) != 2 {
		t.Fatalf("answer = %+v", got)
	}
	if u := got.Unavailable[0]; u.Datasource != "prom" || u.Code != CodeUnavailable || strings.Contains(u.Message, "10.0.0.9") {
		t.Errorf("prom = %+v", u)
	}
	if u := got.Unavailable[1]; u.Datasource != "ch" || u.Code != CodeNoSpanData {
		t.Errorf("ch = %+v", u)
	}
	asked := down.queries.Load()
	if _, err := s.Changed(t.Context(), ChangedRequest{Window: "15m"}); err != nil || down.queries.Load() != asked {
		t.Errorf("a failed source was asked again inside a minute: %d -> %d", asked, down.queries.Load())
	}
}

func TestChangedReadsClickHouseSpans(t *testing.T) {
	ch := &scriptedDatasource{kind: "clickhouse", answer: func(text string) ([]datasource.Frame, error) {
		if strings.Contains(text, "AS bucket") {
			return []datasource.Frame{{Fields: []datasource.Field{
				{Name: "service", Type: datasource.FieldString, Values: []any{"payment", "payment"}},
				{Name: "bucket", Type: datasource.FieldNumber, Values: []any{0.0, 7.0}},
				{Name: "errors", Type: datasource.FieldNumber, Values: []any{20.0, 200.0}},
			}}}, nil
		}
		return []datasource.Frame{{Fields: []datasource.Field{
			{Name: "service", Type: datasource.FieldString, Values: []any{"payment", "cart"}},
			{Name: "calls_current", Type: datasource.FieldNumber, Values: []any{6000.0, 900.0}},
			{Name: "calls_previous", Type: datasource.FieldNumber, Values: []any{6000.0, 3000.0}},
			{Name: "errors_current", Type: datasource.FieldNumber, Values: []any{1200.0, 0.0}},
			{Name: "errors_previous", Type: datasource.FieldNumber, Values: []any{120.0, 0.0}},
			{Name: "p95_current_ms", Type: datasource.FieldNumber, Values: []any{40.0, -1.0}},
			{Name: "p95_previous_ms", Type: datasource.FieldNumber, Values: []any{40.0, 12.0}},
		}}}, nil
	}}
	s := New(Deps{Datasources: fakeSources{{UID: "ch", Datasource: ch}}, Runner: &fakeRunner{}, Now: func() time.Time { return readTo }})
	got, err := s.Changed(t.Context(), ChangedRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Moves) != 2 || got.Moves[0].Service != "payment" || got.Moves[0].Change() != "up 10x" || got.Moves[1].Service != "cart" || got.Moves[1].Change() != "down 70%" {
		t.Fatalf("moves = %+v", got.Moves)
	}
	if since := got.Moves[0].Since; since == nil || !since.Equal(readMid.Add(14*time.Minute)) {
		t.Errorf("since = %v", since)
	}
	if got.Read[0].Source != "otel_traces" {
		t.Errorf("read = %+v", got.Read)
	}
}

func TestChangedRefusesABadWindowOrLimit(t *testing.T) {
	s := New(Deps{Datasources: fakeSources{}, Runner: &fakeRunner{}})
	for _, req := range []ChangedRequest{{Window: "1m"}, {Window: "25h"}, {Limit: 21}, {Limit: -1}} {
		if _, err := s.Changed(t.Context(), req); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: err = %v", req, err)
		}
	}
}

func TestTheChangedRouteAnswersMovesWithTheirWording(t *testing.T) {
	s := New(Deps{Datasources: fakeSources{{UID: "prom", Datasource: shopPrometheus()}}, Runner: &fakeRunner{}, Now: func() time.Time { return readTo }})
	rec := serve(t, s, "/api/v1/signals/changed?window=1h&limit=1&service=payment&service=checkout")
	if rec.Code != 200 {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	want := `{"window_seconds":3600,"refresh_seconds":300,"moves":[{"service":"payment","measure":"errors_per_minute","label":"errors per minute","datasource":"prom",` +
		`"previous":10,"current":36,"factor":3.6,"direction":"up","change":"up 3.6x","since":"2026-12-03T20:23:00Z",` +
		`"points":[{"at":"2026-12-03T20:19:00Z","value":10},{"at":"2026-12-03T20:21:00Z","value":10},{"at":"2026-12-03T20:23:00Z","value":60},{"at":"2026-12-03T20:25:00Z","value":60}]}],` +
		`"read":[{"datasource":"prom","type":"prometheus","source":"traces_span_metrics_calls_total","from":"2026-12-03T20:19:00Z","to":"2026-12-03T21:19:00Z","read_at":"2026-12-03T21:19:00Z","services":2,"truncated":false}],"unavailable":[]}`
	if got := rec.Body.String(); got != want {
		t.Errorf("body =\n%s\nwant\n%s", got, want)
	}
	for _, target := range []string{"/api/v1/signals/changed?limit=0", "/api/v1/signals/changed?limit=x", "/api/v1/signals/changed?window=2m", "/api/v1/signals/changed?tz=UTC"} {
		if rec := serve(t, s, target); rec.Code != 400 {
			t.Errorf("%s: status %d", target, rec.Code)
		}
	}
}
