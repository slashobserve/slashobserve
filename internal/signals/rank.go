package signals

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"time"
)

type Measure string

const (
	MeasureErrors   Measure = "errors_per_minute"
	MeasureLatency  Measure = "p95_latency_ms"
	MeasureRequests Measure = "requests_per_second"
)

var measureOrder = []Measure{MeasureErrors, MeasureLatency, MeasureRequests}

var measureLabels = map[Measure]string{
	MeasureErrors:   "errors per minute",
	MeasureLatency:  "p95 latency",
	MeasureRequests: "requests per second",
}

func (m Measure) Label() string { return measureLabels[m] }

// The floors keep noise out: a move is reported only when the busier window holds enough calls or errors,
// and only when the change, smoothed by a few calls or errors on both sides, passes the measure's factor.
const (
	minRequestCalls  = 60
	requestSmoothing = 10
	minRequestFactor = 1.25
	minErrorCount    = 10
	errorSmoothing   = 5
	minErrorFactor   = 2
	minLatencyCalls  = 50
	minLatencyMs     = 1
	minLatencyFactor = 1.5
	DefaultMoves     = 5
	MaxMoves         = 20
	DirectionUp      = "up"
	DirectionDown    = "down"
)

type Window struct {
	Calls  float64
	Errors float64
	P95Ms  float64
	HasP95 bool
}

type Step struct {
	At        time.Time
	PerMinute float64
}

type ServiceReading struct {
	Service    string
	Current    Window
	Previous   Window
	ErrorSteps []Step
}

type Move struct {
	Service    string
	Measure    Measure
	Datasource string
	Previous   float64
	Current    float64
	Factor     float64
	New        bool
	Direction  string
	Since      *time.Time
	Points     []Step

	score float64
}

const MaxMovePoints = onsetSteps

func movePoints(steps []Step) []Step {
	points := slices.SortedStableFunc(slices.Values(steps), func(a, b Step) int { return a.At.Compare(b.At) })
	if len(points) > MaxMovePoints {
		points = points[len(points)-MaxMovePoints:]
	}
	return points
}

func (m Move) Change() string { return changeText(m.Direction, m.Factor, m.New) }

// Rank returns the biggest moves of every service across readings, each service and measure taken once from the first reading that has it, so callers order readings by preference.
func Rank(readings []Reading, limit int) []Move {
	seen := map[string]bool{}
	var moves []Move
	for _, r := range readings {
		minutes := r.Window().Minutes()
		for _, s := range r.Services {
			for _, m := range movesOf(s, minutes) {
				key := s.Service + "\x00" + string(m.Measure)
				if seen[key] {
					continue
				}
				seen[key] = true
				if m.score == 0 {
					continue
				}
				m.Datasource = r.Datasource
				moves = append(moves, m)
			}
		}
	}
	slices.SortFunc(moves, func(a, b Move) int {
		return cmp.Or(
			cmp.Compare(b.score, a.score),
			cmp.Compare(slices.Index(measureOrder, a.Measure), slices.Index(measureOrder, b.Measure)),
			cmp.Compare(a.Service, b.Service),
		)
	})
	if len(moves) > limit {
		moves = moves[:limit]
	}
	return moves
}

// movesOf returns one move per measure the reading can speak to; a move with a zero score did not pass its floors.
func movesOf(s ServiceReading, minutes float64) []Move {
	if minutes <= 0 {
		return nil
	}
	var out []Move
	for _, read := range []func(ServiceReading, float64) (Move, bool){requestMove, errorMove, latencyMove} {
		if m, ok := read(s, minutes); ok {
			out = append(out, m)
		}
	}
	return out
}

func requestMove(s ServiceReading, minutes float64) (Move, bool) {
	cur, prev := s.Current.Calls, s.Previous.Calls
	if cur <= 0 && prev <= 0 {
		return Move{}, false
	}
	m := Move{Service: s.Service, Measure: MeasureRequests, Previous: prev / minutes / 60, Current: cur / minutes / 60}
	if max(cur, prev) >= minRequestCalls {
		m.score = scored(cur, prev, requestSmoothing, minRequestFactor)
	}
	return m.withFactor(), true
}

func errorMove(s ServiceReading, minutes float64) (Move, bool) {
	cur, prev := s.Current.Errors, s.Previous.Errors
	if cur <= 0 && prev <= 0 {
		return Move{}, false
	}
	m := Move{Service: s.Service, Measure: MeasureErrors, Previous: prev / minutes, Current: cur / minutes}
	if max(cur, prev) >= minErrorCount {
		m.score = scored(cur, prev, errorSmoothing, minErrorFactor)
	}
	m = m.withFactor()
	m.Points = movePoints(s.ErrorSteps)
	if m.score > 0 && m.Direction == DirectionUp {
		if at, ok := Onset(s.ErrorSteps, m.Previous, m.Current); ok {
			m.Since = &at
		}
	}
	return m, true
}

func latencyMove(s ServiceReading, _ float64) (Move, bool) {
	cur, prev := s.Current, s.Previous
	if !measured(cur) || !measured(prev) {
		return Move{}, false
	}
	m := Move{Service: s.Service, Measure: MeasureLatency, Previous: prev.P95Ms, Current: cur.P95Ms}
	if min(cur.Calls, prev.Calls) >= minLatencyCalls && max(cur.P95Ms, prev.P95Ms) >= minLatencyMs {
		m.score = scored(cur.P95Ms, prev.P95Ms, 0, minLatencyFactor)
	}
	return m.withFactor(), true
}

func measured(w Window) bool { return w.HasP95 && finite(w.P95Ms) && w.P95Ms > 0 }

func scored(current, previous, smoothing, minFactor float64) float64 {
	ratio := (current + smoothing) / (previous + smoothing)
	if ratio <= 0 || !finite(ratio) {
		return 0
	}
	size := math.Abs(math.Log(ratio))
	if size < math.Log(minFactor) {
		return 0
	}
	return size
}

func (m Move) withFactor() Move {
	m.Direction = DirectionUp
	if m.Current < m.Previous {
		m.Direction = DirectionDown
	}
	if m.Previous == 0 {
		m.New = true
		return m
	}
	m.Factor = m.Current / m.Previous
	return m
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Onset is the first step of the current window whose rate reached halfway from the previous window's rate to the current window's.
func Onset(steps []Step, previous, current float64) (time.Time, bool) {
	if current <= previous {
		return time.Time{}, false
	}
	threshold := previous + (current-previous)/2
	for _, s := range steps {
		if finite(s.PerMinute) && s.PerMinute >= threshold {
			return s.At, true
		}
	}
	return time.Time{}, false
}

// changeText says a move the way the chat shows it: "up 6x", "up 1.8x", "up 30%", "down 30%", "new" or "down to 0".
func changeText(direction string, factor float64, isNew bool) string {
	switch {
	case isNew:
		return "new"
	case direction == DirectionDown && factor <= 0:
		return "down to 0"
	case direction == DirectionDown:
		return "down " + strconv.Itoa(int(math.Round((1-factor)*100))) + "%"
	case factor < 1.5:
		return "up " + strconv.Itoa(int(math.Round((factor-1)*100))) + "%"
	case factor < 10:
		return "up " + strconv.FormatFloat(math.Round(factor*10)/10, 'f', -1, 64) + "x"
	}
	return "up " + strconv.FormatFloat(math.Round(factor), 'f', -1, 64) + "x"
}
