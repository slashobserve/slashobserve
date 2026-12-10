package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func dashboardIn(ctx context.Context, t *testing.T, q *dbsqlc.Queries, folder, by pgtype.UUID, title string) dbsqlc.Dashboard {
	t.Helper()
	row, err := q.CreateDashboard(ctx, dbsqlc.CreateDashboardParams{Title: title, CreatedByKind: "user", CreatedByID: by, CreatedByName: "Ada", CreatedVia: "direct", Tags: []string{}, FolderID: folder})
	if err != nil {
		t.Fatalf("create dashboard %s: %v", title, err)
	}
	if _, err := q.InsertDashboardVersion(ctx, dbsqlc.InsertDashboardVersionParams{DashboardID: row.ID, Version: 1, Spec: []byte(`{}`), Summary: "first", AuthorKind: "user", AuthorID: by, AuthorName: "Ada"}); err != nil {
		t.Fatalf("version of %s: %v", title, err)
	}
	return row
}

func importOf(ctx context.Context, q *dbsqlc.Queries, dashboard, by pgtype.UUID, uid string) error {
	_, err := q.InsertImport(ctx, dbsqlc.InsertImportParams{
		DashboardID: dashboard, Version: 1, Source: "grafana", ImporterVersion: 1,
		Mapping: []byte("{}"), Summary: []byte("{}"), Datasources: []byte("[]"), Report: []byte("{}"),
		Title: "Imported", CreatedByKind: "user", CreatedByID: by, CreatedByName: "Ada", GrafanaUid: uid,
	})
	return err
}

func TestDashboardsOfTwoWorkspacesStayApart(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	opsA := folderIn(w.a, t, q, "Ops")
	now := pgtype.Timestamptz{Time: time.Now(), Valid: true}
	opsB := folderIn(w.b, t, q, "Ops")

	cpuA := dashboardIn(w.a, t, q, opsA.ID, w.user, "CPU")
	cpuB := dashboardIn(w.b, t, q, opsB.ID, w.user, "CPU")
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM dashboards WHERE id = $1`, cpuB.ID); got != w.bID {
		t.Errorf("a dashboard created in workspace B landed in %s", got)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM dashboard_versions WHERE dashboard_id = $1`, cpuB.ID); got != w.bID {
		t.Errorf("a version saved in workspace B landed in %s", got)
	}
	if _, err := q.GetDashboard(w.a, cpuB.ID); err == nil {
		t.Error("workspace A reads workspace B's dashboard")
	}
	if _, err := q.GetDashboard(w.a, cpuA.ID); err != nil {
		t.Errorf("workspace A reads its own dashboard: %v", err)
	}
	if n, err := q.DeleteDashboard(w.a, cpuB.ID); err != nil || n != 0 {
		t.Errorf("workspace A deleted %d of workspace B's dashboards, %v", n, err)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM dashboards`); n != 1 {
		t.Errorf("workspace A sees %d dashboards, want its own 1", n)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM dashboard_health_status`); n != 1 {
		t.Errorf("workspace A's health view lists %d dashboards, want its own 1", n)
	}

	if _, err := q.CreateDashboard(w.a, dbsqlc.CreateDashboardParams{Title: "Stray", CreatedByKind: "user", CreatedByID: w.user, CreatedByName: "Ada", CreatedVia: "direct", Tags: []string{}, FolderID: opsB.ID}); sqlState(err) != foreignKeyViolation {
		t.Errorf("a dashboard of workspace A in workspace B's folder = %v, want a foreign key refusal", err)
	}
	if _, err := q.InsertDashboardVersion(w.a, dbsqlc.InsertDashboardVersionParams{DashboardID: cpuB.ID, Version: 2, Spec: []byte(`{}`), Summary: "stray", AuthorKind: "user", AuthorID: w.user, AuthorName: "Ada"}); sqlState(err) != foreignKeyViolation {
		t.Errorf("a version from workspace A on workspace B's dashboard = %v, want a foreign key refusal", err)
	}
	if _, err := q.InsertAnnotation(w.a, dbsqlc.InsertAnnotationParams{DashboardID: cpuB.ID, TimeFrom: now, Text: "stray", Tags: []string{}}); sqlState(err) != foreignKeyViolation {
		t.Errorf("an annotation from workspace A on workspace B's dashboard = %v, want a foreign key refusal", err)
	}
	if found, err := q.StarDashboard(w.a, dbsqlc.StarDashboardParams{UserID: w.user, DashboardID: cpuB.ID}); err != nil || found {
		t.Errorf("a star from workspace A on workspace B's dashboard = %v, %v, want none found", found, err)
	}
	if err := importOf(w.a, q, cpuB.ID, w.user, "stray"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("an import from workspace A on workspace B's dashboard = %v, want no row to record it on", err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM dashboards WHERE id = $1 AND import IS NOT NULL`, cpuB.ID); n != 0 {
		t.Errorf("workspace B's dashboard carries an import written from workspace A")
	}

	annotation, err := q.InsertAnnotation(w.b, dbsqlc.InsertAnnotationParams{DashboardID: cpuB.ID, TimeFrom: now, Text: "deploy", Tags: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM annotations WHERE id = $1`, annotation.ID); got != w.bID {
		t.Errorf("an annotation made in workspace B landed in %s", got)
	}
	if _, err := q.GetAnnotation(w.a, annotation.ID); err == nil {
		t.Error("workspace A reads workspace B's annotation")
	}
	if found, err := q.StarDashboard(w.b, dbsqlc.StarDashboardParams{UserID: w.user, DashboardID: cpuB.ID}); err != nil || !found {
		t.Errorf("workspace B stars its own dashboard: %v, %v", found, err)
	}

	if _, err := q.DeleteDashboard(w.b, cpuB.ID); err != nil {
		t.Fatal(err)
	}
	if err := q.DeleteDashboardStars(w.b, cpuB.ID); err != nil {
		t.Fatal(err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM person_state WHERE kind = 'star' AND workspace_id = $1`, w.bID); n != 0 {
		t.Errorf("deleting the dashboard left %d stars", n)
	}
	for _, table := range []string{"dashboard_versions", "annotations"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table+` WHERE workspace_id = $1`, w.bID); n != 0 {
			t.Errorf("deleting the dashboard left %d rows in %s", n, table)
		}
	}
}

func TestEachWorkspaceKeepsItsOwnImportsProvisioningAndStarterContent(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	boardA := dashboardIn(w.a, t, q, pgtype.UUID{}, w.user, "Board")
	opsB := folderIn(w.b, t, q, "Ops")
	boardB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Board")

	for _, in := range []struct {
		ctx   context.Context
		board pgtype.UUID
	}{{w.a, boardA.ID}, {w.b, boardB.ID}} {
		if err := importOf(in.ctx, q, in.board, w.user, "same-uid"); err != nil {
			t.Fatalf("the same Grafana uid in a second workspace: %v", err)
		}
		if err := q.UpsertAppliedDashboard(in.ctx, dbsqlc.UpsertAppliedDashboardParams{Path: "a.json", DashboardID: in.board, ContentSha256: pgtype.Text{String: "one", Valid: true}, AppliedByID: w.user}); err != nil {
			t.Fatalf("the same applied path in a second workspace: %v", err)
		}
		if err := q.UpsertProvisionedDashboard(in.ctx, dbsqlc.UpsertProvisionedDashboardParams{Path: "a.json", DashboardID: in.board, ContentSha256: pgtype.Text{String: "one", Valid: true}, FolderTitle: pgtype.Text{String: "Ops", Valid: true}}); err != nil {
			t.Fatalf("the same provisioned path in a second workspace: %v", err)
		}
		if err := q.UpsertProvisionError(in.ctx, dbsqlc.UpsertProvisionErrorParams{Path: "bad.json", Message: "one"}); err != nil {
			t.Fatalf("the same failing path in a second workspace: %v", err)
		}
		if err := q.RecordStarterContent(in.ctx, dbsqlc.RecordStarterContentParams{Key: "starter", Ref: in.board}); err != nil {
			t.Fatalf("the same starter key in a second workspace: %v", err)
		}
	}
	if err := importOf(w.a, q, boardA.ID, w.user, "other-uid"); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("a second import of one dashboard in a workspace = %v, want it refused", err)
	}

	if err := q.UpsertProvisionedDashboard(w.b, dbsqlc.UpsertProvisionedDashboardParams{Path: "a.json", DashboardID: boardB.ID, ContentSha256: pgtype.Text{String: "two", Valid: true}, FolderTitle: pgtype.Text{String: "Ops", Valid: true}}); err != nil {
		t.Fatal(err)
	}
	if err := q.UpsertProvisionError(w.b, dbsqlc.UpsertProvisionErrorParams{Path: "bad.json", Message: "two"}); err != nil {
		t.Fatal(err)
	}
	if err := q.UpsertAppliedDashboard(w.b, dbsqlc.UpsertAppliedDashboardParams{Path: "a.json", DashboardID: boardB.ID, ContentSha256: pgtype.Text{String: "two", Valid: true}, AppliedByID: w.user}); err != nil {
		t.Fatal(err)
	}
	if err := q.ReplaceStarterContent(w.b, dbsqlc.ReplaceStarterContentParams{Key: "starter", Ref: opsB.ID}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"provisioned", "applied"} {
		if got := rawScalar[string](t, raw, `SELECT content_sha256 FROM provisioned_files WHERE kind = $1 AND workspace_id = $2`, kind, w.aID); got != "one" {
			t.Errorf("an upsert in workspace B changed workspace A's %s row to %s", kind, got)
		}
		if got := rawScalar[string](t, raw, `SELECT content_sha256 FROM provisioned_files WHERE kind = $1 AND workspace_id = $2`, kind, w.bID); got != "two" {
			t.Errorf("workspace B's %s row = %s, want its own upsert", kind, got)
		}
	}
	if got := rawScalar[string](t, raw, `SELECT last_error FROM provisioned_files WHERE kind = 'error' AND workspace_id = $1`, w.aID); got != "one" {
		t.Errorf("an upsert in workspace B changed workspace A's provision error to %s", got)
	}
	if ref, err := q.StarterContent(w.a, "starter"); err != nil || ref != boardA.ID {
		t.Errorf("workspace A's starter content = %v, %v, want its own", ref, err)
	}
	if ref, err := q.StarterContent(w.b, "starter"); err != nil || ref != opsB.ID {
		t.Errorf("workspace B's starter content = %v, %v, want its own replacement", ref, err)
	}
	if got, err := q.DashboardByGrafanaUID(w.b, "same-uid"); err != nil || got.DashboardID != boardB.ID {
		t.Errorf("workspace B finds uid same-uid on %v, %v, want its own dashboard", got.DashboardID, err)
	}
	if errs, err := q.ListProvisionErrors(w.a); err != nil || len(errs) != 1 || errs[0].Message != "one" {
		t.Errorf("workspace A lists provision errors %v, %v, want only its own", errs, err)
	}
	if rows, err := q.ListProvisionedDashboards(w.b); err != nil || len(rows) != 1 || rows[0].DashboardID != boardB.ID {
		t.Errorf("workspace B lists provisioned dashboards %v, %v, want only its own", rows, err)
	}
	laterB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Later")
	if err := q.UpsertAppliedDashboard(w.a, dbsqlc.UpsertAppliedDashboardParams{Path: "b.json", DashboardID: laterB.ID, ContentSha256: pgtype.Text{String: "x", Valid: true}, AppliedByID: w.user}); sqlState(err) != foreignKeyViolation {
		t.Errorf("workspace A applying a file to workspace B's dashboard = %v, want a foreign key refusal", err)
	}
}

func TestDashboardsOfAnOlderDatabaseLandInTheOneWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 30); err != nil {
		t.Fatal(err)
	}
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'ed', 'ed@example.com', 'Ed', 'editor', '{}') RETURNING id::text`)
	general := rawScalar[string](t, raw, `SELECT id::text FROM folders WHERE general`)
	dash := rawScalar[string](t, raw, `INSERT INTO dashboards (title, folder_id, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
		VALUES ('Kept', $1, 1, 'user', $2, 'Ed', 'direct') RETURNING id::text`, general, user)
	raw.Exec(t, `INSERT INTO dashboard_versions (dashboard_id, version, spec, summary, author_kind, author_id, author_name)
		VALUES ($1, 1, '{}', 'first', 'user', $2, 'Ed')`, dash, user)
	raw.Exec(t, `INSERT INTO annotations (dashboard_id, time_from, text) VALUES ($1, now(), 'deploy')`, dash)
	raw.Exec(t, `INSERT INTO imports (dashboard_id, version, source, importer_version, original, mapping, summary, datasources, report, title, created_by_kind, created_by_id, created_by_name, grafana_uid)
		VALUES ($1, 1, 'grafana', 1, '\x7b7d', '{}', '{}', '[]', '{}', 'Imported', 'user', $2, 'Ed', 'uid1')`, dash, user)
	raw.Exec(t, `INSERT INTO applied_dashboards (path, dashboard_id, content_sha256, applied_by_id) VALUES ('a.json', $1, 'x', $2)`, dash, user)
	raw.Exec(t, `INSERT INTO provisioned_dashboards (path, dashboard_id, content_sha256, folder_title) VALUES ('p.json', $1, 'x', 'Ops')`, dash)
	raw.Exec(t, `INSERT INTO provision_errors (path, message, seen_at) VALUES ('bad.json', 'm', now())`)
	raw.Exec(t, `INSERT INTO starter_content (key, ref) VALUES ('starter', $1)`, dash)
	raw.Exec(t, `INSERT INTO dashboard_stars (workspace_id, user_id, dashboard_id) VALUES ('00000000-0000-0000-0000-000000000001', $1, $2)`, user, dash)
	tables := []string{"dashboards", "dashboard_versions", "annotations", "imports", "applied_dashboards", "provisioned_dashboards", "provision_errors", "starter_content"}
	files := `SELECT string_agg(relname || ':' || relfilenode, ',' ORDER BY relname) FROM pg_class WHERE relname IN ('dashboards', 'dashboard_versions', 'annotations', 'imports', 'applied_dashboards', 'provisioned_dashboards', 'provision_errors', 'starter_content')`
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
	if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef('imports_grafana_uid_key'::regclass)`); !strings.Contains(got, "(workspace_id, grafana_uid)") {
		t.Errorf("the Grafana uid key is %s, want it led by workspace_id", got)
	}
	for index, want := range map[string]string{"annotations_dashboard_time_idx": "(workspace_id, dashboard_id, time_from)", "dashboards_created_by_idx": "(workspace_id, created_by_id)"} {
		if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef($1::regclass)`, index); !strings.Contains(got, want) {
			t.Errorf("%s is %s, want %s", index, got, want)
		}
	}
	ctx := workspace.With(t.Context(), workspace.Default())
	q := d.Queries()
	if got, err := q.GetDashboard(ctx, pgUUID(t, dash)); err != nil || got.Dashboard.Title != "Kept" {
		t.Errorf("the one workspace reads its dashboard as %q, %v", got.Dashboard.Title, err)
	}
	if got, err := q.DashboardByGrafanaUID(ctx, "uid1"); err != nil || got.DashboardID != pgUUID(t, dash) {
		t.Errorf("the one workspace finds the import by uid as %v, %v", got.DashboardID, err)
	}
	other := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	if _, err := q.GetDashboard(other, pgUUID(t, dash)); err == nil {
		t.Error("another workspace reads the dashboard")
	}
	if !enforced(t, d) {
		t.Error("row security reads as not enforced after the upgrade")
	}
}

func TestTakingTheDashboardMigrationBackLeavesOnlyTheDefaultWorkspacesRows(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	dashboardIn(w.a, t, q, pgtype.UUID{}, w.user, "Kept")
	opsB := folderIn(w.b, t, q, "Ops")
	boardB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Gone")
	if err := importOf(w.b, q, boardB.ID, w.user, "uid"); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, `INSERT INTO provisioned_dashboards (workspace_id, path, dashboard_id, content_sha256, folder_title) VALUES ($1, 'p.json', $2, 'x', 'Ops')`, w.bID, boardB.ID)

	if err := db.MigrateDownTo(t.Context(), raw.DB, 30); err != nil {
		t.Fatal(err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM dashboards`); n != 1 {
		t.Errorf("%d dashboards after the way back, want only the default workspace's", n)
	}
	for _, table := range []string{"dashboard_versions", "imports", "provisioned_dashboards"} {
		want := 0
		if table == "dashboard_versions" {
			want = 1
		}
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table); n != want {
			t.Errorf("%d rows in %s after the way back, want %d", n, table, want)
		}
	}
	if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef('imports_grafana_uid_key'::regclass)`); !strings.Contains(got, "(grafana_uid)") {
		t.Errorf("the Grafana uid key after the way back is %s", got)
	}
	for index, want := range map[string]string{"annotations_dashboard_time_idx": "(dashboard_id, time_from)", "dashboards_created_by_idx": "(created_by_id)"} {
		if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef($1::regclass)`, index); !strings.Contains(got, want) {
			t.Errorf("%s after the way back is %s, want %s", index, got, want)
		}
	}
	for _, problem := range isolationProblemsExcept(t, raw, []string{"access_requests", "activity", "agent_request_builds", "agent_requests", "annotations", "applied_dashboards", "audit_events", "chat_queued_turns", "chats", "dashboard_health", "dashboard_versions", "dashboard_view_days", "dashboard_viewers", "dashboard_views", "dashboards", "evidence_pins", "findings", "imports", "inbox_cursors", "inbox_item_states", "oauth_codes", "oauth_grants", "oauth_requests", "oauth_tokens", "observation_blocks", "observation_dashboards", "observation_pins", "observation_rcas", "observations", "proposal_revisions", "proposals", "provision_errors", "provisioned_dashboards", "public_links", "run_sessions", "run_tokens", "snapshots", "starter_content", "thread_mentions", "thread_messages", "thread_reads", "threads", "user_invites"}) {
		t.Errorf("after the way back: %s", problem)
	}
}
