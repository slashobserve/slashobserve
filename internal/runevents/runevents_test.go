package runevents

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

func partitionNames(t *testing.T, d *dbtest.Database) []string {
	t.Helper()
	names, err := d.Queries().ListRunEventsPartitions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func name(month time.Time) string { return "run_events_" + month.Format("200601") }

func TestThePartitionJobKeepsMonthsAheadAndIsIdempotent(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	p := New(d.DB)
	p.now = func() time.Time { return time.Date(2031, 1, 20, 0, 0, 0, 0, time.UTC) }
	for range 2 {
		if err := p.Job()(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	got := partitionNames(t, d)
	for _, month := range []string{"203101", "203102", "203103", "203104"} {
		if !slices.Contains(got, "run_events_"+month) {
			t.Errorf("run_events_%s is missing: %v", month, got)
		}
	}
	if slices.Contains(got, "run_events_203105") {
		t.Errorf("a month past the months ahead was created: %v", got)
	}
}

func TestTheCurrentMonthHasAPartitionAfterTheJob(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	if err := New(d.DB).Job()(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(partitionNames(t, d), name(monthStart(time.Now()))) {
		t.Error("the current month has no partition")
	}
}

func TestMonthStartIsTheFirstOfTheMonthInUTC(t *testing.T) {
	t.Parallel()
	in := time.Date(2026, 12, 31, 23, 30, 0, 0, time.FixedZone("x", -5*3600))
	if got := monthStart(in); !got.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("monthStart = %v", got)
	}
}
