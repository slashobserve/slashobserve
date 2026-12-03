package queryproxy

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/datasource"
)

func routeFrame(route string, values ...any) datasource.Frame {
	times := make([]any, len(values))
	for i := range values {
		times[i] = time.Unix(int64(i), 0)
	}
	return datasource.Frame{
		Labels: map[string]string{"route": route},
		Fields: []datasource.Field{
			{Name: "time", Type: datasource.FieldTime, Values: times},
			{Name: "value", Type: datasource.FieldNumber, Values: values},
		},
	}
}

func routeNames(frames []datasource.Frame) []string {
	var out []string
	for _, f := range frames {
		out = append(out, f.Labels["route"])
	}
	return out
}

func TestCapSeriesKeepsTheHighestPeaksInTheirOriginalOrder(t *testing.T) {
	frames := []datasource.Frame{
		routeFrame("/a", 1.0, 2.0),
		routeFrame("/b", 9.0, nil),
		routeFrame("/c", nil, nil),
		routeFrame("/d", 5.0, 4.0),
		routeFrame("/e", 3.0, 7.0),
	}
	kept, shown, total := CapSeries(frames, 3)
	if got := routeNames(kept); len(got) != 3 || got[0] != "/b" || got[1] != "/d" || got[2] != "/e" {
		t.Fatalf("kept = %v", got)
	}
	if shown != 3 || total != 5 {
		t.Fatalf("shown/total = %d/%d", shown, total)
	}
	if len(frames) != 5 {
		t.Fatal("the input slice was changed")
	}
}

func TestCapSeriesRanksByFiniteValuesOnly(t *testing.T) {
	frames := []datasource.Frame{
		routeFrame("/inf", datasource.Number(math.Inf(1)), 1.0),
		routeFrame("/neg", datasource.Number(math.Inf(-1)), math.Inf(-1)),
		routeFrame("/nan", datasource.Number(math.NaN()), math.NaN()),
		routeFrame("/raw", math.Inf(1), 2.0),
		routeFrame("/five", 5.0, nil),
	}
	kept, shown, total := CapSeries(frames, 3)
	if got := routeNames(kept); !slices.Equal(got, []string{"/inf", "/raw", "/five"}) {
		t.Fatalf("kept = %v", got)
	}
	if shown != 3 || total != 5 {
		t.Fatalf("shown/total = %d/%d", shown, total)
	}
}

func TestCapSeriesLeavesASmallResultAlone(t *testing.T) {
	frames := []datasource.Frame{routeFrame("/a", 1.0), routeFrame("/b", 2.0)}
	kept, shown, total := CapSeries(frames, 2)
	if len(kept) != 2 || shown != 2 || total != 2 {
		t.Fatalf("kept/shown/total = %d/%d/%d", len(kept), shown, total)
	}
}

func TestCapSeriesCountsEachValueFieldOfAWideFrame(t *testing.T) {
	wide := datasource.Frame{Fields: []datasource.Field{
		{Name: "time", Type: datasource.FieldTime, Values: []any{time.Unix(0, 0)}},
		{Name: "low", Type: datasource.FieldNumber, Values: []any{1.0}},
		{Name: "high", Type: datasource.FieldNumber, Values: []any{8.0}},
		{Name: "mid", Type: datasource.FieldNumber, Values: []any{4.0}},
	}}
	kept, shown, total := CapSeries([]datasource.Frame{wide}, 2)
	if len(kept) != 1 || len(kept[0].Fields) != 3 || kept[0].Fields[1].Name != "high" || kept[0].Fields[2].Name != "mid" {
		t.Fatalf("kept = %+v", kept)
	}
	if shown != 2 || total != 3 || len(wide.Fields) != 4 {
		t.Fatalf("shown/total/original = %d/%d/%d", shown, total, len(wide.Fields))
	}
}

func TestCapSeriesKeepsFramesThatAreNotSeries(t *testing.T) {
	table := datasource.Frame{Fields: []datasource.Field{{Name: "route", Type: datasource.FieldString, Values: []any{"/a"}}}}
	kept, _, total := CapSeries([]datasource.Frame{table, routeFrame("/a", 1.0), routeFrame("/b", 2.0)}, 1)
	if len(kept) != 2 || total != 2 || kept[0].Fields[0].Name != "route" || kept[1].Labels["route"] != "/b" {
		t.Fatalf("kept = %+v total=%d", kept, total)
	}
}

func TestShareSeriesSplitsTheLimitAmongQueries(t *testing.T) {
	for _, tc := range []struct {
		counts []int
		limit  int
		want   []int
	}{
		{counts: []int{10, 20}, limit: 50, want: []int{10, 20}},
		{counts: []int{40, 40, 40}, limit: 50, want: []int{17, 17, 16}},
		{counts: []int{3, 100, 30, 0}, limit: 50, want: []int{3, 24, 23, 0}},
		{counts: []int{2, 100, 8}, limit: 50, want: []int{2, 40, 8}},
		{counts: []int{5, 5, 5}, limit: 2, want: []int{1, 1, 0}},
		{counts: nil, limit: 50, want: []int{}},
	} {
		got := ShareSeries(tc.counts, tc.limit)
		if !slices.Equal(got, tc.want) {
			t.Errorf("ShareSeries(%v, %d) = %v, want %v", tc.counts, tc.limit, got, tc.want)
		}
	}
}

func TestCapSeriesRanksByThePeakAbsoluteValue(t *testing.T) {
	frames := []datasource.Frame{
		routeFrame("/up", 5.0, 6.0),
		routeFrame("/down", -3.0, -90.0),
		routeFrame("/flat", 0.0, nil),
		routeFrame("/tie", -6.0, 1.0),
	}
	kept, _, _ := CapSeries(frames, 2)
	if got := routeNames(kept); len(got) != 2 || got[0] != "/up" || got[1] != "/down" {
		t.Fatalf("kept = %v", got)
	}
	kept, _, _ = CapSeries(frames, 3)
	if got := routeNames(kept); len(got) != 3 || got[0] != "/up" || got[1] != "/down" || got[2] != "/tie" {
		t.Fatalf("kept = %v", got)
	}
}

func TestCapSeriesKeepsTiesInTheirOriginalOrder(t *testing.T) {
	frames := []datasource.Frame{routeFrame("/a", -4.0), routeFrame("/b", 4.0), routeFrame("/c", 4.0)}
	kept, _, _ := CapSeries(frames, 2)
	if got := routeNames(kept); len(got) != 2 || got[0] != "/a" || got[1] != "/b" {
		t.Fatalf("kept = %v", got)
	}
}
