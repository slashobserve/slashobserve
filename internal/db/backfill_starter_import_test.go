package db_test

import (
	"testing"
)

const (
	auditFolderID   = "0a5bd960-b2f8-4379-9bc2-3daad976ce3f"
	adoptedFolderID = "f0000000-0000-0000-0000-0000000000a1"
	unseededID      = "00000000-0000-0000-0000-0000000000b3"
)

const starterImportExtras = `
SET session_replication_role = replica;
INSERT INTO workspaces (id, slug, name) VALUES ('00000000-0000-0000-0000-0000000000b2', 'adopted', 'Adopted'), ('00000000-0000-0000-0000-0000000000b3', 'unseeded', 'Unseeded');
INSERT INTO starter_content (key, ref, seeded_at, workspace_id) VALUES
  ('audit/folder', 'f0000000-0000-0000-0000-0000000000a1', '2026-03-04 05:06:07.123456+00', '00000000-0000-0000-0000-0000000000b2'),
  ('audit/dashboards/overview', 'd0000000-0000-0000-0000-0000000000a1', '2026-03-04 05:06:08+00', '00000000-0000-0000-0000-0000000000b3');
`

func TestTheStarterImportBackfillKeepsEachWorkspacesAuditFolderAndImportTime(t *testing.T) {
	t.Parallel()
	raw, d := fixtureBefore(t, "record_starter_import")
	raw.Exec(t, starterImportExtras)

	runStep(t, raw, d, "record_starter_import")

	imported := func(workspace string) (folder, at string) {
		return rawScalar[string](t, raw, `SELECT coalesce(max(value::jsonb->>'folder_id'), '') FROM workspace_settings WHERE key = 'starter_import' AND workspace_id = $1`, workspace),
			rawScalar[string](t, raw, `SELECT coalesce(max(value::jsonb->>'imported_at'), '') FROM workspace_settings WHERE key = 'starter_import' AND workspace_id = $1`, workspace)
	}
	folder, at := imported("00000000-0000-0000-0000-000000000001")
	if folder != auditFolderID {
		t.Errorf("the first workspace's import records folder %q, want its Audit folder", folder)
	}
	if !rawScalar[bool](t, raw, `SELECT $1::timestamptz = (SELECT seeded_at FROM starter_content WHERE key = 'audit/folder' AND workspace_id = '00000000-0000-0000-0000-000000000001')`, at) {
		t.Errorf("the first workspace's import time %q is not when the Audit folder was seeded", at)
	}
	folder, at = imported("00000000-0000-0000-0000-0000000000b2")
	if folder != adoptedFolderID {
		t.Errorf("an adopted Audit folder was recorded as %q, want %s", folder, adoptedFolderID)
	}
	if at != "2026-03-04T05:06:07.123456Z" {
		t.Errorf("the adopted workspace's import time is %q", at)
	}
	if folder, at = imported(unseededID); folder != "" || at != "" {
		t.Errorf("a workspace with no Audit folder record got an import: %q %q", folder, at)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM workspace_settings WHERE key = 'starter_import'`); n != 2 {
		t.Errorf("%d workspaces hold an import after the step ran twice, want 2", n)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM starter_content`); n != 7 {
		t.Errorf("starter_content holds %d rows, want the old table left whole at 7", n)
	}
}
