package revisions

import (
	"testing"
	"time"
)

func TestTheClaimSweepRunsAtMostOnceAnInterval(t *testing.T) {
	g := &sweepGate{every: 5 * time.Second}
	start := time.Unix(1_800_000_000, 0)
	if _, ok := g.take(start); !ok {
		t.Fatal("the first claim did not sweep")
	}
	if _, ok := g.take(start.Add(4 * time.Second)); ok {
		t.Fatal("a claim within the interval swept again")
	}
	if _, ok := g.take(start.Add(5 * time.Second)); !ok {
		t.Fatal("a claim after the interval did not sweep")
	}
}

func TestAFailedClaimSweepLetsTheNextClaimSweep(t *testing.T) {
	g := &sweepGate{every: 5 * time.Second}
	start := time.Unix(1_800_000_000, 0)
	undo, ok := g.take(start)
	if !ok {
		t.Fatal("the first claim did not sweep")
	}
	undo()
	if _, ok := g.take(start.Add(time.Second)); !ok {
		t.Fatal("the claim after a rolled back sweep did not sweep")
	}
}

func TestTheSweepJobResetsTheClaimSweepInterval(t *testing.T) {
	g := &sweepGate{every: 5 * time.Second}
	start := time.Unix(1_800_000_000, 0)
	g.swept(start)
	if _, ok := g.take(start.Add(time.Second)); ok {
		t.Fatal("a claim right after the sweep job swept again")
	}
}

func TestAZeroIntervalSweepsOnEveryClaim(t *testing.T) {
	g := &sweepGate{}
	now := time.Unix(1_800_000_000, 0)
	for range 3 {
		if _, ok := g.take(now); !ok {
			t.Fatal("a claim did not sweep with a zero interval")
		}
	}
}
