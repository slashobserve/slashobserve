package db_test

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const beforeVerification = 98

func TestTheUpgradeStopsWithTheProblemsWhenTheBackfillLeftARowBehind(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeVerification); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, `INSERT INTO audit_export_cursor (xid, seq, occurred_at) VALUES ('5'::xid8, 3, now())`)

	_, err := d.Migrate(t.Context())
	if err == nil || !strings.Contains(err.Error(), "the v0.1.8 backfill left rows behind") || !strings.Contains(err.Error(), "the audit export job state is behind audit_export_cursor") {
		t.Fatalf("migrating over a cursor the job state does not hold = %v, want the problem named", err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_proc WHERE proname = 'schema_problems'`); n != 0 {
		t.Error("the failed verification left its function behind")
	}

	raw.Exec(t, `INSERT INTO jobs (name, every_seconds, next_run_at, state) VALUES ('audit_export', 600, now(), '{"xid": "5", "seq": 3}')`)
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatalf("migrating once the job state holds the cursor: %v", err)
	}
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM schema_problems()`); got != 0 {
		t.Errorf("%d problems after the repair", got)
	}
}

func TestAnInstallWithNothingToCopyPassesTheVerification(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM schema_problems()`); got != 0 {
		t.Errorf("%d problems on an empty install", got)
	}
}
