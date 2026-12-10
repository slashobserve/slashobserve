package db_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const readsOfTheOldDatasourceRequests = `SELECT coalesce(string_agg(proname, ',' ORDER BY proname), '') FROM pg_proc
	WHERE pronamespace = 'public'::regnamespace AND prosrc ~ 'datasource_access_requests'`

func TestAnAccessRequestIsOpenByItsDecisionAndItsTargetAndDownReadsTheOldColumns(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	board := dashboardIn(w.a, t, q, pgtype.UUID{}, w.user, "Board")
	insert := func(target, kind, decision, age string) string {
		return rawScalar[string](t, raw, `INSERT INTO access_requests (workspace_id, id, target_kind, target_id, dashboard_id, requester_kind, requester_id, requester_name, granters, decision, decided_at, created_at)
			VALUES ($1, gen_random_uuid(), $2::text, $3::uuid, CASE WHEN $2::text = 'dashboard' THEN $3::uuid END, 'user', $4, 'Ada', '{}', $5::text, CASE WHEN $5::text IS NOT NULL THEN now() END, now() - $6::interval)
			RETURNING id::text`, w.aID, kind, target, w.user, pgtype.Text{String: decision, Valid: decision != ""}, age)
	}
	source := rawScalar[string](t, raw, `INSERT INTO datasources (workspace_id, uid, type, name, config) VALUES ($1, 'loki', 'loki', 'Logs', '{}') RETURNING id::text`, w.aID)
	dashboard := board.ID.String()
	requests := map[string]string{
		"superseded":         insert(dashboard, "dashboard", "", "2 days"),
		"granted":            insert(dashboard, "dashboard", "granted", "1 day"),
		"declined":           insert(source, "datasource", "declined", "2 days"),
		"open":               insert(source, "datasource", "", "1 day"),
		"older than 30 days": insert(gen(t, raw), "datasource", "", "31 days"),
	}
	openness := func() map[string]bool {
		out := map[string]bool{}
		for name, id := range requests {
			out[name] = rawScalar[bool](t, raw, `SELECT access_request_open(r) FROM access_requests r WHERE id = $1`, id)
		}
		return out
	}
	for name, open := range openness() {
		if open != (name == "open") {
			t.Errorf("the %s request is open = %v", name, open)
		}
	}
	if got := rawScalar[string](t, raw, readsOfTheOldDatasourceRequests); got != "schema_problems" {
		t.Errorf("functions reading datasource_access_requests = %q, want only the backfill check", got)
	}

	if err := db.MigrateDownTo(t.Context(), raw.DB, mustVersion(t, "read_access_requests_from_one_table")-1); err != nil {
		t.Fatal(err)
	}
	if !openness()["granted"] {
		t.Error("after the way back a request granted only by its decision is closed, want the old granted_at rule")
	}
	if got := rawScalar[string](t, raw, readsOfTheOldDatasourceRequests); got != "inbox_reason,schema_problems" {
		t.Errorf("functions reading datasource_access_requests after the way back = %q", got)
	}
}

func gen(t *testing.T, raw *dbtest.Database) string {
	t.Helper()
	return rawScalar[string](t, raw, `SELECT gen_random_uuid()::text`)
}
