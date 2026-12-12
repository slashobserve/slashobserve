package db_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestUsageAndHealthOfTwoWorkspacesStayApart(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	boardA := dashboardIn(w.a, t, q, pgtype.UUID{}, w.user, "Board")
	opsB := folderIn(w.b, t, q, "Ops")
	boardB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Board")
	checkedAt := pgtype.Timestamptz{Time: time.Now(), Valid: true}

	if err := q.UpsertDashboardHealth(w.b, dbsqlc.UpsertDashboardHealthParams{DashboardID: boardB.ID, Version: 1, CheckedAt: checkedAt, Issues: []byte(`[{"kind":"query_failed"}]`)}); err != nil {
		t.Fatal(err)
	}
	if err := q.UpsertDashboardHealth(w.a, dbsqlc.UpsertDashboardHealthParams{DashboardID: boardB.ID, Version: 1, CheckedAt: checkedAt, Issues: []byte(`[]`)}); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT health->'issues'->0->>'kind' FROM dashboards WHERE id = $1`, boardB.ID); got != "query_failed" {
		t.Errorf("workspace A's health write reached workspace B's dashboard, which now reads %q", got)
	}
	if err := q.RecordDashboardView(w.a, dbsqlc.RecordDashboardViewParams{UserID: w.user, DashboardID: boardB.ID}); sqlState(err) != foreignKeyViolation {
		t.Errorf("workspace A recording a view of workspace B's dashboard = %v, want a foreign key refusal", err)
	}
	if err := q.RecordDashboardViewer(w.a, dbsqlc.RecordDashboardViewerParams{DashboardID: boardB.ID, UserID: w.user}); sqlState(err) != foreignKeyViolation {
		t.Errorf("workspace A recording a viewer of workspace B's dashboard = %v, want a foreign key refusal", err)
	}
	for _, in := range []struct {
		ws    string
		board pgtype.UUID
	}{{"a", boardA.ID}, {"b", boardB.ID}} {
		ctx := w.a
		if in.ws == "b" {
			ctx = w.b
		}
		if err := q.RecordDashboardView(ctx, dbsqlc.RecordDashboardViewParams{UserID: w.user, DashboardID: in.board}); err != nil {
			t.Fatalf("a view in workspace %s: %v", in.ws, err)
		}
		if err := q.RecordDashboardViewer(ctx, dbsqlc.RecordDashboardViewerParams{DashboardID: in.board, UserID: w.user}); err != nil {
			t.Fatalf("a viewer in workspace %s: %v", in.ws, err)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM dashboards WHERE workspace_id = $1 AND id = $2 AND health IS NOT NULL`, w.bID, boardB.ID); n != 1 {
		t.Errorf("workspace B's dashboard has %d health records, want 1", n)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM dashboards WHERE id = $1 AND health IS NOT NULL`, boardB.ID); n != 0 {
		t.Errorf("workspace A sees %d health records of workspace B's dashboard", n)
	}
	for _, table := range []string{"dashboard_views"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table+` WHERE workspace_id = $1 AND dashboard_id = $2`, w.bID, boardB.ID); n != 1 {
			t.Errorf("%s has %d rows for workspace B's dashboard in workspace B, want 1", table, n)
		}
		if n := w.countIn(w.a, t, `SELECT count(*) FROM `+table+` WHERE dashboard_id = $1`, boardB.ID); n != 0 {
			t.Errorf("workspace A sees %d rows of %s for workspace B's dashboard", n, table)
		}
	}

	since := pgtype.Date{Time: time.Now().AddDate(0, 0, -1), Valid: true}
	if n, err := q.CountDashboardViews(w.a, dbsqlc.CountDashboardViewsParams{DashboardID: boardB.ID, ViewsSince: since}); err != nil || n != 0 {
		t.Errorf("workspace A counts %d views of workspace B's dashboard, %v", n, err)
	}
	if n, err := q.CountDashboardViews(w.b, dbsqlc.CountDashboardViewsParams{DashboardID: boardB.ID, ViewsSince: since}); err != nil || n != 1 {
		t.Errorf("workspace B counts %d views of its dashboard, %v, want 1", n, err)
	}
	if viewers, err := q.ListDashboardViewers(w.a, dbsqlc.ListDashboardViewersParams{DashboardID: boardB.ID, WindowSeconds: 3600}); err != nil || len(viewers) != 0 {
		t.Errorf("workspace A lists %d viewers of workspace B's dashboard, %v", len(viewers), err)
	}
	raw.Exec(t, `INSERT INTO dashboard_views (workspace_id, user_id, dashboard_id, day) VALUES ($1, $2, $3, current_date - 5)`, w.aID, w.user, boardA.ID)
	raw.Exec(t, `INSERT INTO dashboard_views (workspace_id, user_id, dashboard_id, day) VALUES ($1, $2, $3, current_date - 5)`, w.bID, w.user, boardB.ID)
	if n, err := q.PruneDashboardViewDays(w.a, pgtype.Date{Time: time.Now().AddDate(0, 0, 1), Valid: true}); err != nil || n != 1 {
		t.Errorf("workspace A pruned %d view days, %v, want only its own older 1 and not its latest", n, err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM dashboard_views WHERE workspace_id = $1`, w.bID); n != 2 {
		t.Errorf("pruning from workspace A left workspace B with %d view days, want 2", n)
	}

	if failing := w.countIn(w.b, t, `SELECT count(*) FROM dashboard_health_status WHERE query_failed`); failing != 1 {
		t.Errorf("workspace B's health view lists %d failing dashboards, want 1", failing)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM dashboard_health_status WHERE checked_version IS NOT NULL`); n != 0 {
		t.Errorf("workspace A's health view shows %d checks of workspace B", n)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM dashboard_health_status WHERE last_viewed_at IS NOT NULL`); n != 1 {
		t.Errorf("workspace A's health view shows %d viewed dashboards, want its own 1", n)
	}

	raw.Exec(t, `DELETE FROM dashboards WHERE id = $1`, boardB.ID)
	for _, table := range []string{"dashboard_views", "dashboard_view_days", "dashboard_viewers"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table+` WHERE workspace_id = $1`, w.bID); n != 0 {
			t.Errorf("deleting the dashboard left %d rows in %s", n, table)
		}
	}
}

func TestUsageAndHealthOfAnOlderDatabaseLandInTheOneWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 31); err != nil {
		t.Fatal(err)
	}
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'ed', 'ed@example.com', 'Ed', 'editor', '{}') RETURNING id::text`)
	general := rawScalar[string](t, raw, `SELECT id::text FROM folders WHERE general`)
	dash := rawScalar[string](t, raw, `INSERT INTO dashboards (workspace_id, title, folder_id, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
		VALUES ('00000000-0000-0000-0000-000000000001', 'Kept', $1, 1, 'user', $2, 'Ed', 'direct') RETURNING id::text`, general, user)
	raw.Exec(t, `INSERT INTO dashboard_health (dashboard_id, version, checked_at, issues) VALUES ($1, 1, now(), '[{"kind":"no_data"}]')`, dash)
	raw.Exec(t, `INSERT INTO dashboard_views (user_id, dashboard_id) VALUES ($1, $2)`, user, dash)
	raw.Exec(t, `INSERT INTO dashboard_view_days (dashboard_id, user_id, day) VALUES ($1, $2, current_date)`, dash, user)
	raw.Exec(t, `INSERT INTO dashboard_viewers (dashboard_id, user_id, seen_at) VALUES ($1, $2, now())`, dash, user)
	tables := []string{"dashboard_health", "dashboard_views", "dashboard_view_days", "dashboard_viewers"}
	files := `SELECT string_agg(relname || ':' || relfilenode, ',' ORDER BY relname) FROM pg_class WHERE relname IN ('dashboard_health', 'dashboard_views', 'dashboard_view_days', 'dashboard_viewers')`
	before := rawScalar[string](t, raw, files)

	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := rawScalar[string](t, raw, files); after != before {
		t.Errorf("the migration rewrote a table: %s, then %s", before, after)
	}
	for _, table := range tables {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table+` WHERE workspace_id = $1`, workspace.DefaultID); n != 1 {
			t.Errorf("%s has %d rows in the one workspace, want 1", table, n)
		}
	}
	for index, want := range map[string]string{"dashboard_view_days_day_idx": "(workspace_id, day)", "dashboard_viewers_seen_idx": "(workspace_id, seen_at)"} {
		if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef($1::regclass)`, index); !strings.Contains(got, want) {
			t.Errorf("%s is %s, want it led by workspace_id", index, got)
		}
	}
	ctx := workspace.With(t.Context(), workspace.Default())
	if n, err := d.Queries().CountDashboardViews(ctx, dbsqlc.CountDashboardViewsParams{DashboardID: pgUUID(t, dash), ViewsSince: pgtype.Date{Time: time.Now().AddDate(0, 0, -1), Valid: true}}); err != nil || n != 1 {
		t.Errorf("the one workspace counts %d views, %v, want 1", n, err)
	}
	other := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	if n, err := d.Queries().CountDashboardViews(other, dbsqlc.CountDashboardViewsParams{DashboardID: pgUUID(t, dash), ViewsSince: pgtype.Date{Time: time.Now().AddDate(0, 0, -1), Valid: true}}); err != nil || n != 0 {
		t.Errorf("another workspace counts %d views, %v, want 0", n, err)
	}
}

func TestTakingTheUsageMigrationBackLeavesOnlyTheDefaultWorkspacesRows(t *testing.T) {
	t.Parallel()
	raw := newBeforeTheDrop(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	boardA := dashboardIn(w.a, t, q, pgtype.UUID{}, w.user, "Kept")
	opsB := folderIn(w.b, t, q, "Ops")
	boardB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Gone")
	for _, in := range []struct {
		ws    int
		board pgtype.UUID
	}{{0, boardA.ID}, {1, boardB.ID}} {
		ctx := w.a
		if in.ws == 1 {
			ctx = w.b
		}
		if err := q.RecordDashboardView(ctx, dbsqlc.RecordDashboardViewParams{UserID: w.user, DashboardID: in.board}); err != nil {
			t.Fatal(err)
		}
		if err := q.RecordDashboardViewer(ctx, dbsqlc.RecordDashboardViewerParams{DashboardID: in.board, UserID: w.user}); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []pgtype.UUID{boardA.ID, boardB.ID} {
		raw.Exec(t, `INSERT INTO dashboard_health (workspace_id, dashboard_id, version, checked_at, issues) SELECT workspace_id, id, 1, now(), '[]' FROM dashboards WHERE id = $1`, id)
	}
	if err := db.MigrateDownTo(t.Context(), raw.DB, 31); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"dashboard_health", "dashboard_views"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table); n != 1 {
			t.Errorf("%d rows in %s after the way back, want only the default workspace's 1", n, table)
		}
	}
	if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef('dashboard_viewers_seen_idx'::regclass)`); !strings.Contains(got, "(seen_at)") {
		t.Errorf("the viewers index after the way back is %s", got)
	}
}
