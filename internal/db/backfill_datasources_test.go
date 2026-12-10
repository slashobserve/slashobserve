package db_test

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const (
	beforeDatasourceBackfill = 65
	datasourceBackfill       = 66
	datasourceBackfillFile   = "migrations/00066_backfill_datasources_and_provisioned_files.sql"
)

func datasourceBackfillUp(t *testing.T) string {
	t.Helper()
	body, err := os.ReadFile(datasourceBackfillFile)
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(strings.TrimPrefix(string(body), "-- +goose Up"), "-- +goose Down")
	return up
}

func seedOldEndpoints(t *testing.T, raw *dbtest.Database, w uuid.UUID) {
	t.Helper()
	for _, sql := range []string{
		`UPDATE mcp_sources SET uid = 'seed-mcp', description = 'Tools', secret_header = 'Authorization', secret = '\x02', allow_private = true,
			discoveries = 3, provisioned = true, audience = 'admins', checked_at = '2026-03-01 00:00:00+00', failure = 'refused' WHERE workspace_id = $1`,
		`INSERT INTO mcp_sources (workspace_id, uid, name, url, checked_at) VALUES ($1, 'plain-mcp', 'Plain', 'https://plain.test/mcp', '2026-03-02 00:00:00+00')`,
		`INSERT INTO mcp_sources (workspace_id, uid, name, url) VALUES ($1, 'fresh-mcp', 'Fresh', 'https://fresh.test/mcp')`,
		`UPDATE grafana_connections SET last_test_at = '2026-03-03 00:00:00+00', last_test_ok = false, last_test_message = 'bad token', last_test_failure_kind = 'credentials' WHERE workspace_id = $1`,
		`INSERT INTO grafana_connections (workspace_id, name, url, token_ciphertext) VALUES ($1, 'Untested', 'https://untested.test', '\x03')`,
		`INSERT INTO grafana_connections (workspace_id, name, url, token_ciphertext, last_test_at, last_test_ok, last_test_message) VALUES ($1, 'Fine', 'https://fine.test', '\x04', '2026-03-04 00:00:00+00', true, '')`,
		`INSERT INTO grafana_sync_items (workspace_id, sync_id, uid, title, outcome, dashboard_id, unverified_panels, placeholder_panels)
			SELECT workspace_id, sync_id, 'second', 'Second', 'updated', (SELECT id FROM dashboards WHERE workspace_id = $1), 2, 1 FROM grafana_sync_items WHERE workspace_id = $1`,
		`INSERT INTO grafana_sync_items (workspace_id, sync_id, uid, title, outcome, error)
			SELECT workspace_id, sync_id, 'third', 'Third', 'failed', 'no access' FROM grafana_sync_items WHERE workspace_id = $1 AND uid = 'seed'`,
		`INSERT INTO grafana_syncs (workspace_id, connection_id, state, finished_at) SELECT workspace_id, id, 'finished', now() FROM grafana_connections WHERE workspace_id = $1 AND name = 'Untested'`,
		`UPDATE model_provider_lists SET models = '[{"id": "m1"}]', fetched_at = '2026-03-05 00:00:00+00', hidden = ARRAY['m2'] WHERE workspace_id = $1`,
		`INSERT INTO model_provider_lists (workspace_id, provider, failure) VALUES ($1, 'environment', 'down')`,
		`UPDATE provisioned_dashboards SET content_sha256 = repeat('a', 64), folder_title = 'Ops', last_error = 'late', updated_at = '2026-03-06 00:00:00+00' WHERE workspace_id = $1`,
		`UPDATE provision_errors SET path = 'broken.json', message = 'bad json', seen_at = '2026-03-07 00:00:00+00' WHERE workspace_id = $1`,
	} {
		raw.Exec(t, strings.ReplaceAll(sql, "$1", "$1::uuid"), w)
	}
}

func TestTheDatasourceBackfillCopiesEveryOldRowAndRunsTwiceToTheSameResult(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeDatasourceBackfill); err != nil {
		t.Fatal(err)
	}
	a, b := dbtest.SeedWorkspace(t, raw), dbtest.SeedWorkspace(t, raw)
	raw.Exec(t, `DELETE FROM provisioned_files`)
	for _, w := range []uuid.UUID{a, b} {
		seedOldEndpoints(t, raw, w)
	}

	if err := db.MigrateTo(t.Context(), d, datasourceBackfill); err != nil {
		t.Fatal(err)
	}

	for _, w := range []uuid.UUID{a, b} {
		count := func(query string) int {
			return rawScalar[int](t, raw, "SELECT count(*)::int FROM "+query, w)
		}
		if got := count("datasources WHERE workspace_id = $1 AND kind = 'tools' AND type = 'mcp'"); got != 3 {
			t.Errorf("%d tools datasources in %s, want 3", got, w)
		}
		if got := count("datasources WHERE workspace_id = $1 AND kind = 'import' AND type = 'grafana'"); got != 3 {
			t.Errorf("%d import datasources in %s, want 3", got, w)
		}
		if got := count("datasources WHERE workspace_id = $1 AND kind = 'query'"); got != 1 {
			t.Errorf("%d query datasources in %s, want the 1 it had", got, w)
		}
		if got := count(`datasources d JOIN mcp_sources m ON m.id = d.id WHERE d.workspace_id = $1 AND d.uid = m.uid AND d.name = m.name AND d.description = 'Tools'
			AND d.audience = 'admins' AND d.provisioned AND d.secrets = '\x02' AND d.secret_names = ARRAY['Authorization']
			AND d.config = '{"url": "https://mcp.seed.test", "secret_header": "Authorization", "allow_private": true, "discoveries": 3}'
			AND d.checked_at = '2026-03-01 00:00:00+00' AND d.check_ok = false AND d.check_message = 'refused' AND d.check_failure_kind IS NULL
			AND d.created_at = m.created_at AND d.updated_at = m.updated_at AND d.created_by IS NOT DISTINCT FROM m.created_by`); got != 1 {
			t.Errorf("the failed MCP source of %s was not copied with its fields", w)
		}
		if got := count(`datasources WHERE workspace_id = $1 AND uid = 'plain-mcp' AND check_ok AND check_message IS NULL AND secrets IS NULL AND secret_names = '{}'
			AND config = '{"url": "https://plain.test/mcp", "allow_private": false, "discoveries": 0}' AND description IS NULL AND audience = 'everyone'`); got != 1 {
			t.Errorf("the checked MCP source of %s without a secret was not copied as ok", w)
		}
		if got := count("datasources WHERE workspace_id = $1 AND uid = 'fresh-mcp' AND checked_at IS NULL AND check_ok IS NULL AND check_message IS NULL"); got != 1 {
			t.Errorf("the unchecked MCP source of %s did not keep its check fields null", w)
		}
		if got := count(`datasources d JOIN grafana_connections g ON g.id = d.id WHERE d.workspace_id = $1 AND g.name = 'Seed' AND d.uid = 'grafana-' || replace(g.id::text, '-', '')
			AND d.name = 'Seed' AND d.config = '{"url": "https://grafana.seed.test"}' AND d.secrets = g.token_ciphertext AND d.secret_names = ARRAY['token'] AND d.audience = 'admins' AND NOT d.provisioned
			AND d.checked_at = '2026-03-03 00:00:00+00' AND d.check_ok = false AND d.check_message = 'bad token' AND d.check_failure_kind = 'credentials'
			AND d.created_at = g.created_at AND d.updated_at = g.updated_at`); got != 1 {
			t.Errorf("the tested Grafana connection of %s was not copied with its fields", w)
		}
		if got := count("datasources WHERE workspace_id = $1 AND type = 'grafana' AND name = 'Untested' AND checked_at IS NULL AND check_ok IS NULL AND check_message IS NULL AND check_failure_kind IS NULL"); got != 1 {
			t.Errorf("the untested Grafana connection of %s did not get null check fields", w)
		}
		if got := count("datasources WHERE workspace_id = $1 AND type = 'grafana' AND name = 'Fine' AND check_ok AND check_message IS NULL AND check_failure_kind IS NULL"); got != 1 {
			t.Errorf("the passing Grafana connection of %s did not get an empty message as null", w)
		}
		if got := count("mcp_source_tools WHERE workspace_id = $1 AND datasource_id = source_id"); got != 1 {
			t.Errorf("%d tools point at their datasource in %s, want 1", got, w)
		}
		if got := count("grafana_syncs WHERE workspace_id = $1 AND datasource_id = connection_id"); got != 2 {
			t.Errorf("%d syncs point at their datasource in %s, want 2", got, w)
		}
		if got := count(`grafana_syncs WHERE workspace_id = $1 AND jsonb_array_length(items) = 3
			AND items -> 0 = '{"uid": "seed", "title": "Seed", "outcome": "imported", "unverified_panels": 0, "placeholder_panels": 0}'
			AND items -> 1 ->> 'uid' = 'second' AND items -> 1 ->> 'outcome' = 'updated' AND (items -> 1 ->> 'unverified_panels')::int = 2 AND items -> 1 ->> 'dashboard_id' IS NOT NULL
			AND items -> 2 ->> 'error' = 'no access' AND items -> 2 -> 'dashboard_id' IS NULL`); got != 1 {
			t.Errorf("the sync items of %s were not copied in order", w)
		}
		if got := count("grafana_syncs WHERE workspace_id = $1 AND items = '[]'::jsonb"); got != 1 {
			t.Errorf("%d syncs without items in %s, want the 1 that had none", got, w)
		}
		if got := count(`model_providers WHERE workspace_id = $1 AND uid = 'seed' AND listed_models = '[{"id": "m1"}]' AND listed_at = '2026-03-05 00:00:00+00'
			AND list_failure IS NULL AND hidden_models = ARRAY['m2']`); got != 1 {
			t.Errorf("the model list of %s was not copied", w)
		}
		for kind, want := range map[string]int{"provisioned": 1, "applied": 1, "error": 1} {
			if got := count("provisioned_files WHERE workspace_id = $1 AND kind = '" + kind + "'"); got != want {
				t.Errorf("%d %s files in %s, want %d", got, kind, w, want)
			}
		}
		if got := count(`provisioned_files WHERE workspace_id = $1 AND kind = 'provisioned' AND path = 'seed.json' AND dashboard_id = (SELECT id FROM dashboards WHERE workspace_id = $1)
			AND content_sha256 = repeat('a', 64) AND folder_title = 'Ops' AND last_error = 'late' AND applied_by_id IS NULL AND updated_at = '2026-03-06 00:00:00+00'`); got != 1 {
			t.Errorf("the provisioned dashboard of %s was not copied", w)
		}
		if got := count(`provisioned_files WHERE workspace_id = $1 AND kind = 'applied' AND path = 'seed.json' AND dashboard_id = (SELECT id FROM dashboards WHERE workspace_id = $1)
			AND folder_title IS NULL AND last_error = '' AND applied_by_id IS NOT NULL`); got != 1 {
			t.Errorf("the applied dashboard of %s was not copied", w)
		}
		if got := count(`provisioned_files WHERE workspace_id = $1 AND kind = 'error' AND path = 'broken.json' AND dashboard_id IS NULL AND content_sha256 IS NULL
			AND last_error = 'bad json' AND updated_at = '2026-03-07 00:00:00+00'`); got != 1 {
			t.Errorf("the provision error of %s was not copied", w)
		}
	}
	for _, c := range []struct {
		name, got, want string
	}{
		{"endpoints", `datasources WHERE kind <> 'query'`, `(SELECT count(*) FROM mcp_sources) + (SELECT count(*) FROM grafana_connections)`},
		{"provisioned files", `provisioned_files`, `(SELECT count(*) FROM provisioned_dashboards) + (SELECT count(*) FROM applied_dashboards) + (SELECT count(*) FROM provision_errors)`},
	} {
		if got, want := rawScalar[int](t, raw, "SELECT count(*)::int FROM "+c.got), rawScalar[int](t, raw, "SELECT ("+c.want+")::int"); got != want {
			t.Errorf("%d %s copied of %d", got, c.name, want)
		}
	}
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM model_provider_lists WHERE provider = 'environment'`); got != 2 {
		t.Errorf("the environment list rows changed, %d left", got)
	}

	const snapshot = `SELECT md5(
		coalesce((SELECT string_agg(x::text, '|' ORDER BY x.id) FROM datasources x), '') ||
		coalesce((SELECT string_agg(x::text, '|' ORDER BY x.workspace_id, x.source_id, x.name) FROM mcp_source_tools x), '') ||
		coalesce((SELECT string_agg(x::text, '|' ORDER BY x.id) FROM grafana_syncs x), '') ||
		coalesce((SELECT string_agg(x::text, '|' ORDER BY x.id) FROM model_providers x), '') ||
		coalesce((SELECT string_agg(x::text, '|' ORDER BY x.workspace_id, x.path, x.kind) FROM provisioned_files x), ''))`
	before := rawScalar[string](t, raw, snapshot)
	raw.Exec(t, datasourceBackfillUp(t))
	if after := rawScalar[string](t, raw, snapshot); after != before {
		t.Error("running the backfill a second time changed rows")
	}
}

func TestTheDatasourceBackfillStopsAndNamesAUidTwoSourcesShare(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeDatasourceBackfill); err != nil {
		t.Fatal(err)
	}
	w := dbtest.SeedWorkspace(t, raw)
	raw.Exec(t, `UPDATE mcp_sources SET uid = 'shared' WHERE workspace_id = $1`, w)
	raw.Exec(t, `UPDATE datasources SET uid = 'shared' WHERE workspace_id = $1`, w)

	err := db.MigrateTo(t.Context(), d, datasourceBackfill)
	if err == nil || !strings.Contains(err.Error(), "shared") {
		t.Fatalf("migrating over a shared uid = %v, want a refusal naming it", err)
	}
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM datasources WHERE kind <> 'query'`); got != 0 {
		t.Errorf("%d rows were copied before the refusal", got)
	}
}

func TestTheDatasourceBackfillStopsOnAGeneratedGrafanaUidAlreadyTaken(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeDatasourceBackfill); err != nil {
		t.Fatal(err)
	}
	w := dbtest.SeedWorkspace(t, raw)
	raw.Exec(t, `UPDATE mcp_sources SET uid = 'seed-mcp' WHERE workspace_id = $1`, w)
	raw.Exec(t, `UPDATE datasources SET uid = (SELECT 'grafana-' || replace(id::text, '-', '') FROM grafana_connections WHERE workspace_id = $1) WHERE workspace_id = $1`, w)

	err := db.MigrateTo(t.Context(), d, datasourceBackfill)
	if err == nil || !strings.Contains(err.Error(), "grafana-") {
		t.Fatalf("migrating over a taken Grafana uid = %v, want a refusal naming it", err)
	}
}

func TestTheOldDatasourceQueriesStayTheSameAfterTheBackfill(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	datasourceOf(t, raw, "prom", "query", "prometheus")
	raw.Exec(t, `UPDATE datasources SET config = '{"address": "http://prom.test"}' WHERE uid = 'prom'`)
	raw.Exec(t, `INSERT INTO mcp_sources (workspace_id, uid, name, url, audience) VALUES ($1, 'code', 'Code', 'https://tools.test/mcp', 'admins')`, workspace.DefaultID)
	raw.Exec(t, `INSERT INTO grafana_connections (workspace_id, name, url, token_ciphertext) VALUES ($1, 'Graf', 'https://grafana.test', '\x01')`, workspace.DefaultID)
	raw.Exec(t, datasourceBackfillUp(t))
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM datasources`); got != 3 {
		t.Fatalf("%d datasources after the backfill, want 3", got)
	}
	grafana := rawScalar[string](t, raw, `SELECT uid FROM datasources WHERE type = 'grafana'`)
	ctx := workspace.With(t.Context(), workspace.Default())
	q := raw.Queries()

	rows, err := q.ListDatasources(ctx)
	if err != nil || len(rows) != 1 || rows[0].Uid != "prom" {
		t.Errorf("ListDatasources = %v, %v, want only prom", rows, err)
	}
	if n, err := q.CountDatasources(ctx); err != nil || n != 1 {
		t.Errorf("CountDatasources = %d, %v, want 1", n, err)
	}
	for _, uid := range []string{"code", grafana} {
		if _, err := q.GetDatasource(ctx, uid); err == nil {
			t.Errorf("GetDatasource(%s) found a row that is not a query datasource", uid)
		}
		if n, err := q.DeleteDatasource(ctx, uid); err != nil || n != 0 {
			t.Errorf("DeleteDatasource(%s) = %d, %v, want nothing deleted", uid, n, err)
		}
	}
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM datasources`); got != 3 {
		t.Errorf("%d datasources remain, want 3", got)
	}
	if uids, err := q.AdminsOnlyDatasourceUIDs(ctx); err != nil || len(uids) != 0 {
		t.Errorf("AdminsOnlyDatasourceUIDs = %v, %v, want none although the copied rows are for Admins", uids, err)
	}
	users, err := q.ListOutboundUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range users {
		if u.Kind == "datasource" && u.Name != "prom" {
			t.Errorf("the outbound users list the %s datasource", u.Name)
		}
	}
}
