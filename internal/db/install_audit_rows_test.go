package db_test

import (
	"io/fs"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func installAuditRowsVersion(t *testing.T) int64 {
	t.Helper()
	matches, err := fs.Glob(os.DirFS("migrations"), "*_install_audit_rows_in_audit_events.sql")
	if err != nil || len(matches) != 1 {
		t.Fatalf("the install audit migration: %v %v", matches, err)
	}
	v, err := strconv.ParseInt(strings.SplitN(matches[0], "_", 2)[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

const installRow = `INSERT INTO install_audit_events (id, occurred_at, category, action, outcome, actor_kind, actor_name, initiator, origin, target_name, data, server_id, server_version)
	VALUES ($1, $2, 'admin', $3, 'success', 'user', 'Ada', 'person', 'web', $4, '{"slug": "pay"}', 's1', 'v1')`

func TestInstallAuditRowsMoveIntoAuditEventsOnceAndDownMovesThemBack(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	version := installAuditRowsVersion(t)
	if err := db.MigrateTo(t.Context(), d, version-1); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	raw.Exec(t, installRow, "0190f1a0-0000-7000-8000-000000000001", now, "workspace.create", "pay")
	raw.Exec(t, installRow, "0190f1a0-0000-7000-8000-000000000002", now.AddDate(0, 0, -20), "auth.login", "")
	raw.Exec(t, installRow, "0190f1a0-0000-7000-8000-000000000003", now.Add(-time.Minute), "member.add", "pat")
	raw.Exec(t, `INSERT INTO audit_events (workspace_id, scope, id, occurred_at, category, action, outcome, actor_kind, actor_name, initiator, origin, target_name, data, server_id, server_version)
		VALUES (NULL, 'install', '0190f1a0-0000-7000-8000-000000000003', $1, 'admin', 'member.add', 'success', 'user', 'Ada', 'person', 'web', 'pat', '{"slug": "pay"}', 's1', 'v1')`, now.Add(-time.Minute))
	raw.Exec(t, `INSERT INTO audit_events (workspace_id, id, occurred_at, category, action, outcome, actor_kind, initiator, origin, server_id, server_version)
		VALUES ($1, gen_random_uuid(), now(), 'content', 'dashboard.view', 'success', 'user', 'person', 'web', 's1', 'v1')`, workspace.DefaultID)

	if err := migrateBeforeTheDrop(t, raw, d); err != nil {
		t.Fatalf("migrating to the head: %v", err)
	}
	checkBackfill(t, raw, []backfillCheck{
		{"every install row is in audit_events once, with its id and time", `SELECT count(*)::text FROM install_audit_events i JOIN audit_events a ON a.id = i.id AND a.occurred_at = i.occurred_at WHERE a.scope = 'install' AND a.workspace_id IS NULL`, "3"},
		{"nothing else was added", `SELECT count(*)::text FROM audit_events`, "4"},
		{"a row keeps its fields", `SELECT action || '|' || actor_name || '|' || target_name || '|' || (data->>'slug') FROM audit_events WHERE scope = 'install' AND action = 'workspace.create'`, "workspace.create|Ada|pay|pay"},
		{"a day with no partition got one", `SELECT count(*)::text FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid WHERE i.inhparent = 'audit_events'::regclass AND c.relname = 'audit_events_` + now.AddDate(0, 0, -20).Format("20060102") + `'`, "1"},
	})

	raw.Exec(t, `INSERT INTO audit_events (workspace_id, scope, id, occurred_at, category, action, outcome, actor_kind, initiator, origin, server_id, server_version)
		VALUES (NULL, 'install', '0190f1a0-0000-7000-8000-000000000004', now(), 'auth', 'auth.login', 'success', 'user', 'person', 'web', 's1', 'v1')`)
	if err := db.MigrateDownTo(t.Context(), d, version-1); err != nil {
		t.Fatal(err)
	}
	checkBackfill(t, raw, []backfillCheck{
		{"no install row is left in audit_events", `SELECT count(*)::text FROM audit_events WHERE scope = 'install'`, "0"},
		{"the workspace row stays", `SELECT count(*)::text FROM audit_events WHERE action = 'dashboard.view'`, "1"},
		{"a row written after the move goes back", `SELECT action FROM install_audit_events WHERE id = '0190f1a0-0000-7000-8000-000000000004'`, "auth.login"},
		{"every install row is in install_audit_events", `SELECT count(*)::text FROM install_audit_events`, "4"},
	})
	refusedBy(t, raw, "42501", "", `DELETE FROM audit_events WHERE action = 'dashboard.view'`)
}

func TestInstallAuditRowsOnADayWhosePartitionWasDetachedStayBehind(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	version := installAuditRowsVersion(t)
	if err := db.MigrateTo(t.Context(), d, version-1); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	old := now.AddDate(0, 0, -30)
	part := "audit_events_" + old.Format("20060102")
	raw.Exec(t, `SELECT audit_events_add_partition($1::date)`, old.Format("2006-01-02"))
	raw.Exec(t, `ALTER TABLE audit_events DETACH PARTITION `+part)
	raw.Exec(t, installRow, "0190f1a0-0000-7000-8000-000000000011", old, "auth.login", "")
	raw.Exec(t, installRow, "0190f1a0-0000-7000-8000-000000000012", now, "workspace.create", "pay")

	if err := migrateBeforeTheDrop(t, raw, d); err != nil {
		t.Fatalf("migrating to the head: %v", err)
	}
	checkBackfill(t, raw, []backfillCheck{
		{"the row on a live day moved", `SELECT count(*)::text FROM audit_events WHERE scope = 'install' AND action = 'workspace.create'`, "1"},
		{"the row on the detached day stayed behind", `SELECT count(*)::text FROM audit_events WHERE scope = 'install' AND action = 'auth.login'`, "0"},
	})
}
