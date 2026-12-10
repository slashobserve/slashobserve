package db_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const (
	checkViolation      = "23514"
	uniqueViolation     = "23505"
	installLevelVersion = 57
	insertInstallAudit  = `INSERT INTO audit_events (workspace_id, scope, id, occurred_at, category, action, outcome, actor_kind, initiator, origin, server_id, server_version)
		VALUES (NULL, 'install', gen_random_uuid(), now(), 'auth', 'login.refused', 'denied', 'anonymous', 'person', 'api', 's1', 'v1')`
	insertWorkspaceAudit = `INSERT INTO audit_events (workspace_id, id, occurred_at, category, action, outcome, actor_kind, initiator, origin, server_id, server_version)
		VALUES ($1, gen_random_uuid(), now(), 'system', 'server.start', 'success', 'system', 'system', 'job', 's1', 'v1')`
)

func refusedBy(t *testing.T, raw *dbtest.Database, code, constraint, sql string, args ...any) {
	t.Helper()
	_, err := raw.SQLDB(t).ExecContext(t.Context(), sql, args...)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code || pgErr.ConstraintName != constraint {
		t.Errorf("%s = %v, want %s on %s", sql, err, code, constraint)
	}
}

func TestALoginStateKeepsTheShapeOfItsKind(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	hash := func(b byte) []byte { return []byte(strings.Repeat(string(b), 32)) }
	challenge := strings.Repeat("a", 43)
	raw.Exec(t, `INSERT INTO oauth_clients (id, name, redirect_uris) VALUES ('client', 'Claude Code', ARRAY['https://a.example/cb'])`)
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name) VALUES ('test', 'ada', 'ada@example.com', 'Ada') RETURNING id::text`)
	soon := `now() + interval '1 minute'`

	raw.Exec(t, `INSERT INTO login_states (kind, state_hash, data, expires_at) VALUES ('oidc', $1, '{"nonce": "n", "return_to": "/"}', `+soon+`)`, hash('a'))
	raw.Exec(t, `INSERT INTO login_states (kind, client_id, redirect_uri, code_challenge, browser_hash, data, expires_at) VALUES ('oauth', 'client', 'https://a.example/cb', $1, $2, '{"state": "echoed"}', `+soon+`)`, challenge, hash('b'))
	raw.Exec(t, `INSERT INTO login_states (kind, user_id, redirect_uri, code_challenge, browser_hash, code_hash, data, expires_at) VALUES ('cli', $1, 'http://127.0.0.1:1/cb', $2, $3, $4, '{"state": "s"}', `+soon+`)`, user, challenge, hash('c'), hash('d'))
	if got := rawScalar[string](t, raw, `SELECT data->>'state' FROM login_states WHERE kind = 'oauth'`); got != "echoed" {
		t.Errorf("the OAuth state reads %q, want it kept raw in data", got)
	}

	refusedBy(t, raw, uniqueViolation, "login_states_state_hash_key", `INSERT INTO login_states (kind, state_hash, expires_at) VALUES ('oidc', $1, `+soon+`)`, hash('a'))
	refusedBy(t, raw, uniqueViolation, "login_states_code_hash_key", `INSERT INTO login_states (kind, user_id, redirect_uri, code_challenge, browser_hash, code_hash, expires_at) VALUES ('cli', $1, 'http://127.0.0.1:1/cb', $2, $3, $4, `+soon+`)`, user, challenge, hash('e'), hash('d'))
	refusedBy(t, raw, checkViolation, "login_states_shape_check", `INSERT INTO login_states (kind, expires_at) VALUES ('oidc', `+soon+`)`)
	refusedBy(t, raw, checkViolation, "login_states_shape_check", `INSERT INTO login_states (kind, redirect_uri, code_challenge, browser_hash, expires_at) VALUES ('cli', 'http://127.0.0.1:1/cb', $1, $2, `+soon+`)`, challenge, hash('f'))
	refusedBy(t, raw, checkViolation, "login_states_shape_check", `INSERT INTO login_states (kind, client_id, redirect_uri, code_challenge, expires_at) VALUES ('oauth', 'client', 'https://a.example/cb', $1, `+soon+`)`, challenge)
	refusedBy(t, raw, checkViolation, "login_states_kind_check", `INSERT INTO login_states (kind, state_hash, expires_at) VALUES ('other', $1, `+soon+`)`, hash('g'))
	refusedBy(t, raw, checkViolation, "login_states_state_hash_check", `INSERT INTO login_states (kind, state_hash, expires_at) VALUES ('oidc', '\x01', `+soon+`)`)
	refusedBy(t, raw, checkViolation, "login_states_data_check", `INSERT INTO login_states (kind, state_hash, data, expires_at) VALUES ('oidc', $1, '[]', `+soon+`)`, hash('h'))

	raw.Exec(t, `DELETE FROM users WHERE id = $1`, user)
	raw.Exec(t, `DELETE FROM oauth_clients WHERE id = 'client'`)
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM login_states`); n != 1 {
		t.Errorf("%d login states survive their person and their client, want the OIDC one only", n)
	}
}

func TestPresenceHoldsAServerOrAWorkerWithItsPrincipal(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	raw.Exec(t, `INSERT INTO presence (id, kind, version) VALUES ('server-1', 'server', 'v1')`)
	raw.Exec(t, `INSERT INTO presence (id, kind, principal_kind, client) VALUES ('builtin', 'worker', 'builtin', 'harness')`)
	raw.Exec(t, `INSERT INTO presence (id, kind, principal_kind, principal_id) VALUES ('grant:x', 'worker', 'grant', gen_random_uuid())`)
	refusedBy(t, raw, checkViolation, "presence_principal_check", `INSERT INTO presence (id, kind, principal_kind, principal_id) VALUES ('s', 'server', 'grant', gen_random_uuid())`)
	refusedBy(t, raw, checkViolation, "presence_principal_check", `INSERT INTO presence (id, kind) VALUES ('w', 'worker')`)
	refusedBy(t, raw, checkViolation, "presence_principal_check", `INSERT INTO presence (id, kind, principal_kind) VALUES ('w', 'worker', 'grant')`)
	refusedBy(t, raw, checkViolation, "presence_principal_check", `INSERT INTO presence (id, kind, principal_kind, principal_id) VALUES ('w', 'worker', 'builtin', gen_random_uuid())`)
	refusedBy(t, raw, checkViolation, "presence_kind_check", `INSERT INTO presence (id, kind) VALUES ('p', 'other')`)
	refusedBy(t, raw, checkViolation, "presence_id_check", `INSERT INTO presence (id, kind) VALUES ('', 'server')`)
	refusedBy(t, raw, uniqueViolation, "presence_pkey", `INSERT INTO presence (id, kind) VALUES ('server-1', 'server')`)
}

func TestAJobStartsWithAnEmptyStateThatMustBeAnObject(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	raw.Exec(t, `INSERT INTO jobs (name, every_seconds, next_run_at) VALUES ('audit_export', 60, now())`)
	if got := rawScalar[string](t, raw, `SELECT state::text FROM jobs WHERE name = 'audit_export'`); got != "{}" {
		t.Errorf("a new job's state reads %s, want {}", got)
	}
	raw.Exec(t, `UPDATE jobs SET state = '{"xid": "7", "seq": 3}' WHERE name = 'audit_export'`)
	refusedBy(t, raw, checkViolation, "jobs_state_check", `UPDATE jobs SET state = '[]' WHERE name = 'audit_export'`)
}

func TestAnAuditEventIsInstallScopedIfAndOnlyIfItHasNoWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	raw.Exec(t, `SELECT audit_events_add_partition(current_date)`)
	raw.Exec(t, insertInstallAudit)
	raw.Exec(t, insertWorkspaceAudit, workspace.DefaultID)
	refusedBy(t, raw, checkViolation, "audit_events_scope_check", `INSERT INTO audit_events (workspace_id, id, occurred_at, category, action, outcome, actor_kind, initiator, origin, server_id, server_version)
		VALUES (NULL, gen_random_uuid(), now(), 'auth', 'login.refused', 'denied', 'anonymous', 'person', 'api', 's1', 'v1')`)
	refusedBy(t, raw, checkViolation, "audit_events_scope_check", `INSERT INTO audit_events (workspace_id, scope, id, occurred_at, category, action, outcome, actor_kind, initiator, origin, server_id, server_version)
		VALUES ($1, 'install', gen_random_uuid(), now(), 'auth', 'login.refused', 'denied', 'anonymous', 'person', 'api', 's1', 'v1')`, workspace.DefaultID)
	if got := rawScalar[string](t, raw, `SELECT scope FROM audit_events WHERE action = 'server.start'`); got != "workspace" {
		t.Errorf("a workspace event has scope %q", got)
	}
}

func TestInstallAuditRowsAreReadOnlyOnTheOwnerPath(t *testing.T) {
	t.Parallel()
	raw, d := oneConnection(t, "")
	if !enforced(t, d) {
		t.Fatal("row security reads as not enforced")
	}
	raw.Exec(t, `SELECT audit_events_add_partition(current_date)`)
	raw.Exec(t, insertInstallAudit)
	raw.Exec(t, insertWorkspaceAudit, workspace.DefaultID)

	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM audit_events WHERE action = 'login.refused'`); n != 1 {
		t.Errorf("the owner path reads %d install rows, want 1", n)
	}
	ctx := workspace.With(t.Context(), workspace.Default())
	scoped := db.ScopedPool(d)
	var n int
	if err := scoped.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE action = 'login.refused'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("a workspace reads %d install rows, %v, want none", n, err)
	}
	if err := scoped.QueryRow(ctx, `SELECT count(*) FROM audit_events WHERE action = 'server.start'`).Scan(&n); err != nil || n != 1 {
		t.Errorf("a workspace reads %d of its own audit rows, %v, want 1", n, err)
	}
	_, err := scoped.Exec(ctx, insertInstallAudit)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != insufficientPrivilege {
		t.Errorf("a workspace inserting an install row = %v, want a row-level security refusal", err)
	}
	tag, err := scoped.Exec(ctx, `UPDATE audit_events SET reason = 'x' WHERE action = 'login.refused'`)
	if err != nil || tag.RowsAffected() != 0 {
		t.Errorf("a workspace updated install rows: %v, %v", tag, err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM audit_events WHERE scope = 'install'`); n != 1 {
		t.Errorf("the owner path reads %d install rows after the refusals, want 1", n)
	}
}

func migratedTo(t *testing.T, version int64) (*dbtest.Database, *db.DB) {
	t.Helper()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, version); err != nil {
		t.Fatal(err)
	}
	return raw, d
}

func TestTheInstallLevelTablesAndTheAuditScopeComeAndGoWithTheirMigration(t *testing.T) {
	t.Parallel()
	raw, d := migratedTo(t, installLevelVersion-1)
	raw.Exec(t, `SELECT audit_events_add_partition(current_date)`)
	raw.Exec(t, insertWorkspaceAudit, workspace.DefaultID)
	if err := db.MigrateTo(t.Context(), d, installLevelVersion); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"login_states", "presence"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_class WHERE relname = $1`, table); n != 1 {
			t.Errorf("%s is missing after the migration", table)
		}
	}
	if got := rawScalar[string](t, raw, `SELECT scope FROM audit_events`); got != "workspace" {
		t.Errorf("an existing event has scope %q, want workspace", got)
	}

	if err := db.MigrateDownTo(t.Context(), d, installLevelVersion-1); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"login_states", "presence"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_class WHERE relname = $1`, table); n != 0 {
			t.Errorf("%s survives the way back", table)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_attribute WHERE attrelid IN ('jobs'::regclass, 'audit_events'::regclass) AND attname IN ('state', 'scope') AND NOT attisdropped`); n != 0 {
		t.Errorf("%d new columns survive the way back", n)
	}
	if !rawScalar[bool](t, raw, `SELECT attnotnull FROM pg_attribute WHERE attrelid = 'audit_events'::regclass AND attname = 'workspace_id'`) {
		t.Error("audit_events.workspace_id is nullable after the way back")
	}
	for _, problem := range isolationProblemsExcept(t, raw, []string{"login_states", "presence"}) {
		t.Errorf("after the way back: %s", problem)
	}
}

func TestTheWayBackIsRefusedWhileInstallAuditRowsExist(t *testing.T) {
	t.Parallel()
	raw, d := migratedTo(t, installLevelVersion)
	raw.Exec(t, `SELECT audit_events_add_partition(current_date)`)
	raw.Exec(t, insertInstallAudit)
	if err := db.MigrateDownTo(t.Context(), d, installLevelVersion-1); err == nil || !strings.Contains(err.Error(), "install rows") {
		t.Fatalf("migrating down with an install row = %v", err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM audit_events WHERE scope = 'install'`); n != 1 {
		t.Errorf("%d install rows after the refused way back, want 1", n)
	}
}
