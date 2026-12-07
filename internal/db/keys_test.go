package db_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const versionKey = "the key names a dashboard version by (dashboard_id, version), and the dashboard id already fixes the workspace"

const rowIDKey = "the key names one row by its uuid, which already fixes the workspace"

var plainKeys = map[string]string{
	"agent_requests_committed_version_fkey": versionKey,
	"evidence_pins_dashboard_version_fkey":  versionKey,
	"imports_version_fkey":                  versionKey,
	"threads_dashboard_version_fkey":        versionKey,
	"threads_resolved_by_version_fkey":      versionKey,
	"agent_trigger_firings_agent_id_fkey":   rowIDKey,
	"agent_trigger_firings_trigger_id_fkey": rowIDKey,
	"agent_triggers_agent_id_fkey":          rowIDKey,
}

func TestEveryKeyBetweenTablesInAWorkspaceNamesTheWorkspaceOrIsListed(t *testing.T) {
	d := dbtest.New(t)
	rows, err := d.SQLDB(t).QueryContext(t.Context(), `
		SELECT k.conname,
		       NOT EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = k.conrelid AND a.attname = 'workspace_id' AND a.attnum = ANY (k.conkey))
		FROM pg_constraint k
		WHERE k.contype = 'f' AND k.connamespace = 'public'::regnamespace
		  AND EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = k.conrelid AND a.attname = 'workspace_id' AND NOT a.attisdropped)
		  AND EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = k.confrelid AND a.attname = 'workspace_id' AND NOT a.attisdropped)
		ORDER BY k.conname`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	plain := map[string]bool{}
	for rows.Next() {
		var name string
		var leavesWorkspaceOut bool
		if err := rows.Scan(&name, &leavesWorkspaceOut); err != nil {
			t.Fatal(err)
		}
		plain[name] = leavesWorkspaceOut
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, name := range slices.Sorted(maps.Keys(plain)) {
		if _, listed := plainKeys[name]; plain[name] && !listed {
			t.Errorf("%s is a key between two tables in a workspace without workspace_id; make it composite on (workspace_id, id) or list it with its reason", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(plainKeys)) {
		if leavesOut, found := plain[name]; !found || !leavesOut {
			t.Errorf("%s is listed as a plain key but is no longer one; take it off the list", name)
		}
	}
}
