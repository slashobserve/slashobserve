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
