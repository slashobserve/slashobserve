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

func quoted(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = `"` + n + `"`
	}
	return strings.Join(q, ", ")
}

func dumpFixture(ctx context.Context, conn *sql.DB) (string, error) {
	tables, err := fixtureTables(ctx, conn)
	if err != nil {
		return "", err
	}
	var at time.Time
	if err := conn.QueryRowContext(ctx, "SELECT now()").Scan(&at); err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "SELECT set_config('%s', '%s', true);\n", fixtureClock, at.UTC().Format(time.RFC3339Nano))
	for _, t := range tables {
		var rows sql.NullString
		query := fmt.Sprintf(`SELECT '[' || E'\n' || string_agg(row_to_json(r)::text, E',\n' ORDER BY row_to_json(r)::text) || E'\n' || ']' FROM (SELECT %s FROM %q) r`, quoted(t.columns), t.name) //nolint:gosec // table and column names come from the catalogue and are quoted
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

func loadFixture(t *testing.T, d *dbtest.Database) {
	t.Helper()
	raw, err := os.ReadFile(fixturePath())
	if err != nil {
		t.Fatal(err)
	}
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
	for stmt := range strings.SplitSeq(strings.TrimSpace(string(raw)), ";\n") {
		if _, err := tx.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("load the fixture: %v in %.200s", err, stmt)
		}
	}
	if _, err := tx.ExecContext(ctx, rebaseFixture); err != nil {
		t.Fatalf("rebase the fixture: %v", err)
	}
	if _, err := tx.ExecContext(ctx, fixtureMarksAsPersonState); err != nil {
		t.Fatalf("move the fixture's marks to person state: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

const fixtureMarksAsPersonState = `
INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id, created_at, updated_at)
SELECT workspace_id, user_id, 'star', 'dashboard', dashboard_id, starred_at, starred_at FROM dashboard_stars ON CONFLICT DO NOTHING;
INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id, created_at, updated_at)
SELECT workspace_id, user_id, 'home', 'dashboard', dashboard_id, set_at, set_at FROM home_dashboards ON CONFLICT DO NOTHING;
INSERT INTO person_state (workspace_id, user_id, kind, seq, unread, done, created_at, updated_at)
SELECT workspace_id, user_id, 'inbox_item', seq, unread, done, updated_at, updated_at FROM inbox_item_states ON CONFLICT DO NOTHING;
INSERT INTO person_state (workspace_id, user_id, kind, read_xid, read_seq, created_at, updated_at)
SELECT workspace_id, user_id, 'inbox_cursor', read_xid, read_seq, updated_at, updated_at FROM inbox_cursors ON CONFLICT DO NOTHING;
INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id, read_at, created_at, updated_at)
SELECT workspace_id, user_id, 'read', 'thread', thread_id, read_at, read_at, read_at FROM thread_reads ON CONFLICT DO NOTHING`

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
