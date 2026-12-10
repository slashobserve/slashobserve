package runevents

import (
	"errors"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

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

func holdRunsRowExclusive(t *testing.T, d *dbtest.Database) {
	t.Helper()
	tx, err := d.SQLDB(t).BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback() })
	if _, err := tx.ExecContext(t.Context(), "UPDATE runs SET state = state"); err != nil {
		t.Fatal(err)
	}
}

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

func TestTheJobCreatesAMonthThatIsMissing(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	next := monthStart(time.Now()).AddDate(0, 1, 0)
	d.Exec(t, "DROP TABLE "+name(next))
	if slices.Contains(partitionNames(t, d), name(next)) {
		t.Fatal("the month is still attached after it was dropped")
	}
	if err := New(d.DB).Job()(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(partitionNames(t, d), name(next)) {
		t.Errorf("%s was not created", name(next))
	}
}

func TestABusyRunsTableFailsTheJobAfterTheLockTimeout(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	holdRunsRowExclusive(t, d)

	began := time.Now()
	err := New(d.DB).Job()(t.Context())
	took := time.Since(began)

	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "55P03" {
		t.Fatalf("err = %v, want a lock timeout (55P03)", err)
	}
	if took < time.Second || took > 10*time.Second {
		t.Errorf("the job gave up after %v, want about %s", took, attachLockTimeout)
	}
}

func TestMonthStartIsTheFirstOfTheMonthInUTC(t *testing.T) {
	t.Parallel()
	in := time.Date(2026, 12, 31, 23, 30, 0, 0, time.FixedZone("x", -5*3600))
	if got := monthStart(in); !got.Equal(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("monthStart = %v", got)
	}
}
