package db_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const environmentListBackfillFile = "00071_backfill_environment_model_list.sql"

func TestTheEnvironmentModelListMovesIntoAWorkspaceSettingOnceAndDownRemovesIt(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 70); err != nil {
		t.Fatal(err)
	}
	a, b := dbtest.SeedWorkspace(t, raw), dbtest.SeedWorkspace(t, raw)
	raw.Exec(t, `INSERT INTO model_provider_lists (workspace_id, provider, models, fetched_at, failure, hidden)
		VALUES ($1, 'environment', '[{"id": "m1", "label": "M1"}]', '2026-03-05 00:00:00+00', NULL, ARRAY['m2'])`, a)
	raw.Exec(t, `INSERT INTO model_provider_lists (workspace_id, provider, failure) VALUES ($1, 'environment', 'down')`, b)

	if err := db.MigrateTo(t.Context(), d, 71); err != nil {
		t.Fatal(err)
	}
	value := func(w any) string {
		return rawScalar[string](t, raw, `SELECT (value::jsonb)::text FROM workspace_settings WHERE workspace_id = $1 AND key = 'model_list.environment' AND source = 'workspace'`, w)
	}
	if got, want := value(a), `{"hidden": ["m2"], "models": [{"id": "m1", "label": "M1"}], "failure": null, "listed_at": "2026-03-05T00:00:00+00:00"}`; got != want {
		t.Errorf("the listed workspace holds %s, want %s", got, want)
	}
	if got, want := value(b), `{"hidden": [], "models": [], "failure": "down", "listed_at": null}`; got != want {
		t.Errorf("the failed workspace holds %s, want %s", got, want)
	}
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM workspace_settings WHERE key = 'model_list.environment'`); got != 2 {
		t.Errorf("%d environment lists copied, want 2", got)
	}

	raw.Exec(t, `UPDATE workspace_settings SET value = '{}' WHERE workspace_id = $1 AND key = 'model_list.environment'`, a)
	raw.Exec(t, migrationUp(t, environmentListBackfillFile))
	if got := rawScalar[string](t, raw, `SELECT value FROM workspace_settings WHERE workspace_id = $1 AND key = 'model_list.environment'`, a); got != "{}" {
		t.Errorf("running the copy again replaced a list: %s", got)
	}

	raw.Exec(t, migrationDown(t, environmentListBackfillFile))
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM workspace_settings WHERE key = 'model_list.environment'`); got != 0 {
		t.Errorf("%d environment lists left after going down", got)
	}
}
