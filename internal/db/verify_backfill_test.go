package db_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const beforeVerification = 98

func TestTheUpgradeStopsWithTheProblemsWhenTheBackfillLeftARowBehind(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeVerification); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, `INSERT INTO audit_export_cursor (xid, seq, occurred_at) VALUES ('5'::xid8, 3, now())`)

	_, err := d.Migrate(t.Context())
	if err == nil || !strings.Contains(err.Error(), "the v0.1.8 backfill left rows behind") || !strings.Contains(err.Error(), "the audit export job state is behind audit_export_cursor") {
		t.Fatalf("migrating over a cursor the job state does not hold = %v, want the problem named", err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_proc WHERE proname = 'schema_problems'`); n != 0 {
		t.Error("the failed verification left its function behind")
	}

	raw.Exec(t, `INSERT INTO jobs (name, every_seconds, next_run_at, state) VALUES ('audit_export', 600, now(), '{"xid": "5", "seq": 3}')`)
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatalf("migrating once the job state holds the cursor: %v", err)
	}
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM schema_problems()`); got != 0 {
		t.Errorf("%d problems after the repair", got)
	}
}

func TestAnInstallWithNothingToCopyPassesTheVerification(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM schema_problems()`); got != 0 {
		t.Errorf("%d problems on an empty install", got)
	}
}

func execWithoutKeys(t *testing.T, raw *dbtest.Database, statements map[string][]any) {
	t.Helper()
	tx, err := raw.SQLDB(t).BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(t.Context(), "SET LOCAL session_replication_role = replica"); err != nil {
		t.Fatal(err)
	}
	for stmt, args := range statements {
		if _, err := tx.ExecContext(t.Context(), stmt, args...); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func schemaProblems(t *testing.T, raw *dbtest.Database) string {
	t.Helper()
	return rawScalar[string](t, raw, `SELECT COALESCE(string_agg(p, E'\n' ORDER BY p), '') FROM schema_problems() p`)
}

func TestEveryPersonStateAndWorkspaceMergeRuleNamesWhatIsMissing(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	ws, user, dash, obs := workspace.DefaultID, uuid.New(), uuid.New(), uuid.New()
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO dashboard_stars (workspace_id, user_id, dashboard_id) VALUES ($1, $2, $3)`:                                                                                                                      {ws, user, dash},
		`INSERT INTO home_dashboards (workspace_id, user_id, dashboard_id) VALUES ($1, $2, $3)`:                                                                                                                      {ws, user, dash},
		`INSERT INTO inbox_item_states (workspace_id, user_id, seq, unread) VALUES ($1, $2, 1, true)`:                                                                                                                {ws, user},
		`INSERT INTO inbox_cursors (workspace_id, user_id, read_xid, read_seq) VALUES ($1, $2, '1'::xid8, 1)`:                                                                                                        {ws, user},
		`INSERT INTO observation_pins (workspace_id, observation_id, dashboard_id, annotation_id) VALUES ($1, $2, $3, gen_random_uuid())`:                                                                            {ws, obs, dash},
		`INSERT INTO observation_dashboards (workspace_id, observation_id, dashboard_id, created_by_kind, created_by_id) VALUES ($1, $2, $3, 'user', $4)`:                                                            {ws, obs, dash, user},
		`INSERT INTO datasource_access_requests (id, workspace_id, datasource_id, requester_id, requester_name, activity_seq) VALUES (gen_random_uuid(), $1, gen_random_uuid(), $2, 'Ada', 1)`:                       {ws, user},
		`INSERT INTO access_requests (id, workspace_id, dashboard_id, requester_kind, requester_id, requester_name, granters, created_at) VALUES (gen_random_uuid(), $1, $2, 'user', $3, 'Ada', '{}', '2020-01-01')`: {ws, dash, user},
		`INSERT INTO dashboard_views (workspace_id, user_id, dashboard_id) VALUES ($1, $2, $3)`:                                                                                                                      {ws, user, dash},
	})

	got := schemaProblems(t, raw)
	for _, want := range []string{
		"person_state star rows and dashboard_stars differ in workspace " + ws + ": 0 in the new table, 1 in the old one",
		"person_state home rows and home_dashboards differ",
		"person_state inbox_item rows and inbox_item_states differ",
		"person_state inbox_cursor rows and inbox_cursors differ",
		"observation_links pin rows and observation_pins differ",
		"observation_links link rows and observation_dashboards differ",
		"datasource access requests in access_requests and datasource_access_requests differ",
		"workspace " + ws + " holds 1 access requests of a dashboard or observation without their target_kind and target_id",
		"workspace " + ws + " holds 1 access requests with no decision that are no longer open",
		"workspace " + ws + " holds 1 dashboard_views rows without day, views or last_viewed_at",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the problems lack %q:\n%s", want, got)
		}
	}

	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id) VALUES ($1, $2, 'star', 'dashboard', $3)`:  {ws, user, dash},
		`UPDATE access_requests SET target_kind = 'dashboard', target_id = dashboard_id, decision = 'expired', decided_at = now()`: {},
		`UPDATE dashboard_views SET day = current_date, views = 1, last_viewed_at = now()`:                                         {},
	})
	got = schemaProblems(t, raw)
	for _, gone := range []string{"person_state star rows", "without their target_kind", "no longer open", "dashboard_views rows"} {
		if strings.Contains(got, gone) {
			t.Errorf("the problems still hold %q after the repair:\n%s", gone, got)
		}
	}
	if !strings.Contains(got, "person_state home rows") {
		t.Errorf("a rule that was not repaired disappeared:\n%s", got)
	}
}

func TestEveryDatasourceAndProvisionedFileMergeRuleNamesWhatIsMissing(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	ws, src, conn, sync1, sync2, user, dash := workspace.DefaultID, uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	tool := func(name string) string {
		return `INSERT INTO mcp_source_tools (workspace_id, source_id, name, state, description, input_schema, hash) VALUES ($1, $2, '` + name + `', 'offered', '', '{}', repeat('a', 64))`
	}
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO mcp_sources (workspace_id, id, uid, name, url) VALUES ($1, $2, 'mcp-a', 'Tools', 'https://tools.test/mcp')`:                                {ws, src},
		`INSERT INTO grafana_connections (workspace_id, id, name, url, token_ciphertext) VALUES ($1, $2, 'Grafana', 'https://grafana.test', '\x01')`:            {ws, conn},
		`INSERT INTO provisioned_dashboards (workspace_id, path, dashboard_id, content_sha256, folder_title) VALUES ($1, 'a.json', $2, repeat('a', 64), 'Ops')`: {ws, dash},
		`INSERT INTO applied_dashboards (workspace_id, path, dashboard_id, content_sha256, applied_by_id) VALUES ($1, 'a.json', $2, repeat('a', 64), $3)`:       {ws, dash, user},
		`INSERT INTO provision_errors (workspace_id, path, message, seen_at) VALUES ($1, 'b.json', 'bad', now())`:                                               {ws},
		tool("first"):  {ws, src},
		tool("second"): {ws, src},
		`INSERT INTO grafana_syncs (workspace_id, id, connection_id, state, finished_at) VALUES ($1, $2, $4, 'finished', now()), ($1, $3, $4, 'finished', now())`: {ws, sync1, sync2, conn},
		`INSERT INTO grafana_sync_items (workspace_id, sync_id, uid, title, outcome) VALUES ($1, $2, 'x', 'X', 'imported')`:                                       {ws, sync1},
		`INSERT INTO model_providers (workspace_id, id, uid, kind, label, models) VALUES ($1, gen_random_uuid(), 'prov', 'anthropic', 'Prov', ARRAY['m'])`:        {ws},
		`INSERT INTO model_provider_lists (workspace_id, provider, failure) VALUES ($1, 'prov', 'down')`:                                                          {ws},
	})

	execWithoutKeys(t, raw, map[string][]any{
		`UPDATE mcp_source_tools SET datasource_id = gen_random_uuid() WHERE name = 'second'`: {},
		`UPDATE grafana_syncs SET datasource_id = gen_random_uuid() WHERE id = $1`:            {sync2},
	})

	got := schemaProblems(t, raw)
	for _, want := range []string{
		"datasources of kind tools and mcp_sources differ in workspace " + ws + ": 0 in the new table, 1 in the old one",
		"datasources of kind import and grafana_connections differ in workspace " + ws + ": 0 in the new table, 1 in the old one",
		"provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors differ in workspace " + ws + ": 0 in the new table, 3 in the old one",
		"mcp_source_tools with a datasource_id and all mcp_source_tools differ in workspace " + ws + ": 1 in the new table, 2 in the old one",
		"grafana_syncs with a datasource_id and all grafana_syncs differ in workspace " + ws + ": 1 in the new table, 2 in the old one",
		"workspace " + ws + " holds 2 mcp_source_tools or grafana_syncs that point at a datasource other than their source or connection",
		"workspace " + ws + " holds 1 grafana_syncs whose items differ in number from their grafana_sync_items rows",
		"workspace " + ws + " holds 1 model_provider_lists rows that their provider does not show a copy of",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the problems lack %q:\n%s", want, got)
		}
	}

	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO datasources (workspace_id, id, uid, kind, type, name, config) VALUES ($1, $2, 'mcp-a', 'tools', 'mcp', 'Tools', '{}')`:                 {ws, src},
		`INSERT INTO datasources (workspace_id, id, uid, kind, type, name, config) VALUES ($1, $2, 'grafana-a', 'import', 'grafana', 'Grafana', '{}')`:      {ws, conn},
		`INSERT INTO provisioned_files (workspace_id, path, kind) VALUES ($1, 'a.json', 'provisioned'), ($1, 'a.json', 'applied'), ($1, 'b.json', 'error')`: {ws},
		`UPDATE mcp_source_tools SET datasource_id = source_id`:                  {},
		`UPDATE grafana_syncs SET datasource_id = connection_id`:                 {},
		`UPDATE grafana_syncs SET items = '[{"uid": "x"}]'::jsonb WHERE id = $1`: {sync1},
		`UPDATE model_providers SET listed_at = now()`:                           {},
	})
	got = schemaProblems(t, raw)
	for _, gone := range []string{"datasources of kind", "provisioned_files and", "mcp_source_tools with", "grafana_syncs with", "point at a datasource", "whose items differ", "model_provider_lists rows"} {
		if strings.Contains(got, gone) {
			t.Errorf("the problems still hold %q after the repair:\n%s", gone, got)
		}
	}
}
