package db_test

import (
	"maps"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const (
	beforeDashboardViewsPerDay = 73
	dashboardViewsPerDay       = 74
)

const (
	atMidnightWorkspace           = 0
	afterMainKeptRunningWorkspace = 1
)

func viewsBackfilledThenUsedByMain(t *testing.T) (*dbtest.Database, *db.DB, []uuid.UUID) {
	t.Helper()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeDashboardViewsPerDay); err != nil {
		t.Fatal(err)
	}
	workspaces := []uuid.UUID{dbtest.SeedWorkspace(t, raw), dbtest.SeedWorkspace(t, raw)}
	type old struct {
		viewedAt, seenAt string
		days             []string
	}
	for i, o := range []old{
		{"2026-01-08 23:30:00+00", "2026-01-09 00:10:00+00", []string{"2026-01-07", "2026-01-08"}},
		{"2026-01-08 10:00:00+00", "2026-01-08 10:05:00+00", []string{"2026-01-08"}},
	} {
		w := workspaces[i]
		raw.Exec(t, `UPDATE dashboard_views SET viewed_at = $2 WHERE workspace_id = $1`, w, o.viewedAt)
		raw.Exec(t, `UPDATE dashboard_viewers SET seen_at = $2 WHERE workspace_id = $1`, w, o.seenAt)
		raw.Exec(t, `DELETE FROM dashboard_view_days WHERE workspace_id = $1`, w)
		for _, day := range o.days {
			raw.Exec(t, `INSERT INTO dashboard_view_days (workspace_id, dashboard_id, user_id, day) SELECT workspace_id, dashboard_id, user_id, $2::date FROM dashboard_views WHERE workspace_id = $1`, w, day)
		}
	}
	raw.Exec(t, `UPDATE dashboard_views v SET
		day = (l.at AT TIME ZONE 'utc')::date, views = 1, last_viewed_at = l.at
		FROM (
			SELECT v.workspace_id, v.user_id, v.dashboard_id,
				greatest(v.viewed_at, (SELECT w.seen_at FROM dashboard_viewers w WHERE w.workspace_id = v.workspace_id AND w.dashboard_id = v.dashboard_id AND w.user_id = v.user_id)) AS at
			FROM dashboard_views v
		) l
		WHERE v.workspace_id = l.workspace_id AND v.user_id = l.user_id AND v.dashboard_id = l.dashboard_id`)
	b := workspaces[afterMainKeptRunningWorkspace]
	raw.Exec(t, `UPDATE dashboard_views SET viewed_at = '2026-01-20 12:00:00+00' WHERE workspace_id = $1`, b)
	raw.Exec(t, `UPDATE dashboard_viewers SET seen_at = '2026-01-20 12:03:00+00' WHERE workspace_id = $1`, b)
	for _, day := range []string{"2026-01-19", "2026-01-20"} {
		raw.Exec(t, `INSERT INTO dashboard_view_days (workspace_id, dashboard_id, user_id, day) SELECT workspace_id, dashboard_id, user_id, $2::date FROM dashboard_views WHERE workspace_id = $1`, b, day)
	}
	if err := db.MigrateTo(t.Context(), d, dashboardViewsPerDay); err != nil {
		t.Fatal(err)
	}
	return raw, d, workspaces
}

func viewRows(t *testing.T, raw *dbtest.Database, w uuid.UUID) map[string]string {
	t.Helper()
	rows, err := raw.SQLDB(t).QueryContext(t.Context(), `SELECT day::text, to_char(last_viewed_at AT TIME ZONE 'utc', 'YYYY-MM-DD HH24:MI') FROM dashboard_views WHERE workspace_id = $1`, w)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	got := map[string]string{}
	for rows.Next() {
		var day, at string
		if err := rows.Scan(&day, &at); err != nil {
			t.Fatal(err)
		}
		got[day] = at
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestTheDashboardViewSwapKeepsTheRecordedDaysAndTheLatestSeenTime(t *testing.T) {
	t.Parallel()
	raw, _, workspaces := viewsBackfilledThenUsedByMain(t)

	crossed := viewRows(t, raw, workspaces[atMidnightWorkspace])
	if want := map[string]string{"2026-01-07": "2026-01-07 00:00", "2026-01-08": "2026-01-09 00:10"}; !maps.Equal(crossed, want) {
		t.Errorf("a report after midnight gave %v, want the days of dashboard_view_days only, with the seen time on the viewed day: %v", crossed, want)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM dashboard_views WHERE workspace_id = $1 AND day >= '2026-01-08'`, workspaces[atMidnightWorkspace]); n != 1 {
		t.Errorf("the count since 2026-01-08 is %d, want the old table's 1", n)
	}

	moved := viewRows(t, raw, workspaces[afterMainKeptRunningWorkspace])
	if want := map[string]string{"2026-01-08": "2026-01-08 00:00", "2026-01-19": "2026-01-19 00:00", "2026-01-20": "2026-01-20 12:03"}; !maps.Equal(moved, want) {
		t.Errorf("a view after the backfill gave %v, want %v", moved, want)
	}
	for _, w := range workspaces {
		if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM dashboard_views WHERE workspace_id = $1 AND views = 1`, w); got != len(viewRows(t, raw, w)) {
			t.Errorf("%d rows of %s have one view, want every row", got, w)
		}
	}
	refusedBy(t, raw, uniqueViolation, "dashboard_views_pkey", `INSERT INTO dashboard_views (workspace_id, user_id, dashboard_id, day)
		SELECT workspace_id, user_id, dashboard_id, day FROM dashboard_views LIMIT 1`)
	raw.Exec(t, `INSERT INTO dashboard_views (workspace_id, user_id, dashboard_id)
		SELECT workspace_id, user_id, dashboard_id FROM dashboard_views LIMIT 1`)
}

func TestTheDashboardHealthViewReadsTheLastViewedTimeOfTheMergedTable(t *testing.T) {
	t.Parallel()
	raw, _, workspaces := viewsBackfilledThenUsedByMain(t)
	for i, want := range []string{"2026-01-09 00:10", "2026-01-20 12:03"} {
		tx, err := raw.SQLDB(t).BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		var got string
		if _, err := tx.ExecContext(t.Context(), `SELECT set_config('slashobserve.workspace_id', $1, true)`, workspaces[i].String()); err != nil {
			t.Fatal(err)
		}
		if err := tx.QueryRowContext(t.Context(), `SELECT to_char(last_viewed_at AT TIME ZONE 'utc', 'YYYY-MM-DD HH24:MI') FROM dashboard_health_status`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		_ = tx.Rollback()
		if got != want {
			t.Errorf("the health view of %s reads last viewed %s, want %s", workspaces[i], got, want)
		}
	}
}

func TestTakingTheDashboardViewSwapBackLosesNoDaysAndNoLastViewedTime(t *testing.T) {
	t.Parallel()
	raw := newBeforeTheDrop(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	board := dashboardIn(w.a, t, q, pgtype.UUID{}, w.user, "Board")
	if err := q.RecordDashboardView(w.a, dbsqlc.RecordDashboardViewParams{UserID: w.user, DashboardID: board.ID}); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, `INSERT INTO dashboard_views (workspace_id, user_id, dashboard_id, day, last_viewed_at) VALUES ($1, $2, $3, current_date - 3, now() - interval '3 days')`, w.aID, w.user, board.ID)
	newest := rawScalar[string](t, raw, `SELECT max(last_viewed_at)::text FROM dashboard_views WHERE dashboard_id = $1`, board.ID)

	if err := db.MigrateDownTo(t.Context(), raw.DB, beforeDashboardViewsPerDay); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM dashboard_view_days WHERE dashboard_id = $1 AND day IN (current_date, current_date - 3)`, board.ID); got != 2 {
		t.Errorf("%d of the 2 days came back to dashboard_view_days", got)
	}
	if got := rawScalar[string](t, raw, `SELECT seen_at::text FROM dashboard_viewers WHERE dashboard_id = $1`, board.ID); got != newest {
		t.Errorf("the viewer was last seen %s after the way back, want %s", got, newest)
	}
	if got := rawScalar[string](t, raw, `SELECT string_agg(viewed_at::text, ',') FROM dashboard_views WHERE dashboard_id = $1`, board.ID); got != newest {
		t.Errorf("the kept row was viewed at %s after the way back, want the newest %s", got, newest)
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
