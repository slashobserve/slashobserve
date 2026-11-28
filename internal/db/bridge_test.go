package db_test

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

// testdata/v0.1.5.sql.gz is a pg_dump of a database migrated by v0.1.5 (migration 91), with one folder, dashboard,
// version, observation, block, thread, message and activity row added.
func loadV015(t *testing.T) *dbtest.Database {
	t.Helper()
	file, err := os.Open("testdata/v0.1.5.sql.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	unzipped, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	script, err := io.ReadAll(unzipped)
	if err != nil {
		t.Fatal(err)
	}
	database := dbtest.NewUnmigrated(t)
	conn, err := pgx.Connect(t.Context(), database.URL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(t.Context())) }()
	if _, err := conn.Exec(t.Context(), string(script)); err != nil {
		t.Fatalf("load the v0.1.5 database: %v", err)
	}
	return database
}

func migrate(t *testing.T, database *dbtest.Database) ([]db.AppliedMigration, error) {
	t.Helper()
	d, err := openWith(t, db.Config{URL: database.URL()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return d.Migrate(t.Context())
}

// The comparison leaves out the migration tables and the daily audit partitions, whose names are dates.
const schemaQuery = `
WITH rels AS (
  SELECT c.oid, c.relname, c.relkind FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
  WHERE n.nspname = 'public' AND c.relname !~ '^audit_events_[0-9]{8}'
    AND c.relname !~ '^(slashobserve_migrations|goose_db_version)'
)
SELECT line FROM (
  SELECT 'column ' || r.relname || ' ' || row_number() OVER (PARTITION BY r.relname ORDER BY a.attnum) || ' ' ||
    a.attname || ' ' || format_type(a.atttypid, a.atttypmod) || CASE WHEN a.attnotnull THEN ' not null' ELSE '' END ||
    coalesce(' default ' || pg_get_expr(d.adbin, d.adrelid), '') || ' identity:' || a.attidentity::text || ' generated:' || a.attgenerated::text AS line
  FROM rels r JOIN pg_attribute a ON a.attrelid = r.oid AND a.attnum > 0 AND NOT a.attisdropped
  LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
  WHERE r.relkind IN ('r', 'p', 'v', 'm')
  UNION ALL
  SELECT 'relation ' || relname || ' ' || relkind::text FROM rels
  UNION ALL
  SELECT 'constraint ' || r.relname || ' ' || con.conname || ' ' || pg_get_constraintdef(con.oid)
  FROM pg_constraint con JOIN rels r ON r.oid = con.conrelid
  UNION ALL
  SELECT 'index ' || pg_get_indexdef(i.indexrelid) FROM pg_index i JOIN rels r ON r.oid = i.indrelid
  UNION ALL
  SELECT 'partition key ' || r.relname || ' ' || pg_get_partkeydef(r.oid) FROM rels r WHERE r.relkind = 'p'
  UNION ALL
  SELECT 'function ' || pg_get_functiondef(p.oid) FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
  WHERE n.nspname = 'public' AND p.prokind IN ('f', 'p')
  UNION ALL
  SELECT 'trigger ' || pg_get_triggerdef(t.oid) FROM pg_trigger t JOIN rels r ON r.oid = t.tgrelid WHERE NOT t.tgisinternal
  UNION ALL
  SELECT 'view ' || r.relname || ' ' || pg_get_viewdef(r.oid) FROM rels r WHERE r.relkind IN ('v', 'm')
  UNION ALL
  SELECT 'policy ' || r.relname || ' ' || pol.polname || ' ' || coalesce(pg_get_expr(pol.polqual, pol.polrelid), '')
  FROM pg_policy pol JOIN rels r ON r.oid = pol.polrelid
  UNION ALL
  SELECT 'type ' || t.typname || ' ' || t.typtype::text || ' ' ||
    coalesce((SELECT string_agg(e.enumlabel, ',' ORDER BY e.enumsortorder) FROM pg_enum e WHERE e.enumtypid = t.oid), '')
  FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
  WHERE n.nspname = 'public' AND t.typtype IN ('e', 'd', 'c') AND NOT EXISTS (SELECT 1 FROM pg_class c WHERE c.reltype = t.oid)
  UNION ALL
  SELECT 'extension ' || extname FROM pg_extension
) lines ORDER BY line`

func schemaOf(t *testing.T, database *dbtest.Database) []string {
	t.Helper()
	rows, err := database.SQLDB(t).QueryContext(t.Context(), schemaQuery)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var lines []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return lines
}

func requireSameSchema(t *testing.T, got, want *dbtest.Database) {
	t.Helper()
	have, expected := schemaOf(t, got), schemaOf(t, want)
	seen := make(map[string]int, len(expected))
	for _, line := range expected {
		seen[line]++
	}
	for _, line := range have {
		seen[line]--
	}
	var diff []string
	for line, n := range seen {
		switch {
		case n > 0:
			diff = append(diff, "missing: "+line)
		case n < 0:
			diff = append(diff, "extra:   "+line)
		}
	}
	if len(diff) > 0 {
		t.Fatalf("the upgraded schema differs from a new database's (%d lines):\n%s", len(diff), strings.Join(diff, "\n"))
	}
}

func requireHistoryAtBaseline(t *testing.T, database *dbtest.Database, fresh *dbtest.Database) {
	t.Helper()
	versions := func(of *dbtest.Database) string {
		var list string
		err := of.SQLDB(t).QueryRowContext(t.Context(),
			`SELECT string_agg(version_id::text, ',' ORDER BY version_id) FROM slashobserve_migrations`).Scan(&list)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	if got, want := versions(database), versions(fresh); got != want {
		t.Fatalf("recorded migrations = %s, want %s", got, want)
	}
	var legacy bool
	if err := database.SQLDB(t).QueryRowContext(t.Context(), `SELECT to_regclass('goose_db_version') IS NOT NULL`).Scan(&legacy); err != nil {
		t.Fatal(err)
	}
	if legacy {
		t.Fatal("goose_db_version is still there after the upgrade")
	}
}

func TestA015DatabaseUpgradesInPlaceAndKeepsItsData(t *testing.T) {
	legacy := loadV015(t)
	d, err := openWith(t, db.Config{URL: legacy.URL()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := d.CheckMigrations(t.Context()); !errors.Is(err, db.ErrMigrationsPending) {
		t.Fatalf("CheckMigrations before the upgrade = %v, want ErrMigrationsPending", err)
	}
	applied, err := d.Migrate(t.Context())
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	if len(applied) == 0 || applied[0].Version != 2 {
		t.Fatalf("applied = %+v, want the migrations after the baseline", applied)
	}
	fresh := dbtest.New(t)
	requireSameSchema(t, legacy, fresh)
	requireHistoryAtBaseline(t, legacy, fresh)

	var kept string
	err = legacy.SQLDB(t).QueryRowContext(t.Context(), `
		SELECT f.title || '|' || d.title || '|' || (v.spec->>'title') || '|' || o.title || '|' || (b.body->>'text') || '|' ||
			m.body || '|' || (SELECT count(*) FROM activity WHERE target_id = d.id)
		FROM dashboards d
		JOIN folders f ON f.id = d.folder_id
		JOIN dashboard_versions v ON v.dashboard_id = d.id AND v.version = 1
		JOIN observations o ON o.folder_id = f.id
		JOIN observation_blocks b ON b.observation_id = o.id
		JOIN threads th ON th.dashboard_id = d.id
		JOIN thread_messages m ON m.thread_id = th.id
		WHERE d.id = '33333333-3333-4333-8333-333333333333'`).Scan(&kept)
	if err != nil {
		t.Fatalf("read the v0.1.5 rows after the upgrade: %v", err)
	}
	if want := "Payments|Checkout|Checkout|Slow checkout after the deploy|p99 doubled at 14:02|Why did this drop?|1"; kept != want {
		t.Fatalf("rows after the upgrade = %q, want %q", kept, want)
	}

	again, err := d.Migrate(t.Context())
	if err != nil || len(again) != 0 {
		t.Fatalf("second Migrate = %+v, %v, want nothing to do", again, err)
	}
}

func TestADatabaseBetween015AndTheBaselineUpgradesTheRest(t *testing.T) {
	legacy := loadV015(t)
	d, err := openWith(t, db.Config{URL: legacy.URL()})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := db.BridgeTo(t.Context(), d, 100); err != nil {
		t.Fatalf("migrate the 0.1.x history to 100: %v", err)
	}
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	fresh := dbtest.New(t)
	requireSameSchema(t, legacy, fresh)
	requireHistoryAtBaseline(t, legacy, fresh)
}

func TestADatabaseFromBefore015IsRefused(t *testing.T) {
	legacy := loadV015(t)
	legacy.Exec(t, `DELETE FROM goose_db_version WHERE version_id = 91`)
	if _, err := migrate(t, legacy); !errors.Is(err, db.ErrBeforeV015) {
		t.Fatalf("Migrate = %v, want ErrBeforeV015", err)
	}
	var version int64
	if err := legacy.SQLDB(t).QueryRowContext(t.Context(), `SELECT max(version_id) FROM goose_db_version`).Scan(&version); err != nil {
		t.Fatalf("the 0.1.x history after the refusal: %v", err)
	}
	if version != 90 {
		t.Fatalf("0.1.x version after the refusal = %d, want 90 untouched", version)
	}
}

func TestADatabaseMigratedBeforeTheHistoryTableMovedKeepsItsHistory(t *testing.T) {
	database := dbtest.New(t)
	database.Exec(t, `ALTER TABLE slashobserve_migrations RENAME TO goose_db_version`)
	database.Exec(t, `ALTER SEQUENCE slashobserve_migrations_id_seq RENAME TO goose_db_version_id_seq`)
	database.Exec(t, `ALTER INDEX slashobserve_migrations_pkey RENAME TO goose_db_version_pkey`)
	applied, err := migrate(t, database)
	if err != nil || len(applied) != 0 {
		t.Fatalf("Migrate = %+v, %v, want nothing to do", applied, err)
	}
	requireHistoryAtBaseline(t, database, dbtest.New(t))
}

func TestServersStartingTogetherUpgradeA015DatabaseOnce(t *testing.T) {
	legacy := loadV015(t)
	var wg sync.WaitGroup
	errs := make([]error, 2)
	servers := make([]*db.DB, 2)
	for i := range servers {
		d, err := openWith(t, db.Config{URL: legacy.URL()})
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		servers[i] = d
	}
	for i, d := range servers {
		wg.Go(func() {
			_, errs[i] = d.Migrate(t.Context())
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatalf("Migrate: %v", err)
		}
	}
	requireHistoryAtBaseline(t, legacy, dbtest.New(t))
}
