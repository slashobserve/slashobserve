package db_test

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func TestInstallAdminsComeFromEveryAdminOfTheFirstWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 46); err != nil {
		t.Fatal(err)
	}
	people := []struct{ subject, role, source, want string }{
		{"ada", "admin", "admin_emails", "admin_emails"},
		{"bo", "admin", "first_user", "first_user"},
		{"cy", "admin", "manual", "manual"},
		{"di", "admin", "group", "manual"},
		{"ed", "editor", "manual", ""},
		{"flo", "editor", "default", ""},
	}
	for _, p := range people {
		raw.Exec(t, `INSERT INTO users (oidc_issuer, oidc_subject, email, name) VALUES ('test', $1, $1 || '@example.com', $1)`, p.subject)
		raw.Exec(t, `INSERT INTO workspace_members (workspace_id, user_id, role, role_source) SELECT '00000000-0000-0000-0000-000000000001', id, $2, $3 FROM users WHERE oidc_subject = $1`, p.subject, p.role, p.source)
	}
	if err := migrateBeforeTheDrop(t, raw, d); err != nil {
		t.Fatal(err)
	}
	for _, p := range people {
		if got := rawScalar[string](t, raw, `SELECT coalesce(install_admin_source, '') FROM users WHERE oidc_subject = $1`, p.subject); got != p.want {
			t.Errorf("%s (%s by %s) has install Admin source %q, want %q", p.subject, p.role, p.source, got, p.want)
		}
	}
	raw.Exec(t, `INSERT INTO workspaces (id, slug, name, state) VALUES (gen_random_uuid(), 'paused', 'Paused', 'suspended')`)
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM workspaces WHERE state_changed_at IS NOT NULL`); n != 2 {
		t.Errorf("%d workspaces have a state change time, want both", n)
	}

	raw.Exec(t, `INSERT INTO workspaces (id, slug, name, state) VALUES (gen_random_uuid(), 'gone', 'Gone', 'deleting')`)
	if err := db.MigrateDownTo(t.Context(), d, 46); err == nil || !strings.Contains(err.Error(), "a workspace is being deleted") {
		t.Fatalf("migrating down with a workspace being deleted = %v", err)
	}
	raw.Exec(t, `DELETE FROM workspaces WHERE slug = 'gone'`)
	if err := db.MigrateDownTo(t.Context(), d, 46); err != nil {
		t.Fatal(err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_class WHERE relname = 'install_audit_events'`); n != 0 {
		t.Error("install_audit_events survives the way back")
	}
	if got := rawScalar[string](t, raw, `SELECT state FROM workspaces WHERE slug = 'paused'`); got != "active" {
		t.Errorf("a suspended workspace reads %q after the way back, want active", got)
	}
}
