package contract

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

var leftOutOfTheFixture = []string{
	"slashobserve_migrations", "instance", "workspaces", "jobs", "server_instances", "agent_workers",
	"audit_events", "install_audit_events", "sessions", "oauth_tokens", "cli_sessions",
}

const fixtureClock = "slashobserve.fixture_at"

var rowsFromTheOldSchema = map[string]string{
	"agents": " WHERE owner_id IS NOT NULL",
}

var columnsFromTheOldSchema = map[string]string{
	"dashboards.created_via": `CASE WHEN "created_via" = 'starter' THEN 'direct' ELSE "created_via" END AS "created_via"`,
}

const fixtureSchemaVersion = 54

func upgradedFixture(t *testing.T) *dbtest.Database {
	t.Helper()
	raw, err := os.ReadFile(fixturePath())
	if err != nil {
		t.Fatal(err)
	}
	return upgradedFrom(t, string(raw))
}

func upgradedFrom(t *testing.T, fixture string) *dbtest.Database {
	t.Helper()
	d := dbtest.NewAtVersion(t, fixtureSchemaVersion)
	loadFixture(t, d, fixture)
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatalf("migrate the fixture to the head: %v", err)
	}
	return d
}

func tablesAtFixtureVersion(t *testing.T) []fixtureTable {
	t.Helper()
	tables, err := fixtureTables(t.Context(), dbtest.NewAtVersion(t, fixtureSchemaVersion).SQLDB(t))
	if err != nil {
		t.Fatal(err)
	}
	return tables
}

func fixturePath() string {
	_, here, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(here), "..", "..", "db", "dbtest", "conversations_fixture.sql")
}

type fixtureTable struct {
	name    string
	columns []string
}

func fixtureTables(ctx context.Context, conn *sql.DB) ([]fixtureTable, error) {
	rows, err := conn.QueryContext(ctx, `
		SELECT c.relname, array_to_json(array_agg(a.attname ORDER BY a.attnum))::text
		FROM pg_class c
		JOIN pg_namespace ns ON ns.oid = c.relnamespace
		JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped AND a.attgenerated = ''
		WHERE ns.nspname = 'public' AND c.relkind IN ('r', 'p') AND NOT c.relispartition
		GROUP BY c.relname ORDER BY c.relname`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []fixtureTable
	for rows.Next() {
		var name, cols string
		if err := rows.Scan(&name, &cols); err != nil {
			return nil, err
		}
		if slices.Contains(leftOutOfTheFixture, name) {
			continue
		}
		t := fixtureTable{name: name}
		if err := json.Unmarshal([]byte(cols), &t.columns); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func selected(table string, columns []string) string {
	q := make([]string, len(columns))
	for i, c := range columns {
		q[i] = `"` + c + `"`
		if expr, ok := columnsFromTheOldSchema[table+"."+c]; ok {
			q[i] = expr
		}
	}
	return strings.Join(q, ", ")
}

func quoted(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = `"` + n + `"`
	}
	return strings.Join(q, ", ")
}

func dumpFixture(ctx context.Context, conn *sql.DB, atFixtureVersion []fixtureTable) (string, error) {
	current, err := fixtureTables(ctx, conn)
	if err != nil {
		return "", err
	}
	tables := keptAtFixtureVersion(atFixtureVersion, current)
	var at time.Time
	if err := conn.QueryRowContext(ctx, "SELECT now()").Scan(&at); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "SELECT set_config('%s', '%s', true);\n", fixtureClock, at.UTC().Format(time.RFC3339Nano))
	for _, t := range tables {
		var rows sql.NullString
		query := fmt.Sprintf(`SELECT '[' || E'\n' || string_agg(row_to_json(r)::text, E',\n' ORDER BY row_to_json(r)::text) || E'\n' || ']' FROM (SELECT %s FROM %q%s) r`, selected(t.name, t.columns), t.name, rowsFromTheOldSchema[t.name]) //nolint:gosec // table and column names come from the catalogue and are quoted
		if err := conn.QueryRowContext(ctx, query).Scan(&rows); err != nil {
			return "", fmt.Errorf("dump %s: %w", t.name, err)
		}
		if !rows.Valid {
			continue
		}
		if strings.Contains(rows.String, "$fixture$") {
			return "", fmt.Errorf("dump %s: the rows hold the quote tag", t.name)
		}
		fmt.Fprintf(&b, "DELETE FROM %q;\n", t.name)
		fmt.Fprintf(&b, "INSERT INTO %q (%s) OVERRIDING SYSTEM VALUE SELECT %s FROM json_populate_recordset(NULL::%q, $fixture$%s$fixture$);\n",
			t.name, quoted(t.columns), quoted(t.columns), t.name, rows.String)
	}
	return b.String(), nil
}

func keptAtFixtureVersion(atFixtureVersion, current []fixtureTable) []fixtureTable {
	var kept []fixtureTable
	for _, old := range atFixtureVersion {
		i := slices.IndexFunc(current, func(c fixtureTable) bool { return c.name == old.name })
		if i < 0 {
			continue
		}
		columns := slices.DeleteFunc(slices.Clone(old.columns), func(c string) bool { return !slices.Contains(current[i].columns, c) })
		kept = append(kept, fixtureTable{name: old.name, columns: columns})
	}
	return kept
}

func loadFixture(t *testing.T, d *dbtest.Database, fixture string) {
	t.Helper()
	ctx := t.Context()
	conn := d.SQLDB(t)
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SET LOCAL session_replication_role = replica"); err != nil {
		t.Fatal(err)
	}
	for stmt := range strings.SplitSeq(strings.TrimSpace(fixture), ";\n") {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("load the fixture: %v in %.200s", err, stmt)
		}
	}
	if _, err := tx.ExecContext(ctx, rebaseFixture); err != nil {
		t.Fatalf("rebase the fixture: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

const rebaseFixture = `DO $rebase$
DECLARE
  shift interval := now() - current_setting('slashobserve.fixture_at')::timestamptz;
  tab record;
  seq record;
BEGIN
  FOR tab IN
    SELECT c.relname AS name, string_agg(
      CASE format_type(a.atttypid, a.atttypmod)
        WHEN 'xid8' THEN format('%1$I = CASE WHEN %1$I IS NULL THEN NULL ELSE pg_current_xact_id() END', a.attname)
        ELSE format('%1$I = CASE WHEN %1$I < now() + interval ''1000 years'' THEN %1$I + $1 ELSE %1$I END', a.attname)
      END, ', ') AS assignments
    FROM pg_class c
    JOIN pg_namespace ns ON ns.oid = c.relnamespace
    JOIN pg_attribute a ON a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped AND a.attgenerated = ''
    WHERE ns.nspname = 'public' AND c.relkind IN ('r', 'p') AND NOT c.relispartition
      AND format_type(a.atttypid, a.atttypmod) IN ('timestamp with time zone', 'xid8')
    GROUP BY c.relname
  LOOP
    EXECUTE format('UPDATE %I SET %s', tab.name, tab.assignments) USING shift;
  END LOOP;
  FOR seq IN
    SELECT s.relname AS seq, t.relname AS tab, a.attname AS name
    FROM pg_depend dep
    JOIN pg_class s ON s.oid = dep.objid AND s.relkind = 'S'
    JOIN pg_class t ON t.oid = dep.refobjid
    JOIN pg_attribute a ON a.attrelid = t.oid AND a.attnum = dep.refobjsubid
  LOOP
    EXECUTE format('SELECT setval(%L, greatest((SELECT max(%I) FROM %I), 1))', seq.seq, seq.name, seq.tab);
  END LOOP;
END
$rebase$`
