package signals

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/datasource"
)

var hourSpan = readSpan{from: readMid.Add(-time.Hour), mid: readMid, to: readTo}

func TestARolloutIsANewVersionAfterAnEarlierOne(t *testing.T) {
	at := readMid.Add(22 * time.Minute)
	seen := []versionSeen{
		{service: "checkout", version: "1.4.1", before: 900, current: 300},
		{service: "checkout", version: "1.4.2", current: 600, first: at},
		{service: "checkout", version: "1.4.3-canary", current: 4, first: at.Add(10 * time.Minute)},
		{service: "cart", version: "2.0.0", current: 500, first: readMid.Add(5 * time.Minute)},
		{service: "email", version: "0.9", before: 100, current: 100},
		{service: "email", version: "1.0", before: 3, current: 300, first: readMid},
		{service: "ad", version: "7", before: 10},
		{service: "ad", version: "8", current: 50, first: readMid.Add(40 * time.Minute)},
		{service: "ad", version: "9", current: 50, first: readMid.Add(50 * time.Minute)},
	}
	got := rolloutsOf(seen, hourSpan)
	want := []Rollout{
		{Service: "ad", Version: "9", At: readMid.Add(50 * time.Minute)},
		{Service: "checkout", Version: "1.4.2", At: at},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rollouts =\n%+v\nwant\n%+v", got, want)
	}
	scoped := rollouts([]Reading{{Rollouts: want}, {Rollouts: []Rollout{{Service: "checkout", Version: "other", At: readTo}}}}, []string{"checkout"})
	if len(scoped) != 1 || scoped[0].Version != "1.4.2" {
		t.Errorf("scoped = %+v", scoped)
	}
}

func TestVersionsAreReadFromSpanMetricStepsAndClickHouseRows(t *testing.T) {
	step := 2 * time.Minute
	f := series(map[string]string{"service_name": "checkout", "service_version": "1.4.2"}, 0, 0, 30, 30)
	f.Fields[0].Values = []any{readMid.Add(-4 * time.Minute), readMid, readMid.Add(6 * time.Minute), readMid.Add(8 * time.Minute)}
	old := series(map[string]string{"service_name": "checkout", "service_version": "1.4.1"}, 50, 50)
	old.Fields[0].Values = []any{readMid.Add(-10 * time.Minute), readMid}
	got := rolloutsOf(versionsOfSeries([]datasource.Frame{f, old, series(map[string]string{"service_name": "cart"}, 9)}, step, hourSpan), hourSpan)
	if len(got) != 1 || got[0].Version != "1.4.2" || !got[0].At.Equal(readMid.Add(4*time.Minute)) {
		t.Errorf("from span metrics = %+v", got)
	}
	if q := spanMetricVersionsQuery(spanMetrics{calls: "calls_total"}, time.Minute); q != `sum by (service_name, service_version) (increase(calls_total{span_kind="SPAN_KIND_SERVER",service_version!=""}[120s]))` {
		t.Errorf("query = %s", q)
	}

	rows := []datasource.Frame{{Fields: []datasource.Field{
		{Name: "service", Values: []any{"payment", "payment"}},
		{Name: "version", Values: []any{"3.1.0", "3.2.0"}},
		{Name: "spans_previous", Values: []any{4000.0, 0.0}},
		{Name: "spans_current", Values: []any{100.0, 3900.0}},
		{Name: "first_current", Values: []any{float64(readMid.Unix()), float64(readMid.Add(41 * time.Minute).Unix())}},
	}}}
	fromRows := rolloutsOf(versionsOfTable(tableOf(rows)), hourSpan)
	if len(fromRows) != 1 || fromRows[0].Service != "payment" || fromRows[0].Version != "3.2.0" || !fromRows[0].At.Equal(readMid.Add(41*time.Minute)) {
		t.Errorf("from rows = %+v", fromRows)
	}
	text := versionsQuery(hourSpan)
	for _, want := range []string{"toString(ResourceAttributes['service.version']) AS version", "ResourceAttributes['service.version'] != ''", "GROUP BY service, version", "LIMIT 1001", "lower(toString(SpanKind)) IN ('server', 'span_kind_server')"} {
		if !strings.Contains(text, want) {
			t.Errorf("query lacks %q:\n%s", want, text)
		}
	}
}

func TestSuggestAsksWhatChangedAfterTheNewestRollout(t *testing.T) {
	at := readMid.Add(22 * time.Minute)
	got := Suggest(SuggestInput{
		Window:   time.Hour,
		Now:      readTo,
		Location: time.UTC,
		Rollouts: []Rollout{{Service: "checkout", Version: "1.4.2", At: at}, {Service: "cart", Version: "2", At: readMid}},
		Limit:    2,
	})
	if len(got) != 1 || got[0].Kind != KindAsk || got[0].Basis != BasisChanged || got[0].Service != "checkout" || got[0].At == nil || !got[0].At.Equal(at) ||
		got[0].Text != "What changed in checkout after version 1.4.2 rolled out at 20:41?" {
		t.Errorf("suggestions = %+v", got)
	}
}
