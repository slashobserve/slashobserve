package signals

import (
	"testing"
	"time"
)

var (
	readTo  = time.Date(2026, 12, 3, 21, 19, 0, 0, time.UTC)
	readMid = readTo.Add(-time.Hour)
)

func hourReading(uid string, services ...ServiceReading) Reading {
	return Reading{Datasource: uid, Type: "prometheus", From: readMid.Add(-time.Hour), Mid: readMid, To: readTo, Services: services}
}

func steady(calls float64) Window { return Window{Calls: calls, P95Ms: 120, HasP95: true} }

func TestRankPutsTheBiggestMovesFirstAndDropsNoise(t *testing.T) {
	payments := ServiceReading{Service: "payments", Previous: Window{Calls: 6000, Errors: 600, P95Ms: 80, HasP95: true}, Current: Window{Calls: 6000, Errors: 3600, P95Ms: 85, HasP95: true}}
	checkout := ServiceReading{Service: "checkout", Previous: Window{Calls: 3600, P95Ms: 200, HasP95: true}, Current: Window{Calls: 3600, P95Ms: 360, HasP95: true}}
	frontend := ServiceReading{Service: "frontend", Previous: steady(36000), Current: steady(25200)}
	quiet := ServiceReading{Service: "quiet", Previous: Window{Calls: 20, Errors: 1}, Current: Window{Calls: 50, Errors: 4}}
	flat := ServiceReading{Service: "flat", Previous: steady(3600), Current: steady(3700)}

	moves := Rank([]Reading{hourReading("prom", frontend, quiet, checkout, flat, payments)}, 10)
	want := []struct {
		service string
		measure Measure
		change  string
	}{
		{"payments", MeasureErrors, "up 6x"},
		{"checkout", MeasureLatency, "up 1.8x"},
		{"frontend", MeasureRequests, "down 30%"},
	}
	if len(moves) != len(want) {
		t.Fatalf("moves = %+v", moves)
	}
	for i, w := range want {
		m := moves[i]
		if m.Service != w.service || m.Measure != w.measure || m.Change() != w.change || m.Datasource != "prom" {
			t.Errorf("move %d = %s %s %s on %s, want %s %s %s", i, m.Service, m.Measure, m.Change(), m.Datasource, w.service, w.measure, w.change)
		}
	}
	if got := moves[0]; got.Previous != 10 || got.Current != 60 || got.Factor != 6 {
		t.Errorf("payments errors per minute %v -> %v, factor %v", got.Previous, got.Current, got.Factor)
	}
	if got := moves[2]; got.Previous != 10 || got.Current != 7 {
		t.Errorf("frontend requests per second %v -> %v", got.Previous, got.Current)
	}
}

func TestRankCutsAtTheLimitAndTakesEachServiceOnceFromThePreferredReading(t *testing.T) {
	fromProm := ServiceReading{Service: "cart", Previous: Window{Calls: 1000, Errors: 0}, Current: Window{Calls: 1000, Errors: 100}}
	fromCH := ServiceReading{Service: "cart", Previous: Window{Calls: 1000, Errors: 0}, Current: Window{Calls: 1000, Errors: 900}}
	ch := hourReading("ch", fromCH)
	ch.Type = "clickhouse"
	moves := Rank([]Reading{hourReading("prom", fromProm), ch}, 10)
	if len(moves) != 1 || moves[0].Datasource != "prom" || moves[0].Current != 100.0/60 || !moves[0].New || moves[0].Change() != "new" {
		t.Fatalf("moves = %+v", moves)
	}
	many := hourReading("prom",
		ServiceReading{Service: "a", Previous: steady(1000), Current: steady(3000)},
		ServiceReading{Service: "b", Previous: steady(1000), Current: steady(2000)},
		ServiceReading{Service: "c", Previous: steady(1000), Current: steady(4000)},
	)
	if got := Rank([]Reading{many}, 2); len(got) != 2 || got[0].Service != "c" || got[1].Service != "a" {
		t.Errorf("cut = %+v", got)
	}
}

func TestRankKeepsAFallToZeroAndALatencyMoveOnlyWithEnoughCalls(t *testing.T) {
	stopped := ServiceReading{Service: "ad", Previous: Window{Calls: 600, Errors: 120}, Current: Window{Calls: 600}}
	thin := ServiceReading{Service: "email", Previous: Window{Calls: 40, P95Ms: 10, HasP95: true}, Current: Window{Calls: 40, P95Ms: 90, HasP95: true}}
	moves := Rank([]Reading{hourReading("prom", stopped, thin)}, 10)
	if len(moves) != 1 || moves[0].Service != "ad" || moves[0].Measure != MeasureErrors || moves[0].Change() != "down to 0" || moves[0].Direction != DirectionDown {
		t.Fatalf("moves = %+v", moves)
	}
}

func TestAnErrorRiseCarriesItsOnset(t *testing.T) {
	var steps []Step
	for i := range 30 {
		rate := 10.0
		if i >= 22 {
			rate = 100
		}
		steps = append(steps, Step{At: readMid.Add(time.Duration(i) * 2 * time.Minute), PerMinute: rate})
	}
	s := ServiceReading{Service: "payments", Previous: Window{Calls: 6000, Errors: 600}, Current: Window{Calls: 6000, Errors: 1320}, ErrorSteps: steps}
	moves := Rank([]Reading{hourReading("prom", s)}, 1)
	if len(moves) != 1 || moves[0].Since == nil || !moves[0].Since.Equal(readMid.Add(44*time.Minute)) {
		t.Fatalf("moves = %+v", moves)
	}
}

func TestOnsetNeedsARise(t *testing.T) {
	steps := []Step{{At: readMid, PerMinute: 50}}
	if _, ok := Onset(steps, 10, 5); ok {
		t.Error("a fall has an onset")
	}
	if _, ok := Onset(steps, 10, 200); ok {
		t.Error("an onset below the halfway mark")
	}
	if at, ok := Onset(steps, 10, 60); !ok || !at.Equal(readMid) {
		t.Errorf("onset = %v %v", at, ok)
	}
}

func TestChangeText(t *testing.T) {
	for _, tt := range []struct {
		direction string
		factor    float64
		isNew     bool
		want      string
	}{
		{DirectionUp, 6, false, "up 6x"},
		{DirectionUp, 1.8, false, "up 1.8x"},
		{DirectionUp, 2.04, false, "up 2x"},
		{DirectionUp, 1.3, false, "up 30%"},
		{DirectionUp, 14.6, false, "up 15x"},
		{DirectionDown, 0.7, false, "down 30%"},
		{DirectionDown, 0, false, "down to 0"},
		{DirectionUp, 0, true, "new"},
	} {
		if got := changeText(tt.direction, tt.factor, tt.isNew); got != tt.want {
			t.Errorf("changeText(%s, %v, %v) = %q, want %q", tt.direction, tt.factor, tt.isNew, got, tt.want)
		}
	}
}

func TestAnErrorMoveCarriesItsLatestStepsInOrder(t *testing.T) {
	var steps []Step
	for i := range MaxMovePoints + 5 {
		steps = append(steps, Step{At: readMid.Add(time.Duration(i) * time.Minute), PerMinute: float64(i) + 0.12345})
	}
	steps[0], steps[len(steps)-1] = steps[len(steps)-1], steps[0]
	s := ServiceReading{Service: "payments", Previous: Window{Calls: 6000, Errors: 60}, Current: Window{Calls: 6000, Errors: 1320}, ErrorSteps: steps}
	moves := Rank([]Reading{hourReading("prom", s)}, 1)
	if len(moves) != 1 || len(moves[0].Points) != MaxMovePoints {
		t.Fatalf("moves = %+v, want one move with %d points", moves, MaxMovePoints)
	}
	points := moves[0].Points
	if !points[0].At.Equal(readMid.Add(5*time.Minute)) || !points[MaxMovePoints-1].At.Equal(readMid.Add(time.Duration(MaxMovePoints+4)*time.Minute)) {
		t.Fatalf("points run %s to %s, want the latest %d in order", points[0].At, points[MaxMovePoints-1].At, MaxMovePoints)
	}
	out := moveOut(moves[0])
	if len(out.Points) != MaxMovePoints || out.Points[0].Value != 5.123 || out.Points[0].At != readMid.Add(5*time.Minute).Format(time.RFC3339) {
		t.Fatalf("json points = %+v", out.Points)
	}
	if steps[0].PerMinute != float64(MaxMovePoints+4)+0.12345 {
		t.Fatal("reading the points reordered the reading's own steps")
	}
}

func TestOnlyAnErrorMoveCarriesPoints(t *testing.T) {
	s := ServiceReading{Service: "checkout", Previous: Window{Calls: 6000, P95Ms: 100, HasP95: true}, Current: Window{Calls: 6000, P95Ms: 900, HasP95: true},
		ErrorSteps: []Step{{At: readMid, PerMinute: 1}}}
	moves := Rank([]Reading{hourReading("prom", s)}, 5)
	if len(moves) == 0 {
		t.Fatal("no move for a latency rise")
	}
	for _, m := range moves {
		if m.Measure != MeasureErrors && (len(m.Points) > 0 || moveOut(m).Points != nil) {
			t.Fatalf("a %s move carries points: %+v", m.Measure, m.Points)
		}
	}
}
