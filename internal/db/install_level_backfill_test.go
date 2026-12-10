package db_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/audit/export"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const (
	beforeInstallBackfill = 60
	installBackfillFile   = "migrations/00061_backfill_install_level_tables.sql"
)

func installBackfillUp(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(installBackfillFile)
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(data), "-- +goose Down")
	return strings.TrimPrefix(up, "-- +goose Up")
}

func installLevelCounts(t *testing.T, raw *dbtest.Database) string {
	t.Helper()
	return rawScalar[string](t, raw, `SELECT (SELECT count(*) FROM login_states) || '/' || (SELECT count(*) FROM presence) || '/' || (SELECT coalesce(string_agg(state::text, ','), '') FROM jobs)`)
}

func TestInstallLevelRowsMoveIntoTheirMergedTablesAndTheStepCanRunTwice(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeInstallBackfill); err != nil {
		t.Fatal(err)
	}
	hash := func(b byte) []byte { return []byte(strings.Repeat(string(b), 32)) }
	challenge := strings.Repeat("a", 43)
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name) VALUES ('test', 'ada', 'ada@example.com', 'Ada') RETURNING id::text`)
	raw.Exec(t, `INSERT INTO oauth_clients (id, name, redirect_uris) VALUES ('client', 'Claude Code', ARRAY['https://a.example/cb'])`)
	raw.Exec(t, `INSERT INTO oidc_login_states (state_hash, nonce, code_verifier, return_to, expires_at) VALUES ($1, 'n', 'v', '/home', now() + interval '5 minutes')`, hash('a'))
	raw.Exec(t, `INSERT INTO oidc_login_states (state_hash, nonce, code_verifier, return_to, expires_at) VALUES ($1, 'n', 'v', '/old', now() - interval '5 minutes')`, hash('b'))
	oauth := rawScalar[string](t, raw, `INSERT INTO oauth_requests (client_id, redirect_uri, state, code_challenge, resource, expires_at, browser_hash)
		VALUES ('client', 'https://a.example/cb', 'echoed', $1, 'https://s.example/mcp', now() + interval '5 minutes', $2) RETURNING id::text`, challenge, hash('c'))
	oauthNoState := rawScalar[string](t, raw, `INSERT INTO oauth_requests (client_id, redirect_uri, code_challenge, resource, expires_at, browser_hash)
		VALUES ('client', 'https://a.example/cb', $1, 'https://s.example/mcp', now() + interval '5 minutes', $2) RETURNING id::text`, challenge, hash('d'))
	raw.Exec(t, `INSERT INTO oauth_requests (client_id, redirect_uri, code_challenge, resource, expires_at, browser_hash)
		VALUES ('client', 'https://a.example/cb', $1, 'r', now() - interval '1 minute', $2)`, challenge, hash('e'))
	cliPending := rawScalar[string](t, raw, `INSERT INTO cli_login_requests (user_id, redirect_uri, state, code_challenge, label, browser_hash, expires_at)
		VALUES ($1, 'http://127.0.0.1:1/cb', 'cli-state', $2, 'laptop', $3, now() + interval '5 minutes') RETURNING id::text`, user, challenge, hash('f'))
	cliApproved := rawScalar[string](t, raw, `INSERT INTO cli_login_requests (user_id, redirect_uri, state, code_challenge, browser_hash, code_hash, expires_at)
		VALUES ($1, 'http://127.0.0.1:2/cb', 'cli-two', $2, $3, $4, now() + interval '5 minutes') RETURNING id::text`, user, challenge, hash('g'), hash('h'))
	raw.Exec(t, `INSERT INTO server_instances (id, version, started_at, seen_at) VALUES ('server-1', 'v0.1.7', now() - interval '2 hours', now() - interval '1 minute')`)
	principal := rawScalar[string](t, raw, `SELECT gen_random_uuid()::text`)
	raw.Exec(t, `INSERT INTO agent_workers (id, principal_kind, client, seen_at) VALUES ('builtin', 'builtin', 'harness', now() - interval '30 seconds')`)
	raw.Exec(t, `INSERT INTO agent_workers (id, principal_kind, principal_id, client, seen_at) VALUES ('grant:x', 'grant', $1, 'claude', now() - interval '40 seconds')`, principal)
	raw.Exec(t, `INSERT INTO audit_export_cursor (xid, seq, occurred_at, updated_at) VALUES ('1234567890123'::xid8, 77, '2026-12-01 10:00:00+00', '2026-12-01 10:00:05+00')`)
	raw.Exec(t, `INSERT INTO jobs (name, every_seconds, next_run_at) VALUES ('audit_export', 123, now() + interval '1 hour')`)

	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatalf("migrating to the head: %v", err)
	}

	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM login_states`); n != 5 {
		t.Errorf("%d login states, want the 5 live ones", n)
	}
	if got := rawScalar[string](t, raw, `SELECT data::text FROM login_states WHERE kind = 'oidc'`); got != `{"nonce": "n", "return_to": "/home", "code_verifier": "v"}` {
		t.Errorf("the OIDC state reads %s", got)
	}
	if got := rawScalar[string](t, raw, `SELECT data::text FROM login_states WHERE id = $1`, oauth); got != `{"state": "echoed", "resource": "https://s.example/mcp"}` {
		t.Errorf("the OAuth request reads %s, want its raw state kept", got)
	}
	if got := rawScalar[string](t, raw, `SELECT data::text FROM login_states WHERE id = $1`, oauthNoState); got != `{"resource": "https://s.example/mcp"}` {
		t.Errorf("an OAuth request with no state reads %s", got)
	}
	if got := rawScalar[string](t, raw, `SELECT client_id || '|' || encode(browser_hash, 'hex') FROM login_states WHERE id = $1`, oauth); got != "client|"+strings.Repeat("63", 32) {
		t.Errorf("the OAuth request keeps %s", got)
	}
	if got := rawScalar[string](t, raw, `SELECT user_id::text || '|' || (data->>'state') || '|' || (data->>'label') || '|' || (code_hash IS NULL)::text FROM login_states WHERE id = $1`, cliPending); got != user+"|cli-state|laptop|true" {
		t.Errorf("the pending CLI sign-in reads %s", got)
	}
	if got := rawScalar[string](t, raw, `SELECT encode(code_hash, 'hex') FROM login_states WHERE id = $1`, cliApproved); got != strings.Repeat("68", 32) {
		t.Errorf("the approved CLI sign-in keeps code hash %s, want the one the exchange looks up", got)
	}

	if got := rawScalar[string](t, raw, `SELECT kind || '|' || version || '|' || (started_at < seen_at)::text FROM presence WHERE id = 'server-1'`); got != "server|v0.1.7|true" {
		t.Errorf("the server reads %s", got)
	}
	if got := rawScalar[string](t, raw, `SELECT kind || '|' || principal_kind || '|' || client || '|' || (principal_id IS NULL)::text || '|' || (started_at = seen_at)::text FROM presence WHERE id = 'builtin'`); got != "worker|builtin|harness|true|true" {
		t.Errorf("the built-in worker reads %s", got)
	}
	if got := rawScalar[string](t, raw, `SELECT principal_id::text FROM presence WHERE id = 'grant:x'`); got != principal {
		t.Errorf("the grant worker names principal %s, want %s", got, principal)
	}

	if got := rawScalar[string](t, raw, `SELECT state->>'xid' || '|' || (state->>'seq') || '|' || (state->>'occurred_at')::timestamptz::text FROM jobs WHERE name = 'audit_export'`); got != "1234567890123|77|2026-12-01 10:00:00+00" {
		t.Errorf("the audit export state reads %s", got)
	}
	if got := rawScalar[int](t, raw, `SELECT every_seconds FROM jobs WHERE name = 'audit_export'`); got != 123 {
		t.Errorf("the job's schedule reads every %d seconds, want it untouched", got)
	}

	before := installLevelCounts(t, raw)
	raw.Exec(t, installBackfillUp(t))
	if after := installLevelCounts(t, raw); after != before {
		t.Errorf("running the step again changed %s to %s", before, after)
	}

	raw.Exec(t, `UPDATE jobs SET state = '{"xid": "9", "seq": 9}' WHERE name = 'audit_export'`)
	raw.Exec(t, installBackfillUp(t))
	if got := rawScalar[string](t, raw, `SELECT state->>'seq' FROM jobs WHERE name = 'audit_export'`); got != "9" {
		t.Errorf("running the step again over a state the exporter wrote reads seq %s, want 9", got)
	}
}

func TestTheAuditExportJobIsCreatedWithItsCursorWhenNoRowExistsYet(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeInstallBackfill); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, `INSERT INTO audit_export_cursor (xid, seq, occurred_at) VALUES ('5'::xid8, 3, now())`)
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[int](t, raw, `SELECT every_seconds FROM jobs WHERE name = $1`, export.JobName); time.Duration(got)*time.Second != export.JobEvery {
		t.Errorf("the created job runs every %d seconds, want %s", got, export.JobEvery)
	}
	if got := rawScalar[string](t, raw, `SELECT state->>'seq' FROM jobs WHERE name = $1`, export.JobName); got != "3" {
		t.Errorf("the created job's state reads seq %s, want 3", got)
	}
}

func TestAnInstallWithNoInstallLevelRowsBackfillsNothing(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	if got := installLevelCounts(t, raw); got != "0/0/" {
		t.Errorf("an empty install holds %s after the step, want nothing", got)
	}
}
