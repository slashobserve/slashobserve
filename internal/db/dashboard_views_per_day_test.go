package db_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const (
	beforeDashboardViewsPerDay = 70
	dashboardViewsPerDay       = 71
)

func viewsBeforeTheSwap(t *testing.T) (*dbtest.Database, *db.DB, []uuid.UUID) {
	t.Helper()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeDashboardViewsPerDay); err != nil {
		t.Fatal(err)
	}
	workspaces := []uuid.UUID{dbtest.SeedWorkspace(t, raw), dbtest.SeedWorkspace(t, raw)}
	for _, w := range workspaces {
		raw.Exec(t, `UPDATE dashboard_views SET viewed_at = '2026-01-08 23:30:00+00', day = NULL, views = NULL, last_viewed_at = NULL WHERE workspace_id = $1`, w)
		raw.Exec(t, `UPDATE dashboard_viewers SET seen_at = '2026-01-09 00:10:00+00' WHERE workspace_id = $1`, w)
		raw.Exec(t, `DELETE FROM dashboard_view_days WHERE workspace_id = $1`, w)
		raw.Exec(t, `INSERT INTO dashboard_view_days (workspace_id, dashboard_id, user_id, day)
			SELECT workspace_id, dashboard_id, user_id, d::date FROM dashboard_views, (VALUES ('2026-01-07'), ('2026-01-08'), ('2026-01-09')) AS days(d) WHERE workspace_id = $1`, w)
	}
	return raw, d, workspaces
}

func TestTheDashboardViewSwapKeepsOneRowForEveryPersonDashboardAndDay(t *testing.T) {
	t.Parallel()
	raw, d, workspaces := viewsBeforeTheSwap(t)
	if err := db.MigrateTo(t.Context(), d, dashboardViewsPerDay); err != nil {
		t.Fatal(err)
	}
	for _, w := range workspaces {
		count := func(query string) int {
			return rawScalar[int](t, raw, "SELECT count(*)::int FROM dashboard_views WHERE workspace_id = $1 AND "+query, w)
		}
		if got := count("true"); got != 3 {
			t.Errorf("workspace %s has %d view rows, want one for each of its 3 days", w, got)
		}
		if got := count("day = '2026-01-09' AND views = 1 AND last_viewed_at = '2026-01-09 00:10:00+00'"); got != 1 {
			t.Errorf("the latest day of %s lost the last time the person was seen", w)
		}
		if got := count("day = '2026-01-08' AND views = 1 AND last_viewed_at = '2026-01-08 00:00:00+00'"); got != 1 {
			t.Errorf("the earlier day 2026-01-08 of %s was not copied", w)
		}
		if got := count("day = '2026-01-07' AND views = 1 AND last_viewed_at = '2026-01-07 00:00:00+00'"); got != 1 {
			t.Errorf("the earlier day 2026-01-07 of %s was not copied", w)
		}
		if got := count("day >= '2026-01-08'"); got != 2 {
			t.Errorf("workspace %s counts %d views since 2026-01-08, want 2 as the old day table did", w, got)
		}
		if got := rawScalar[string](t, raw, `SELECT to_char(max(last_viewed_at) AT TIME ZONE 'utc', 'YYYY-MM-DD HH24:MI') FROM dashboard_views WHERE workspace_id = $1`, w); got != "2026-01-09 00:10" {
			t.Errorf("the last viewed time of %s moved to %s", w, got)
		}
	}
	refusedBy(t, raw, uniqueViolation, "dashboard_views_pkey", `INSERT INTO dashboard_views (workspace_id, user_id, dashboard_id, day)
		SELECT workspace_id, user_id, dashboard_id, day FROM dashboard_views LIMIT 1`)
	raw.Exec(t, `INSERT INTO dashboard_views (workspace_id, user_id, dashboard_id)
		SELECT workspace_id, user_id, dashboard_id FROM dashboard_views LIMIT 1`)
}

func TestTheDashboardHealthViewReadsTheLastViewedTimeOfTheMergedTable(t *testing.T) {
	t.Parallel()
	raw, d, workspaces := viewsBeforeTheSwap(t)
	if err := db.MigrateTo(t.Context(), d, dashboardViewsPerDay); err != nil {
		t.Fatal(err)
	}
	for _, w := range workspaces {
		tx, err := raw.SQLDB(t).BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if _, err := tx.ExecContext(t.Context(), `SELECT set_config('slashobserve.workspace_id', $1, true)`, w.String()); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRowContext(t.Context(), `SELECT to_char(last_viewed_at AT TIME ZONE 'utc', 'YYYY-MM-DD HH24:MI') FROM dashboard_health_status`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		_ = tx.Rollback()
		if got != "2026-01-09 00:10" {
			t.Errorf("the health view of %s reads last viewed %s", w, got)
		}
	}
}

func TestAViewCountsOncePerPersonAndDayAndOnlyAfterTenQuietMinutes(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	board := dashboardIn(w.a, t, q, pgtype.UUID{}, w.user, "Board")
	view := func() {
		t.Helper()
		if err := q.RecordDashboardView(w.a, dbsqlc.RecordDashboardViewParams{UserID: w.user, DashboardID: board.ID}); err != nil {
			t.Fatal(err)
		}
	}
	rows := func() (rows, views int) {
		t.Helper()
		return rawScalar[int](t, raw, `SELECT count(*)::int FROM dashboard_views WHERE dashboard_id = $1`, board.ID),
			rawScalar[int](t, raw, `SELECT coalesce(sum(views), 0)::int FROM dashboard_views WHERE dashboard_id = $1`, board.ID)
	}
	view()
	view()
	if r, v := rows(); r != 1 || v != 1 {
		t.Errorf("two quick views leave %d rows and %d views, want 1 and 1", r, v)
	}
	raw.Exec(t, `UPDATE dashboard_views SET last_viewed_at = now() - interval '11 minutes' WHERE dashboard_id = $1`, board.ID)
	view()
	if r, v := rows(); r != 1 || v != 2 {
		t.Errorf("a view after 11 quiet minutes leaves %d rows and %d views, want 1 and 2", r, v)
	}
	if err := q.RecordDashboardViewer(w.a, dbsqlc.RecordDashboardViewerParams{DashboardID: board.ID, UserID: w.user}); err != nil {
		t.Fatal(err)
	}
	if r, v := rows(); r != 1 || v != 2 {
		t.Errorf("a viewer report leaves %d rows and %d views, want it to touch only the time", r, v)
	}
	viewers, err := q.ListDashboardViewers(w.a, dbsqlc.ListDashboardViewersParams{DashboardID: board.ID, WindowSeconds: 45})
	if err != nil || len(viewers) != 1 {
		t.Errorf("recent viewers = %d, %v, want 1", len(viewers), err)
	}
	raw.Exec(t, `UPDATE dashboard_views SET last_viewed_at = now() - interval '2 minutes' WHERE dashboard_id = $1`, board.ID)
	if viewers, err := q.ListDashboardViewers(w.a, dbsqlc.ListDashboardViewersParams{DashboardID: board.ID, WindowSeconds: 45}); err != nil || len(viewers) != 0 {
		t.Errorf("a person last seen 2 minutes ago is among %d recent viewers, %v", len(viewers), err)
	}
}

func TestPruningViewDaysKeepsEachPersonsNewestRow(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	board := dashboardIn(w.a, t, q, pgtype.UUID{}, w.user, "Board")
	raw.Exec(t, `INSERT INTO dashboard_views (workspace_id, user_id, dashboard_id, day) VALUES ($1, $2, $3, current_date - 200), ($1, $2, $3, current_date - 150), ($1, $2, $3, current_date - 1)`, w.aID, w.user, board.ID)
	keptSince := pgtype.Date{Time: time.Now().AddDate(0, 0, -90), Valid: true}
	if n, err := q.PruneDashboardViewDays(w.a, keptSince); err != nil || n != 2 {
		t.Fatalf("pruned %d rows, %v, want the 2 older than 90 days", n, err)
	}
	raw.Exec(t, `DELETE FROM dashboard_views WHERE dashboard_id = $1 AND day = current_date - 1`, board.ID)
	raw.Exec(t, `INSERT INTO dashboard_views (workspace_id, user_id, dashboard_id, day) VALUES ($1, $2, $3, current_date - 120)`, w.aID, w.user, board.ID)
	if n, err := q.PruneDashboardViewDays(w.a, keptSince); err != nil || n != 0 {
		t.Errorf("pruned %d rows, %v, want a person's only row kept so the last viewed time survives", n, err)
	}
}
