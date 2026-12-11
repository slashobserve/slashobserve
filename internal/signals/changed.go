package signals

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"golang.org/x/sync/errgroup"

	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/ttlcache"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const (
	DefaultChangedWindow = time.Hour
	MinChangedWindow     = 5 * time.Minute
	MaxChangedWindow     = 24 * time.Hour

	ChangedTTL      = 5 * time.Minute
	failedTTL       = time.Minute
	readingDeadline = 20 * time.Second
	changedDeadline = 20 * time.Second
	readingsMaxCost = 8 << 20
	readingCost     = 256

	MaxReadServices = 200
	onsetSteps      = 30
	minOnsetStep    = time.Minute
)

// readLimits bound every query Changed sends: one instant or range read per measure, under the same timeout as an agent's draft query.
var readLimits = datasource.Limits{Timeout: 15 * time.Second, MaxSeries: 2 * MaxReadServices, MaxPoints: 100_000, MaxRows: MaxReadServices * onsetSteps}

var (
	errNoSpanData   = errors.New("no span data")
	errUnsupported  = errors.New("unsupported datasource type")
	errNoSpanCounts = errors.New("the datasource answers no span counts by service")
	errNotSpanIndex = errors.New("the index holds no spans")
)

// unsupportedTexts say why a datasource is left out, as the unsupported code's message.
var unsupportedTexts = []struct {
	kind    error
	message string
}{
	{errNoSpanCounts, "Jaeger answers no span counts by service, so it is not read; read its span metrics from Prometheus instead"},
	{errNotSpanIndex, "The index is not configured as an index of Jaeger spans, so it holds no spans to compare"},
	{errUnsupported, "Changed reads span metrics and spans from Prometheus, ClickHouse, Tempo, and Elasticsearch or OpenSearch indices of Jaeger spans; this datasource is not read"},
}

type Reading struct {
	Datasource string
	Type       string
	Source     string
	From       time.Time
	Mid        time.Time
	To         time.Time
	ReadAt     time.Time
	Services   []ServiceReading
	Truncated  bool
	Rollouts   []Rollout
}

func (r Reading) Window() time.Duration { return r.To.Sub(r.Mid) }

type readFunc func(ctx context.Context, q querier, span readSpan) (Reading, error)

// querier runs one server-built query on one datasource, holding one of the server's shared upstream slots for it.
type querier struct {
	runner Runner
	in     datasource.Instance
}

func (q querier) instant(ctx context.Context, text string, rng datasource.TimeRange) ([]datasource.Frame, error) {
	release, err := q.runner.AcquireUpstreamBounded(ctx, q.in.UID)
	if err != nil {
		return nil, err
	}
	defer release()
	return q.in.Datasource.QueryInstant(ctx, datasource.Query{Text: text, Limits: readLimits}, rng)
}

func (q querier) series(ctx context.Context, text string, rng datasource.TimeRange, step time.Duration) ([]datasource.Frame, error) {
	release, err := q.runner.AcquireUpstreamBounded(ctx, q.in.UID)
	if err != nil {
		return nil, err
	}
	defer release()
	return q.in.Datasource.QueryRange(ctx, datasource.Query{Text: text, Limits: readLimits}, rng, step)
}

func (q querier) traceStats(ctx context.Context, req datasource.TraceStatsRequest) (datasource.TraceStats, error) {
	source, ok := q.in.Datasource.(datasource.TraceStatsSource)
	if !ok {
		return datasource.TraceStats{}, errUnsupported
	}
	release, err := q.runner.AcquireUpstreamBounded(ctx, q.in.UID)
	if err != nil {
		return datasource.TraceStats{}, err
	}
	defer release()
	return source.TraceStats(ctx, req)
}

type readSpan struct{ from, mid, to time.Time }

func (s readSpan) window() time.Duration { return s.to.Sub(s.mid) }

// onsetStep splits the current window into about 30 steps, never shorter than a minute, so a rate is read over enough scrapes.
func (s readSpan) onsetStep() time.Duration {
	return max((s.window() / onsetSteps).Truncate(time.Second), minOnsetStep)
}

var readers = map[string]readFunc{
	"prometheus":    readSpanMetrics,
	"clickhouse":    readOtelTraces,
	"tempo":         readTempoSpans,
	"elasticsearch": readSpanIndex,
	"opensearch":    readSpanIndex,
	"jaeger":        func(context.Context, querier, readSpan) (Reading, error) { return Reading{}, errNoSpanCounts },
}

var typePreference = []string{"prometheus", "clickhouse", "tempo", "elasticsearch", "opensearch"}

type readingKey struct {
	workspace  uuid.UUID
	datasource string
	window     time.Duration
	asOf       int64
}

type readingCaches struct {
	read    *ttlcache.Cache[readingKey, Reading]
	failed  *ttlcache.Cache[readingKey, error]
	flights *ttlcache.Group[Reading]
}

type ChangedRequest struct {
	Window      string
	Limit       int
	Services    []string
	Datasources []string
}

type ChangedAnswer struct {
	Window      time.Duration
	Moves       []Move
	Read        []Reading
	Unavailable []Unavailable
	Services    []string
	Rollouts    []Rollout
}

func (s *Service) Changed(ctx context.Context, req ChangedRequest) (ChangedAnswer, error) {
	window, err := parseWindow(req.Window, DefaultChangedWindow, MinChangedWindow, MaxChangedWindow)
	if err != nil {
		return ChangedAnswer{}, err
	}
	limit := req.Limit
	switch {
	case limit == 0:
		limit = DefaultMoves
	case limit < 1 || limit > MaxMoves:
		return ChangedAnswer{}, invalidf("limit must be between 1 and " + strconv.Itoa(MaxMoves))
	}
	ctx, cancel := context.WithTimeout(ctx, changedDeadline)
	defer cancel()
	readings, unavailable := s.readings(ctx, window, req.Datasources)
	answer := ChangedAnswer{Window: window, Read: readings, Unavailable: unavailable}
	for i := range readings {
		readings[i].Services = scoped(readings[i].Services, req.Services)
	}
	answer.Moves = Rank(readings, limit)
	answer.Rollouts = rollouts(readings, req.Services)
	return answer, nil
}

func scoped(services []ServiceReading, names []string) []ServiceReading {
	if len(names) == 0 {
		return services
	}
	return slices.DeleteFunc(slices.Clone(services), func(s ServiceReading) bool { return !slices.Contains(names, s.Service) })
}

// readings reads every visible datasource, or only those named, in the order Rank prefers: Prometheus span metrics, then ClickHouse, Tempo,
// Elasticsearch and OpenSearch spans, each by uid.
func (s *Service) readings(ctx context.Context, window time.Duration, only []string) ([]Reading, []Unavailable) {
	visible := s.deps.Datasources.Visible(ctx)
	if len(only) > 0 {
		visible = slices.DeleteFunc(visible, func(in datasource.Instance) bool { return !slices.Contains(only, in.UID) })
	}
	slices.SortStableFunc(visible, func(a, b datasource.Instance) int {
		return cmp.Or(cmp.Compare(preference(a.Datasource.Type()), preference(b.Datasource.Type())), cmp.Compare(a.UID, b.UID))
	})
	results := make([]Reading, len(visible))
	failures := make([]error, len(visible))
	var group errgroup.Group
	group.SetLimit(readConcurrency)
	now := s.now(ctx).Truncate(time.Minute)
	for i, in := range visible {
		group.Go(func() error {
			results[i], failures[i] = s.reading(ctx, in, window, now)
			return nil
		})
	}
	_ = group.Wait()
	var read []Reading
	unavailable := []Unavailable{}
	for i, in := range visible {
		switch {
		case failures[i] == nil:
			read = append(read, results[i])
		case unsupported(failures[i]) != "":
			unavailable = append(unavailable, Unavailable{Datasource: in.UID, Code: CodeUnsupported, Message: unsupported(failures[i])})
		case errors.Is(failures[i], errNoSpanData):
			unavailable = append(unavailable, Unavailable{Datasource: in.UID, Code: CodeNoSpanData, Message: "The datasource holds no span metrics or spans in this window"})
		default:
			unavailable = append(unavailable, unavailableOf(in.UID, "", failures[i]))
		}
	}
	if read == nil {
		read = []Reading{}
	}
	return read, unavailable
}

func unsupported(err error) string {
	for _, t := range unsupportedTexts {
		if errors.Is(err, t.kind) {
			return t.message
		}
	}
	return ""
}

func preference(datasourceType string) int {
	if i := slices.Index(typePreference, datasourceType); i >= 0 {
		return i
	}
	return len(typePreference)
}

func (s *Service) reading(ctx context.Context, in datasource.Instance, window time.Duration, now time.Time) (Reading, error) {
	read, ok := readers[in.Datasource.Type()]
	if !ok {
		return Reading{}, errUnsupported
	}
	ws, _ := workspace.From(ctx)
	key := readingKey{workspace: ws.ID, datasource: in.UID, window: window, asOf: pinned(ctx)}
	if cached, _, hit := s.caches.read.Get(key); hit {
		return cached, nil
	}
	if err, _, hit := s.caches.failed.Get(key); hit {
		return Reading{}, err
	}
	return s.caches.flights.Do(ctx, fmt.Sprint(key), func(ctx context.Context) (Reading, error) {
		if cached, _, hit := s.caches.read.Get(key); hit {
			return cached, nil
		}
		span := readSpan{from: now.Add(-2 * window), mid: now.Add(-window), to: now}
		out, err := read(ctx, querier{runner: s.deps.Runner, in: in}, span)
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				s.caches.failed.Put(key, err, readingCost)
			}
			return Reading{}, err
		}
		out.Datasource, out.Type = in.UID, in.Datasource.Type()
		out.From, out.Mid, out.To, out.ReadAt = span.from, span.mid, span.to, s.deps.Now().UTC()
		s.caches.read.Put(key, out, readingCost*int64(1+len(out.Services)))
		return out, nil
	})
}

func pinned(ctx context.Context) int64 {
	if at, ok := datasource.PinnedNow(ctx); ok {
		return at.UnixNano()
	}
	return 0
}
