package db_test

import (
	"strings"
	"testing"
)

const (
	checkoutBoard   = "4ca0a321-6a8b-4123-a889-9b901b979994"
	dataAccessBoard = "1cd9edc7-1717-4abf-b64b-f897711195ff"
	provisioningID  = "6f1e0c52-7072-4f76-8973-696f6e696e67"
)

const dashboardExtras = `
SET session_replication_role = replica;
UPDATE agents SET builtin = true WHERE owner_id IS NOT NULL AND grant_id IS NULL AND service_account_id IS NULL;
INSERT INTO dashboard_health (dashboard_id, version, checked_at, skipped, issues, workspace_id) VALUES
  ('${checkout}', 1, '2026-12-09 10:00:00+00', '', '[{"code": "slow"}]', '00000000-0000-0000-0000-000000000001');
INSERT INTO imports (id, dashboard_id, version, source, importer_version, original, mapping, summary, datasources, report, title, created_by_kind, created_by_id, created_by_name, grafana_uid, workspace_id) VALUES
  ('1b000000-0000-0000-0000-000000000001', '${checkout}', 1, 'grafana', 1, '\x7b7d', '{"a": null}', '{"grafana_version": 3}', '[]', '{"counts": {"panels": 2}}', 'Checkout import', 'user', '${ada}', 'Ada', 'ab-12', '00000000-0000-0000-0000-000000000001'),
  ('1b000000-0000-0000-0000-000000000002', '${dataAccess}', 1, 'grafana', 1, '\x7b7d', '{}', '{}', '[]', '{}', 'No uid import', 'user', '${ada}', 'Ada', '', '00000000-0000-0000-0000-000000000001');
INSERT INTO dashboards SELECT (jsonb_populate_record(NULL::dashboards, to_jsonb(d) || '{"id": "d0000000-0000-0000-0000-000000000001", "title": "Adopted starter"}'::jsonb)).* FROM dashboards d WHERE d.id = '${checkout}';
INSERT INTO starter_content (key, ref, workspace_id) VALUES ('audit/dashboards/adopted', 'd0000000-0000-0000-0000-000000000001', '00000000-0000-0000-0000-000000000001');
INSERT INTO dashboards SELECT (jsonb_populate_record(NULL::dashboards, to_jsonb(d) || jsonb_build_object('id', 'd0000000-0000-0000-0000-000000000002', 'title', 'Provisioned', 'created_by_kind', 'service_account', 'created_by_id', '${principal}'))).* FROM dashboards d WHERE d.id = '${checkout}';
`

func TestTheDashboardRecordBackfillMovesHealthImportsAndStarters(t *testing.T) {
	t.Parallel()
	raw, d := fixtureBefore(t, "backfill_dashboard_records")
	raw.Exec(t, strings.NewReplacer("${checkout}", checkoutBoard, "${dataAccess}", dataAccessBoard, "${ada}", adaID, "${principal}", provisioningID).Replace(dashboardExtras))

	runStep(t, raw, d, "backfill_dashboard_records", "dashboards")

	if got := rawScalar[string](t, raw, `SELECT concat_ws('|', health->>'version', health->>'checked_at', health->>'skipped', health->'issues'->0->>'code') FROM dashboards WHERE id = $1`, checkoutBoard); got != "1|2026-12-09T10:00:00.000000Z||slow" {
		t.Errorf("the health record is %q", got)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM dashboards WHERE health IS NOT NULL`); n != 1 {
		t.Errorf("%d dashboards have health, want 1", n)
	}
	if got := rawScalar[string](t, raw, `SELECT concat_ws('|', import->>'grafana_uid', import->'summary'->>'grafana_version', import->>'title', import->>'created_by_name', import->>'id', import->>'created_at' IS NOT NULL) FROM dashboards WHERE id = $1`, checkoutBoard); got != "ab-12|3|Checkout import|Ada|1b000000-0000-0000-0000-000000000001|t" {
		t.Errorf("the import record is %q", got)
	}
	if !rawScalar[bool](t, raw, `SELECT import->'mapping' = '{"a": null}'::jsonb AND import->'report' = '{"counts": {"panels": 2}}'::jsonb AND NOT import ? 'original' FROM dashboards WHERE id = $1`, checkoutBoard) {
		t.Error("the import record changed the mapping or report, or kept the original")
	}
	if rawScalar[bool](t, raw, `SELECT import ? 'grafana_uid' FROM dashboards WHERE id = $1`, dataAccessBoard) {
		t.Error("an import with no Grafana uid kept an empty uid key")
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM dashboards WHERE import IS NOT NULL`); n != 2 {
		t.Errorf("%d dashboards have an import record, want 2", n)
	}
	starters := rawScalar[int](t, raw, `SELECT count(*)::int FROM dashboards WHERE created_via = 'starter' AND folder_id = '0a5bd960-b2f8-4379-9bc2-3daad976ce3f'`)
	if starters != 4 {
		t.Errorf("%d audit dashboards are starters, want the 4 the provisioning principal made in the Admins-only folder", starters)
	}
	if got := rawScalar[string](t, raw, `SELECT string_agg(title, ',' ORDER BY title) FROM dashboards WHERE created_via = 'starter' AND folder_id <> '0a5bd960-b2f8-4379-9bc2-3daad976ce3f'`); got != "Adopted starter" {
		t.Errorf("starters outside the audit folder are %q, want the one recorded in starter_content", got)
	}
	for _, id := range []string{checkoutBoard, "d0000000-0000-0000-0000-000000000002"} {
		if via := rawScalar[string](t, raw, `SELECT created_via FROM dashboards WHERE id = $1`, id); via != "direct" {
			t.Errorf("dashboard %s became %s", id, via)
		}
	}
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatalf("migrating on to the head: %v", err)
	}
}
