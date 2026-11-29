package db_test

import (
	"errors"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func tableCount(t *testing.T, database *dbtest.Database) int {
	t.Helper()
	var n int
	err := database.SQLDB(t).QueryRowContext(t.Context(),
		`SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p')`).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAnEmptyDatabaseMigrates(t *testing.T) {
	database := dbtest.NewUnmigrated(t)
	d, err := openWith(t, db.Config{URL: database.URL()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	applied, err := d.Migrate(t.Context())
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if len(applied) == 0 || applied[0].Version != 1 {
		t.Fatalf("Migrate applied %+v, want the baseline first", applied)
	}
}

func TestADatabaseWithAnOlderReleasesHistoryIsRefusedAndNothingIsApplied(t *testing.T) {
	database := dbtest.NewUnmigrated(t)
	database.Exec(t, `CREATE TABLE goose_db_version (id serial PRIMARY KEY, version_id bigint NOT NULL, is_applied boolean NOT NULL, tstamp timestamp NOT NULL DEFAULT now())`)
	database.Exec(t, `INSERT INTO goose_db_version (version_id, is_applied) VALUES (0, true), (91, true)`)
	before := tableCount(t, database)
	d, err := openWith(t, db.Config{URL: database.URL()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	applied, err := d.Migrate(t.Context())
	if !errors.Is(err, db.ErrNotUpgradable) || len(applied) != 0 {
		t.Fatalf("Migrate = %+v, %v, want ErrNotUpgradable and nothing applied", applied, err)
	}
	if after := tableCount(t, database); after != before {
		t.Fatalf("the database has %d tables after the refusal, want the %d it had", after, before)
	}
}

func TestADatabaseMigratedOnceMigratesAgainAsANoOp(t *testing.T) {
	database := dbtest.New(t)
	d, err := openWith(t, db.Config{URL: database.URL()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	applied, err := d.Migrate(t.Context())
	if err != nil || len(applied) != 0 {
		t.Fatalf("Migrate = %+v, %v, want nothing to do", applied, err)
	}
}

func TestAStrayOlderHistoryTableDoesNotLockOutAMigratedDatabase(t *testing.T) {
	database := dbtest.New(t)
	database.Exec(t, `CREATE TABLE goose_db_version (id serial PRIMARY KEY, version_id bigint NOT NULL, is_applied boolean NOT NULL, tstamp timestamp NOT NULL DEFAULT now())`)
	d, err := openWith(t, db.Config{URL: database.URL()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	applied, err := d.Migrate(t.Context())
	if err != nil || len(applied) != 0 {
		t.Fatalf("Migrate = %+v, %v, want nothing to do", applied, err)
	}
}
