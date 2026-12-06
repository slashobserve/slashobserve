package db_test

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const beforeActivityMigrations = 37

func seedActivityBeforeWorkspaces(t *testing.T, raw *dbtest.Database) (user string) {
	t.Helper()
	user = rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'ed', 'ed@example.com', 'Ed', 'editor', '{}') RETURNING id::text`)
	raw.Exec(t, `INSERT INTO activity (type, target_kind, target_id, actor_kind, actor_id, actor_name)
		VALUES ('user.invited', 'user', $1, 'user', $1, 'Ed')`, user)
	raw.Exec(t, `SELECT audit_events_add_partition(current_date)`)
	raw.Exec(t, `INSERT INTO audit_events (id, occurred_at, category, action, outcome, actor_kind, initiator, origin, server_id, server_version)
		VALUES (gen_random_uuid(), now(), 'system', 'server.start', 'success', 'system', 'system', 'job', 's1', 'v1')`)
	return user
}

func TestActivityOfAnOlderDatabaseKeepsItsFilesAndLandsInTheOneWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeActivityMigrations); err != nil {
		t.Fatal(err)
	}
	seedActivityBeforeWorkspaces(t, raw)

	files := `SELECT string_agg(relname || ':' || relfilenode, ',' ORDER BY relname) FROM pg_class WHERE relname = 'activity' OR relname ~ '^audit_events_[0-9]{8}$'`
	before := rawScalar[string](t, raw, files)
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := rawScalar[string](t, raw, files); after != before {
		t.Errorf("the migration rewrote a table: %s, then %s", before, after)
	}
	for _, table := range []string{"activity", "audit_events"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table+` WHERE workspace_id = $1`, workspace.DefaultID); n != 1 {
			t.Errorf("%s has %d rows in the one workspace, want 1", table, n)
		}
		if got := rawScalar[string](t, raw, `SELECT pg_get_expr(d.adbin, d.adrelid) FROM pg_attrdef d JOIN pg_attribute a ON a.attrelid = d.adrelid AND a.attnum = d.adnum WHERE d.adrelid = $1::regclass AND a.attname = 'workspace_id'`, table); !strings.Contains(got, "current_setting") {
			t.Errorf("the default of %s.workspace_id is %s, want the statement's workspace", table, got)
		}
	}
	for index, want := range map[string]string{
		"activity_workspace_id_seq_key": "UNIQUE INDEX activity_workspace_id_seq_key ON public.activity USING btree (workspace_id, seq)",
		"activity_position_ws_idx":      "(workspace_id, xid, seq)",
		"activity_inbox_ws_idx":         "(workspace_id, xid, seq) WHERE",
		"activity_created_ws_idx":       "(workspace_id, created_at)",
	} {
		if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef($1::regclass)`, index); !strings.Contains(got, want) {
			t.Errorf("%s is %s, want %s", index, got, want)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_index WHERE NOT indisvalid AND indrelid = 'activity'::regclass`); n != 0 {
		t.Errorf("%d invalid indexes on activity after the migration", n)
	}
}

func TestTakingTheActivityIndexesBackLeavesNoWorkspaceColumn(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	if err := db.MigrateDownTo(t.Context(), raw.DB, beforeActivityMigrations); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"activity", "audit_events"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_attribute WHERE attrelid = $1::regclass AND attname = 'workspace_id' AND NOT attisdropped`, table); n != 0 {
			t.Errorf("%s keeps workspace_id after the way back", table)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_indexes WHERE tablename = 'activity' AND (indexname LIKE '%\_ws\_idx' OR indexname = 'activity_workspace_id_seq_key')`); n != 0 {
		t.Errorf("%d workspace indexes are left on activity after the way back", n)
	}
}
