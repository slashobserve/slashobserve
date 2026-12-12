package db_test

import (
	"io/fs"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func invitesAsMembersVersion(t *testing.T) int64 {
	t.Helper()
	matches, err := fs.Glob(os.DirFS("migrations"), "*_invites_as_invited_members.sql")
	if err != nil || len(matches) != 1 {
		t.Fatalf("the invite migration: %v %v", matches, err)
	}
	v, err := strconv.ParseInt(strings.SplitN(matches[0], "_", 2)[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestInvitesBecomeInvitedMembersWithTheirIdsAndTheKeyMovesToTheId(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	version := invitesAsMembersVersion(t)
	if err := db.MigrateTo(t.Context(), d, version-1); err != nil {
		t.Fatal(err)
	}
	ada := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name) VALUES ('test', 'ada', 'ada@example.com', 'Ada') RETURNING id::text`)
	raw.Exec(t, `INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'admin')`, workspace.DefaultID, ada)
	first := rawScalar[string](t, raw, `INSERT INTO user_invites (workspace_id, email, role, created_by_kind, created_by_id, created_by_name, created_at, updated_at)
		VALUES ($1, 'Vera@example.com', 'viewer', 'user', $2, 'Ada', '2026-12-01 10:00:00+00', '2026-12-02 10:00:00+00') RETURNING id::text`, workspace.DefaultID, ada)
	second := rawScalar[string](t, raw, `INSERT INTO user_invites (workspace_id, email, role, created_by_kind, created_by_id, created_by_name)
		VALUES ($1, 'olga@example.com', 'editor', 'service_account', gen_random_uuid(), '') RETURNING id::text`, workspace.DefaultID)

	if err := migrateBeforeTheDrop(t, raw, d); err != nil {
		t.Fatalf("migrating to the head: %v", err)
	}
	checkBackfill(t, raw, []backfillCheck{
		{"an invite keeps its id and fields", `SELECT id::text || '|' || state || '|' || email || '|' || role || '|' || invited_by_kind || '|' || invited_by_id::text || '|' || invited_by_name || '|' || created_at::text || '|' || (user_id IS NULL)::text FROM workspace_members WHERE id = '` + first + `'`,
			first + "|invited|Vera@example.com|viewer|user|" + ada + "|Ada|2026-12-01 10:00:00+00|true"},
		{"a service account invite keeps its kind", `SELECT invited_by_kind || '|' || invited_by_name FROM workspace_members WHERE id = '` + second + `'`, "service_account|"},
		{"a member stays active", `SELECT state || '|' || role FROM workspace_members WHERE user_id = '` + ada + `'`, "active|admin"},
		{"nothing else was added", `SELECT count(*)::text FROM workspace_members`, "3"},
	})

	refusedBy(t, raw, uniqueViolation, "workspace_members_invited_email_key", `INSERT INTO workspace_members (workspace_id, state, email, role) VALUES ($1, 'invited', 'VERA@example.com', 'viewer')`, workspace.DefaultID)
	refusedBy(t, raw, uniqueViolation, "workspace_members_workspace_id_user_id_key", `INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'viewer')`, workspace.DefaultID, ada)
	if got := rawScalar[string](t, raw, `SELECT string_agg(a.attname, ',') FROM pg_index i JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY(i.indkey) WHERE i.indrelid = 'workspace_members'::regclass AND i.indisprimary`); got != "id" {
		t.Errorf("the primary key is %s, want id", got)
	}

	if err := db.MigrateDownTo(t.Context(), d, version-1); err != nil {
		t.Fatalf("migrating down: %v", err)
	}
	if got := rawScalar[string](t, raw, `SELECT count(*)::text || '|' || (SELECT is_nullable FROM information_schema.columns WHERE table_name = 'workspace_members' AND column_name = 'user_id')`+" FROM workspace_members"); got != "1|NO" {
		t.Errorf("after the way back: %s, want the member only and user_id required", got)
	}
}

func TestInvitesChangedAfterTheMigrationAreSyncedBackOnTheWayDown(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	version := invitesAsMembersVersion(t)
	if err := db.MigrateTo(t.Context(), d, version-1); err != nil {
		t.Fatal(err)
	}
	ada := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name) VALUES ('test', 'ada', 'ada@example.com', 'Ada') RETURNING id::text`)
	vera := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name) VALUES ('test', 'vera', 'vera@example.com', 'Vera') RETURNING id::text`)
	raw.Exec(t, `INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'admin')`, workspace.DefaultID, ada)
	mallory := rawScalar[string](t, raw, `INSERT INTO user_invites (workspace_id, email, role, created_by_kind, created_by_id, created_by_name)
		VALUES ($1, 'mallory@example.com', 'admin', 'user', $2, 'Ada') RETURNING id::text`, workspace.DefaultID, ada)
	acceptedID := rawScalar[string](t, raw, `INSERT INTO user_invites (workspace_id, email, role, created_by_kind, created_by_id, created_by_name)
		VALUES ($1, 'vera@example.com', 'editor', 'user', $2, 'Ada') RETURNING id::text`, workspace.DefaultID, ada)

	if err := migrateBeforeTheDrop(t, raw, d); err != nil {
		t.Fatalf("migrating to the head: %v", err)
	}
	raw.Exec(t, `DELETE FROM workspace_members WHERE id = $1 AND state = 'invited'`, mallory)
	raw.Exec(t, `UPDATE workspace_members SET user_id = $1, state = 'active', role_source = 'manual', manual_role = role WHERE id = $2 AND state = 'invited'`, vera, acceptedID)
	fresh := rawScalar[string](t, raw, `INSERT INTO workspace_members (workspace_id, state, email, role, invited_by_kind, invited_by_id, invited_by_name)
		VALUES ($1, 'invited', 'new@example.com', 'viewer', 'user', $2, 'Ada') RETURNING id::text`, workspace.DefaultID, ada)

	if err := db.MigrateDownTo(t.Context(), d, version-1); err != nil {
		t.Fatalf("migrating down: %v", err)
	}
	checkBackfill(t, raw, []backfillCheck{
		{"a revoked invite is gone", `SELECT count(*)::text FROM user_invites WHERE id = '` + mallory + `'`, "0"},
		{"an accepted invite is no longer pending", `SELECT count(*)::text FROM user_invites WHERE id = '` + acceptedID + `'`, "0"},
		{"a new invite survives with its fields", `SELECT email || '|' || role || '|' || created_by_kind || '|' || created_by_id::text || '|' || created_by_name FROM user_invites WHERE id = '` + fresh + `'`,
			"new@example.com|viewer|user|" + ada + "|Ada"},
		{"nothing else is pending", `SELECT count(*)::text FROM user_invites`, "1"},
	})

	if err := migrateBeforeTheDrop(t, raw, d); err != nil {
		t.Fatalf("migrating up again: %v", err)
	}
	checkBackfill(t, raw, []backfillCheck{
		{"a revoked invite stays revoked", `SELECT count(*)::text FROM workspace_members WHERE state = 'invited' AND lower(email) = 'mallory@example.com'`, "0"},
		{"an accepted invite stays accepted", `SELECT count(*)::text FROM workspace_members WHERE state = 'invited' AND lower(email) = 'vera@example.com'`, "0"},
		{"a new invite is still invited", `SELECT count(*)::text FROM workspace_members WHERE state = 'invited' AND id = '` + fresh + `'`, "1"},
	})
}
