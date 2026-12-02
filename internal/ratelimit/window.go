package ratelimit

import (
	"net/netip"
	"sync"
	"time"
)

const maxKeys = 10000

type Window struct {
	mu      sync.Mutex
	limit   int
	share   func(total int) int
	window  time.Duration
	maxKeys int
	now     func() time.Time
	counts  map[string]int
	start   time.Time
}

func New(limit int, window time.Duration, share func(total int) int) *Window {
	if share == nil {
		share = func(total int) int { return total }
	}
	return &Window{limit: limit, share: share, window: window, maxKeys: maxKeys, now: time.Now, counts: map[string]int{}}
}

func (w *Window) Limit() int {
	return w.share(w.limit)
}

func (w *Window) Allow(key string) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	now := w.now()
	if w.start.IsZero() || now.Sub(w.start) >= w.window {
		w.counts = map[string]int{}
		w.start = now
	}
	n, seen := w.counts[key]
	if !seen && len(w.counts) >= w.maxKeys {
		// A full table passes new keys on to the overall limit, so many sources cannot lock every other one out.
		return true
	}
	if n >= w.share(w.limit) {
		return false
	}
	w.counts[key] = n + 1
	return true
}

func (w *Window) RetryAfterSeconds() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	left := w.start.Add(w.window).Sub(w.now())
	return max(1, int((left+time.Second-1)/time.Second))
}

type Gate struct {
	PerClient *Window
	Total     *Window
}

func (g Gate) Allow(client string) (refusedBy *Window) {
	if !g.PerClient.Allow(client) {
		return g.PerClient
	}
	if !g.Total.Allow("") {
		return g.Total
	}
	return nil
}

func ClientKey(addr netip.Addr) string {
	addr = addr.WithZone("").Unmap()
	if addr.Is6() {
		prefix, _ := addr.Prefix(64)
		return prefix.String()
	}
	return addr.String()
}
