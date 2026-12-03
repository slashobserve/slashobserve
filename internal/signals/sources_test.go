package signals

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/datasource"
)

func ms(v float64) *float64 { return &v }

func byName(services []ServiceReading) map[string]ServiceReading {
	out := map[string]ServiceReading{}
	for _, s := range services {
		out[s.Service] = s
	}
	return out
}

func TestATempoReadingPairsTheWindowsAndLeavesOutWhatACutListMissed(t *testing.T) {
	current := datasource.TraceStats{GroupsTruncated: true, Groups: []datasource.TraceGroup{
		{Value: "checkout", Spans: 3600, Errors: 360, TraceQuantiles: datasource.TraceQuantiles{P95: ms(240)}},
		{Value: "cart", Spans: 900},
	}}
	previous := datasource.TraceStats{Groups: []datasource.TraceGroup{
		{Value: "checkout", Spans: 3600, Errors: 36, TraceQuantiles: datasource.TraceQuantiles{P95: ms(120)}},
		{Value: "email", Spans: 400},
	}}
	got, err := tempoReading(current, previous)
	if err != nil {
		t.Fatal(err)
	}
	services := byName(got.Services)
	if len(services) != 2 || !got.Truncated || got.Source != "{ kind = server }" {
		t.Fatalf("reading = %+v", got)
	}
	checkout := services["checkout"]
	if checkout.Current.Errors != 360 || checkout.Previous.Errors != 36 || checkout.Current.P95Ms != 240 || !checkout.Previous.HasP95 {
		t.Errorf("checkout = %+v", checkout)
	}
	if cart := services["cart"]; cart.Current.Calls != 900 || cart.Previous.Calls != 0 {
		t.Errorf("cart = %+v", cart)
	}
	if _, ok := services["email"]; ok {
		t.Error("email, missing from a cut current window, read as a service that stopped")
	}
	if _, err := tempoReading(datasource.TraceStats{Partial: true}, previous); !errors.Is(err, datasource.ErrLimitExceeded) {
		t.Errorf("partial: err = %v", err)
	}
	if _, err := tempoReading(datasource.TraceStats{}, datasource.TraceStats{}); !errors.Is(err, errNoSpanData) {
		t.Errorf("empty: err = %v", err)
	}
}

func TestTheSpanIndexQuerySplitsTheWindowsOfServerSpans(t *testing.T) {
	span := readSpan{from: readMid.Add(-time.Hour), mid: readMid, to: readTo}
	var calls, errs map[string]any
	if err := json.Unmarshal([]byte(spanIndexQuery(span, false)), &calls); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(spanIndexQuery(span, true)), &errs); err != nil {
		t.Fatal(err)
	}
	text := spanIndexQuery(span, false)
	for _, want := range []string{
		`"date_range":{"field":"startTimeMillis"`,
		`{"from":` + jsonInt(span.from.UnixMilli()) + `,"key":"previous","to":` + jsonInt(readMid.UnixMilli()) + `}`,
		`"terms":{"field":"process.serviceName","size":201}`,
		`"percentiles":{"field":"duration","percents":[95]}`,
		`{"term":{"tag.span@kind":"server"}}`,
		`{"term":{"tags.key":"span.kind"}}`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("calls query lacks %s:\n%s", want, text)
		}
	}
	errorsText := spanIndexQuery(span, true)
	if strings.Contains(errorsText, "percentiles") || !strings.Contains(errorsText, `"tag.otel@status_code":"ERROR"`) || !strings.Contains(errorsText, `"tag.error":"true"`) {
		t.Errorf("errors query:\n%s", errorsText)
	}
}

func jsonInt(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}

func spanTable(rows ...[]any) []datasource.Frame {
	fields := []datasource.Field{
		{Name: "startTimeMillis", Type: datasource.FieldString},
		{Name: "process.serviceName", Type: datasource.FieldString},
		{Name: "count", Type: datasource.FieldNumber},
		{Name: "p95 95", Type: datasource.FieldNumber},
	}
	for _, row := range rows {
		for i := range fields {
			var v any
			if i < len(row) {
				v = row[i]
			}
			fields[i].Values = append(fields[i].Values, v)
		}
	}
	return []datasource.Frame{{Fields: fields}}
}

func TestASpanIndexReadingTakesCallsP95AndErrorsPerWindow(t *testing.T) {
	calls := spanTable(
		[]any{"previous", "payment", datasource.Number(6000), datasource.Number(40000)},
		[]any{"previous", "cart", datasource.Number(3000), nil},
		[]any{"current", "payment", datasource.Number(6000), datasource.Number(120000)},
	)
	errs := spanTable(
		[]any{"previous", "payment", datasource.Number(12)},
		[]any{"current", "payment", datasource.Number(1200)},
		[]any{"current", "ghost", datasource.Number(5)},
	)
	got, err := spanIndexReading(calls, errs)
	if err != nil {
		t.Fatal(err)
	}
	services := byName(got.Services)
	payment := services["payment"]
	if payment.Current.Errors != 1200 || payment.Previous.Errors != 12 || payment.Current.P95Ms != 120 || payment.Previous.P95Ms != 40 {
		t.Errorf("payment = %+v", payment)
	}
	if cart := services["cart"]; cart.Previous.Calls != 3000 || cart.Previous.HasP95 || cart.Current.Calls != 0 {
		t.Errorf("cart = %+v", cart)
	}
	if _, ok := services["ghost"]; ok || got.Truncated {
		t.Errorf("services = %+v, truncated %v", services, got.Truncated)
	}
	moves := Rank([]Reading{{Datasource: "es", From: readMid.Add(-time.Hour), Mid: readMid, To: readTo, Services: got.Services}}, 5)
	if len(moves) != 3 || moves[0].Change() != "down to 0" || moves[1].Service != "payment" || moves[1].Change() != "up 100x" || moves[2].Measure != MeasureLatency {
		t.Errorf("moves = %+v", moves)
	}
	if _, err := spanIndexReading(spanTable(), spanTable()); !errors.Is(err, errNoSpanData) {
		t.Errorf("empty: err = %v", err)
	}
	cut := []datasource.Frame{{Fields: calls[0].Fields, Meta: &datasource.FrameMeta{Partial: true}}}
	if _, err := spanIndexReading(cut, errs); !errors.Is(err, datasource.ErrLimitExceeded) {
		t.Errorf("partial: err = %v", err)
	}
}

type tempoDatasource struct {
	scriptedDatasource
	mu    sync.Mutex
	asked []datasource.TraceStatsRequest
	stats func(req datasource.TraceStatsRequest) datasource.TraceStats
}

func (d *tempoDatasource) TraceStats(_ context.Context, req datasource.TraceStatsRequest) (datasource.TraceStats, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked = append(d.asked, req)
	return d.stats(req), nil
}

type spanIndexDatasource struct {
	*scriptedDatasource
	format string
}

func (d spanIndexDatasource) SpanFormat() string { return d.format }
func (d spanIndexDatasource) Index() (pattern, timeField string) {
	return "jaeger-span-*", "startTimeMillis"
}

func TestChangedReadsTempoAndSpanIndicesAndSaysWhyJaegerIsNot(t *testing.T) {
	tempo := &tempoDatasource{scriptedDatasource: scriptedDatasource{kind: "tempo"}, stats: func(req datasource.TraceStatsRequest) datasource.TraceStats {
		errorCount := int64(10)
		if req.Range.To.Equal(readTo) {
			errorCount = 400
		}
		return datasource.TraceStats{Groups: []datasource.TraceGroup{{Value: "checkout", Spans: 4000, Errors: errorCount}}}
	}}
	index := &scriptedDatasource{kind: "opensearch", answer: func(text string) ([]datasource.Frame, error) {
		if strings.Contains(text, "percentiles") {
			return spanTable([]any{"previous", "checkout", datasource.Number(1000)}, []any{"current", "checkout", datasource.Number(1000)}, []any{"current", "cart", datasource.Number(500)}), nil
		}
		return spanTable(), nil
	}}
	plain := &scriptedDatasource{kind: "elasticsearch"}
	sources := fakeSources{
		{UID: "jaeger", Datasource: &scriptedDatasource{kind: "jaeger"}},
		{UID: "logs", Datasource: spanIndexDatasource{scriptedDatasource: plain}},
		{UID: "os", Datasource: spanIndexDatasource{scriptedDatasource: index, format: "jaeger"}},
		{UID: "tempo", Datasource: tempo},
	}
	s := New(Deps{Datasources: sources, Runner: &fakeRunner{}, Now: func() time.Time { return readTo }})
	got, err := s.Changed(t.Context(), ChangedRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Read) != 2 || got.Read[0].Datasource != "tempo" || got.Read[1].Datasource != "os" || got.Read[1].Source != "jaeger-span-*" {
		t.Fatalf("read = %+v", got.Read)
	}
	if len(got.Moves) != 2 || got.Moves[0].Service != "cart" || got.Moves[0].Datasource != "os" || got.Moves[1].Service != "checkout" || got.Moves[1].Datasource != "tempo" {
		t.Errorf("moves = %+v", got.Moves)
	}
	if len(tempo.asked) != 2 || tempo.asked[0].Query != "{ kind = server }" || tempo.asked[0].GroupBy != "resource.service.name" || tempo.asked[0].Limits != readLimits || tempo.asked[1].Range.To != readMid {
		t.Errorf("tempo asked %+v", tempo.asked)
	}
	if index.queries.Load() != 2 || plain.queries.Load() != 0 {
		t.Errorf("span index queries %d, plain index queries %d", index.queries.Load(), plain.queries.Load())
	}
	codes := map[string]string{}
	for _, u := range got.Unavailable {
		if u.Code != CodeUnsupported || u.Message == "" {
			t.Errorf("unavailable %+v", u)
		}
		codes[u.Datasource] = u.Message
	}
	if !strings.HasPrefix(codes["jaeger"], "Jaeger answers no span counts") || !strings.Contains(codes["logs"], "not configured as an index of Jaeger spans") {
		t.Errorf("unavailable = %+v", got.Unavailable)
	}
}
