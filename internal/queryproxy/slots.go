package queryproxy

import (
	"context"
	"maps"
	"slices"
	"sync"

	"golang.org/x/sync/semaphore"

	"github.com/slashobserve/slashobserve/internal/workspace"
)

const (
	DefaultMaxConcurrentQueries = 32
	maxUpstreamCalls            = 32
)

var defaultSlots = NewSlots(nil, nil)

type SlotUsage struct {
	Datasource string
	InUse      int
	Limit      int
}

type slotSpace struct {
	process *semaphore.Weighted

	mu     sync.Mutex
	totals map[string]int
	inUse  map[string]int
	freed  chan struct{}
}

func (sp *slotSpace) wakeLocked() {
	close(sp.freed)
	sp.freed = make(chan struct{})
}

type Slots struct {
	share  func(total int) int
	spaces *workspace.Keyed[*slotSpace]

	ownedMu sync.RWMutex
	owned   map[string]int
}

func NewSlots(totals map[string]int, share func(total int) int) *Slots {
	if share == nil {
		share = func(total int) int { return total }
	}
	return &Slots{
		share: share,
		owned: slotTotals(totals),
		spaces: workspace.NewKeyed(func() *slotSpace {
			return &slotSpace{process: semaphore.NewWeighted(maxUpstreamCalls), totals: map[string]int{}, inUse: map[string]int{}, freed: make(chan struct{})}
		}),
	}
}

func slotTotals(totals map[string]int) map[string]int {
	out := make(map[string]int, len(totals))
	maps.Copy(out, totals)
	return out
}

func WithSlots(s *Slots) RunnerOption {
	return func(r *Runner) { r.slots = s }
}

func (s *Slots) SetOwnedTotal(datasourceUID string, total int) {
	s.ownedMu.Lock()
	s.owned[datasourceUID] = total
	s.ownedMu.Unlock()
	s.spaces.Each(func(sp *slotSpace) {
		sp.mu.Lock()
		defer sp.mu.Unlock()
		sp.wakeLocked()
	})
}

func (s *Slots) SetTotal(ctx context.Context, datasourceUID string, total int) {
	sp := s.spaces.For(ctx)
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if total < 1 {
		delete(sp.totals, datasourceUID)
	} else {
		sp.totals[datasourceUID] = total
	}
	sp.wakeLocked()
}

func (s *Slots) limit(sp *slotSpace, datasourceUID string) int {
	total := sp.totals[datasourceUID]
	if total < 1 {
		s.ownedMu.RLock()
		total = s.owned[datasourceUID]
		s.ownedMu.RUnlock()
	}
	if total < 1 {
		total = DefaultMaxConcurrentQueries
	}
	return max(1, s.share(total))
}

func (s *Slots) Acquire(ctx context.Context, datasourceUID string) (release func(), err error) {
	sp := s.spaces.For(ctx)
	if err := s.takeDatasource(ctx, sp, datasourceUID); err != nil {
		return nil, err
	}
	if err := sp.process.Acquire(ctx, 1); err != nil {
		s.releaseDatasource(sp, datasourceUID)
		return nil, err
	}
	return func() {
		sp.process.Release(1)
		s.releaseDatasource(sp, datasourceUID)
	}, nil
}

func (s *Slots) takeDatasource(ctx context.Context, sp *slotSpace, datasourceUID string) error {
	for {
		sp.mu.Lock()
		if sp.inUse[datasourceUID] < s.limit(sp, datasourceUID) {
			sp.inUse[datasourceUID]++
			sp.mu.Unlock()
			return nil
		}
		freed := sp.freed
		sp.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-freed:
		}
	}
}

func (s *Slots) releaseDatasource(sp *slotSpace, datasourceUID string) {
	sp.mu.Lock()
	defer sp.mu.Unlock()
	if sp.inUse[datasourceUID]--; sp.inUse[datasourceUID] <= 0 {
		delete(sp.inUse, datasourceUID)
	}
	sp.wakeLocked()
}

func (s *Slots) Usage(ctx context.Context) []SlotUsage {
	sp := s.spaces.For(ctx)
	sp.mu.Lock()
	defer sp.mu.Unlock()
	uids := map[string]struct{}{}
	for uid := range sp.totals {
		uids[uid] = struct{}{}
	}
	s.ownedMu.RLock()
	for uid := range s.owned {
		uids[uid] = struct{}{}
	}
	s.ownedMu.RUnlock()
	for uid := range sp.inUse {
		uids[uid] = struct{}{}
	}
	usage := make([]SlotUsage, 0, len(uids))
	for _, uid := range slices.Sorted(maps.Keys(uids)) {
		usage = append(usage, SlotUsage{Datasource: uid, InUse: sp.inUse[uid], Limit: s.limit(sp, uid)})
	}
	return usage
}
