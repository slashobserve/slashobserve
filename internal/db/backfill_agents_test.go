package db_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const (
	secondWorkspace = "00000000-0000-0000-0000-0000000000b2"
	adaID           = "e3c85218-b35f-43a4-9e67-ec2baf17d4c4"
	cursorClient    = "afbd46e6-877b-484c-aa7a-46d99be90897"
)

func stepFile(t *testing.T, name string) (version int64, body string) {
	t.Helper()
	files, err := filepath.Glob("migrations/*_" + name + ".sql")
	if err != nil || len(files) != 1 {
		t.Fatalf("migration %s: %v %v", name, files, err)
	}
	version, err = strconv.ParseInt(strings.SplitN(filepath.Base(files[0]), "_", 2)[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(raw), "-- +goose Down")
	return version, strings.TrimPrefix(strings.TrimSpace(up), "-- +goose Up")
}

func fixtureBefore(t *testing.T, step string) (*dbtest.Database, *db.DB) {
	t.Helper()
	version, _ := stepFile(t, step)
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, version-1); err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("dbtest/conversations_fixture.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := raw.SQLDB(t).BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(t.Context(), "SET LOCAL session_replication_role = replica"); err != nil {
		t.Fatal(err)
	}
	for stmt := range strings.SplitSeq(strings.TrimSpace(string(fixture)), ";\n") {
		if _, err := tx.ExecContext(t.Context(), stmt); err != nil {
			t.Fatalf("load the fixture: %v in %.200s", err, stmt)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return raw, d
}

func snapshot(t *testing.T, raw *dbtest.Database, table string) string {
	t.Helper()
	return rawScalar[string](t, raw, "SELECT coalesce(md5(string_agg(t::text, '|' ORDER BY t.id)), '') FROM "+table+" t")
}

func runStep(t *testing.T, raw *dbtest.Database, d *db.DB, step string, tables ...string) {
	t.Helper()
	version, body := stepFile(t, step)
	if err := db.MigrateTo(t.Context(), d, version); err != nil {
		t.Fatal(err)
	}
	before := map[string]string{}
	for _, table := range tables {
		before[table] = snapshot(t, raw, table)
	}
	raw.Exec(t, body)
	for _, table := range tables {
		if after := snapshot(t, raw, table); after != before[table] {
			t.Errorf("running %s a second time changed %s", step, table)
		}
	}
}

const agentExtras = `
SET session_replication_role = replica;
INSERT INTO workspaces (id, slug, name) VALUES ('${secondWorkspace}', 'second', 'Second');
INSERT INTO agents (id, workspace_id, name, owner_kind, owner_id, instructions, cost_cap_usd) VALUES
  ('a0000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000001', 'observer', 'user', '${adaID}', 'Saved agent named like the Observer.', 1);
INSERT INTO service_accounts (id, workspace_id, name, takes_runs) VALUES
  ('5a000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000001', 'idle-watcher', true),
  ('5a000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001', 'chat-owner', false),
  ('5a000000-0000-0000-0000-000000000003', '00000000-0000-0000-0000-000000000001', 'mentioned', false),
  ('5a000000-0000-0000-0000-000000000004', '00000000-0000-0000-0000-000000000001', 'unused', false),
  ('5a000000-0000-0000-0000-000000000005', '${secondWorkspace}', 'idle-watcher', true);
INSERT INTO oauth_grants (id, client_id, user_id, resource, expires_at, revoked_at, revoked_reason, workspace_id) VALUES
  ('c0000000-0000-0000-0000-0000000000a2', '${cursorClient}', '${adaID}', 'http://x/mcp-a2', now() + interval '1 day', now(), 'replaced', '00000000-0000-0000-0000-000000000001'),
  ('c0000000-0000-0000-0000-0000000000a3', '${cursorClient}', '${adaID}', 'http://x/mcp-a3', now() + interval '1 day', now(), 'replaced', '00000000-0000-0000-0000-000000000001');
UPDATE agent_requests SET assigned_kind = 'grant', assigned_id = 'c0000000-0000-0000-0000-0000000000a2' WHERE id = '09d66d9c-5bd6-44e4-8485-60be18e1864f';
UPDATE agent_requests SET assigned_kind = 'grant', assigned_id = 'c0000000-0000-0000-0000-0000000000ff' WHERE id = 'b0161a08-7d31-418b-889e-36bd2e0d8d55';
INSERT INTO chats (id, owner_kind, owner_id, workspace_id) VALUES
  ('ca000000-0000-0000-0000-000000000001', 'service_account', '5a000000-0000-0000-0000-000000000002', '00000000-0000-0000-0000-000000000001');
INSERT INTO thread_mentions (message_id, agent_service_account_id, name, workspace_id)
  SELECT id, '5a000000-0000-0000-0000-000000000003', 'mentioned', '00000000-0000-0000-0000-000000000001' FROM thread_messages ORDER BY id LIMIT 1;
`

func TestTheAgentBackfillGivesEveryWorkspaceItsObserverAndEveryUsedCredentialAnAgent(t *testing.T) {
	t.Parallel()
	raw, d := fixtureBefore(t, "backfill_agents")
	raw.Exec(t, strings.NewReplacer(
		"${secondWorkspace}", secondWorkspace, "${adaID}", adaID, "${cursorClient}", cursorClient,
	).Replace(agentExtras))
	savedBefore := rawScalar[int](t, raw, `SELECT count(*)::int FROM agents`)

	runStep(t, raw, d, "backfill_agents", "agents")

	names := func(where string) map[string]bool {
		t.Helper()
		rows, err := raw.SQLDB(t).QueryContext(t.Context(), "SELECT name FROM agents WHERE "+where)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		out := map[string]bool{}
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
			out[n] = true
		}
		return out
	}
	const first = "workspace_id = '00000000-0000-0000-0000-000000000001'"
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM agents WHERE builtin AND owner_id IS NULL`); got != 2 {
		t.Errorf("%d Observer rows, want one per workspace", got)
	}
	observer := rawScalar[string](t, raw, `SELECT concat_ws('|', name, owner_kind, protocol, coalesce(instructions, 'none'), state, grant_id::text, service_account_id::text) FROM agents WHERE builtin AND owner_id IS NULL AND workspace_id = '00000000-0000-0000-0000-000000000001'`)
	if observer != "Observer|user|mcp|none|active" {
		t.Errorf("the Observer row is %q", observer)
	}
	saved := names("builtin AND owner_id IS NOT NULL AND " + first)
	for _, name := range []string{"Checkout watcher", "observer (a0000000)"} {
		if !saved[name] {
			t.Errorf("saved agent %q is not a built-in row with its owner", name)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM agents WHERE owner_id IS NOT NULL AND NOT builtin`); n != 0 {
		t.Errorf("%d saved agents are not built in", n)
	}
	grants := names("grant_id IS NOT NULL")
	if len(grants) != 2 || !grants["Cursor"] || !grants["Cursor (c0000000)"] {
		t.Errorf("grant agents are %v, want the two grants that took a run or followed a thread, the second renamed to stay unique", grants)
	}
	accounts := names("service_account_id IS NOT NULL")
	for _, want := range []string{"idle-watcher", "chat-owner", "mentioned"} {
		if !accounts[want] {
			t.Errorf("service account agents are %v, missing %s", accounts, want)
		}
	}
	if len(accounts) != 3 || accounts["unused"] {
		t.Errorf("service account agents are %v, want only the three that take runs, own a chat or were mentioned", accounts)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM agents WHERE workspace_id = $1 AND service_account_id IS NOT NULL`, secondWorkspace); n != 1 {
		t.Errorf("the second workspace has %d service account agents, want 1", n)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM agents WHERE (grant_id IS NOT NULL OR service_account_id IS NOT NULL) AND (builtin OR owner_id IS NOT NULL OR instructions IS NOT NULL OR protocol <> 'mcp')`); n != 0 {
		t.Errorf("%d connected agent rows carry an owner, instructions or the built-in flag", n)
	}
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM agents`); got != savedBefore+2+2+4 {
		t.Errorf("%d agents after the backfill, want %d (two Observer rows, two grant agents, four service account agents)", got, savedBefore+2+2+4)
	}

	if err := db.MigrateDownTo(t.Context(), d, mustVersion(t, "backfill_agents")-1); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT string_agg(name, ',' ORDER BY name) FROM agents`); got != "Checkout watcher,observer" {
		t.Errorf("agents after taking the backfill back are %q, want the two saved agents under their own names", got)
	}
}

func mustVersion(t *testing.T, name string) int64 {
	t.Helper()
	v, _ := stepFile(t, name)
	return v
}

func TestTheAgentChecksHoldOverTheBackfilledRows(t *testing.T) {
	t.Parallel()
	raw, d := fixtureBefore(t, "backfill_agents")
	runStep(t, raw, d, "backfill_agents", "agents")
	if err := db.MigrateTo(t.Context(), d, mustVersion(t, "agents_connection_check")); err != nil {
		t.Fatal(err)
	}

	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_constraint WHERE conname = 'agents_version_check'`); n != 0 {
		t.Error("the version check is still on agents")
	}
	grant := rawScalar[string](t, raw, `SELECT id::text FROM oauth_grants LIMIT 1`)
	account := rawScalar[string](t, raw, `INSERT INTO service_accounts (workspace_id, name) VALUES ('00000000-0000-0000-0000-000000000001', 'both') RETURNING id::text`)
	_, err := raw.SQLDB(t).ExecContext(t.Context(), `INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, grant_id, service_account_id) VALUES ('00000000-0000-0000-0000-000000000001', 'both', 'user', 1, $1, $2)`, grant, account)
	if sqlState(err) != checkViolation {
		t.Errorf("an agent linked to a grant and a service account = %v, want a check refusal", err)
	}
	for name, sql := range map[string]string{
		"no link at all":            `INSERT INTO agents (workspace_id, name, owner_kind, owner_id, instructions, cost_cap_usd) VALUES ('00000000-0000-0000-0000-000000000001', 'unlinked', 'user', '${ada}', 'x', 1)`,
		"a saved agent of old code": `INSERT INTO agents (workspace_id, name, owner_kind, owner_id, instructions, cost_cap_usd, version) VALUES ('00000000-0000-0000-0000-000000000001', 'versionless', 'user', '${ada}', 'x', 1, 0)`,
	} {
		if _, err := raw.SQLDB(t).ExecContext(t.Context(), strings.ReplaceAll(sql, "${ada}", adaID)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheSavedAgentListsSkipTheRowsTheBackfillAdds(t *testing.T) {
	t.Parallel()
	raw, d := fixtureBefore(t, "backfill_agents")
	runStep(t, raw, d, "backfill_agents", "agents")
	ctx := workspace.With(context.Background(), workspace.Default())
	ada := pgUUID(t, adaID)

	listed, err := d.Queries().ListSavedAgents(ctx, dbsqlc.ListSavedAgentsParams{SeesAll: true, RowLimit: 50})
	if err != nil {
		t.Fatal(err)
	}
	total, err := d.Queries().CountSavedAgents(ctx, dbsqlc.CountSavedAgentsParams{SeesAll: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 || total != 1 || listed[0].Name != "Checkout watcher" || listed[0].OwnerID != ada {
		t.Errorf("the saved agent list holds %d rows (count %d), want only the one saved agent", len(listed), total)
	}
	inStates, err := d.Queries().ListSavedAgentsInStates(ctx, []string{"active"})
	if err != nil || len(inStates) != 1 {
		t.Errorf("saved agents in the active state = %d, %v; want 1", len(inStates), err)
	}
	moved, err := d.Queries().MoveSavedAgentsState(ctx, dbsqlc.MoveSavedAgentsStateParams{ToState: "paused_admin", FromStates: []string{"active"}})
	if err != nil || len(moved) != 1 {
		t.Errorf("moving every active saved agent moved %d rows, %v; want 1", len(moved), err)
	}
	if state := rawScalar[string](t, raw, `SELECT state FROM agents WHERE builtin AND owner_id IS NULL AND workspace_id = '00000000-0000-0000-0000-000000000001'`); state != "active" {
		t.Errorf("the Observer row moved to %s with the saved agents", state)
	}
}

func TestTheSavedAgentQueriesByIDNeverReachTheObserverOrAConnectedAgent(t *testing.T) {
	t.Parallel()
	raw, d := fixtureBefore(t, "backfill_agents")
	runStep(t, raw, d, "backfill_agents", "agents")
	ctx := workspace.With(context.Background(), workspace.Default())
	q := d.Queries()
	for name, id := range map[string]pgtype.UUID{
		"the Observer":      pgUUID(t, rawScalar[string](t, raw, `SELECT id::text FROM agents WHERE builtin AND owner_id IS NULL AND workspace_id = '00000000-0000-0000-0000-000000000001'`)),
		"a connected agent": pgUUID(t, rawScalar[string](t, raw, `SELECT id::text FROM agents WHERE grant_id IS NOT NULL LIMIT 1`)),
	} {
		if _, err := q.GetSavedAgent(ctx, id); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("GetSavedAgent of %s = %v, want no rows", name, err)
		}
		if err := d.InTx(ctx, func(tq *dbsqlc.Queries) error {
			_, err := tq.LockSavedAgent(ctx, id)
			return err
		}); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("LockSavedAgent of %s = %v, want no rows", name, err)
		}
		if _, err := q.UpdateSavedAgent(ctx, dbsqlc.UpdateSavedAgentParams{ID: id, Name: "renamed", Instructions: pgtype.Text{String: "x", Valid: true}, CostCapUsd: 1, MonthlyCapUsd: 1}); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("UpdateSavedAgent of %s = %v, want no rows", name, err)
		}
		if _, err := q.SetSavedAgentState(ctx, dbsqlc.SetSavedAgentStateParams{ID: id, State: "paused_admin"}); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("SetSavedAgentState of %s = %v, want no rows", name, err)
		}
		if n, err := q.DeleteSavedAgent(ctx, id); err != nil || n != 0 {
			t.Errorf("DeleteSavedAgent of %s removed %d rows, %v; want none", name, n, err)
		}
	}
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM agents WHERE name = 'renamed' OR state <> 'active'`); got != 0 {
		t.Errorf("%d ownerless agents changed", got)
	}
	saved, err := q.InsertSavedAgent(ctx, dbsqlc.InsertSavedAgentParams{Name: "New saved", OwnerKind: "user", OwnerID: pgUUID(t, adaID), Instructions: pgtype.Text{String: "x", Valid: true}, DatasourceUids: []string{}, FolderIds: []pgtype.UUID{}, Tools: []string{}, TellUserIds: []pgtype.UUID{}, TellTeamIds: []pgtype.UUID{}, CostCapUsd: 1, MonthlyCapUsd: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !saved.Builtin {
		t.Error("a saved agent written by old code is not a built-in row")
	}
}
