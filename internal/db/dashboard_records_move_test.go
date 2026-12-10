package db_test

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func compactJSON(t *testing.T, raw []byte) string {
	t.Helper()
	var out bytes.Buffer
	if err := json.Compact(&out, raw); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return out.String()
}

func TestAnOlderDatabasesHealthAndImportRecordsAreReadFromTheDashboards(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 63); err != nil {
		t.Fatal(err)
	}
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'ed', 'ed@example.com', 'Ed', 'editor', '{}') RETURNING id::text`)
	general := rawScalar[string](t, raw, `SELECT id::text FROM folders WHERE general`)
	var dashboards []string
	for _, title := range []string{"Imported", "Unchecked"} {
		dash := rawScalar[string](t, raw, `INSERT INTO dashboards (workspace_id, title, folder_id, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
			VALUES ($3, $1, $2, 1, 'user', $4, 'Ed', 'direct') RETURNING id::text`, title, general, workspace.DefaultID, user)
		raw.Exec(t, `INSERT INTO dashboard_versions (workspace_id, dashboard_id, version, spec, summary, author_kind, author_id, author_name, origin)
			VALUES ($3, $1, 1, '{}', 'first', 'user', $2, 'Ed', 'web')`, dash, user, workspace.DefaultID)
		dashboards = append(dashboards, dash)
	}
	imported, unchecked := dashboards[0], dashboards[1]
	importID := rawScalar[string](t, raw, `INSERT INTO imports (workspace_id, dashboard_id, version, source, importer_version, original, mapping, summary, datasources, report, title, created_by_kind, created_by_id, created_by_name, created_by_email, grafana_uid, created_at)
		VALUES ($3, $1, 1, 'grafana', 4, '\x7b7d', '{"a":"b"}', '{"grafana_version":7}', '[]', '{"counts":{"total":2}}', 'Imported', 'user', $2, 'Ed', 'ed@example.com', 'g1', '2026-01-05 10:00:00.123456+00')
		RETURNING id::text`, imported, user, workspace.DefaultID)
	raw.Exec(t, `INSERT INTO dashboard_health (workspace_id, dashboard_id, version, checked_at, skipped, issues)
		VALUES ($2, $1, 1, '2026-01-06 11:00:00+00', '', '[{"kind":"no_data"}]')`, imported, workspace.DefaultID)
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}

	ctx := workspace.With(t.Context(), workspace.Default())
	q := d.Queries()
	got, err := q.GetImportByDashboard(ctx, pgUUID(t, imported))
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != pgUUID(t, importID) || got.Version != 1 || got.ImporterVersion != 4 || got.Source != "grafana" || got.Title != "Imported" ||
		got.CreatedByEmail != "ed@example.com" || got.GrafanaUid != "g1" || got.Origin.String != "web" ||
		!got.CreatedAt.Time.Equal(time.Date(2026, 1, 5, 10, 0, 0, 123456000, time.UTC)) {
		t.Errorf("the import reads %+v", got)
	}
	if compactJSON(t, got.Mapping) != `{"a":"b"}` || compactJSON(t, got.Report) != `{"counts":{"total":2}}` || compactJSON(t, got.Datasources) != `[]` {
		t.Errorf("the import columns read %s %s %s", got.Mapping, got.Report, got.Datasources)
	}
	if _, err := q.GetImportByDashboard(ctx, pgUUID(t, unchecked)); err == nil {
		t.Error("a dashboard that was never imported has an import")
	}
	listed, err := q.ListImports(ctx, dbsqlc.ListImportsParams{Folders: []pgtype.UUID{pgUUID(t, general)}, RowLimit: 10})
	if err != nil || len(listed) != 1 || listed[0].ID != pgUUID(t, importID) || listed[0].Counts != `{"total": 2}` {
		t.Errorf("the import list reads %+v, %v", listed, err)
	}
	if found, err := q.DashboardByGrafanaUID(ctx, "g1"); err != nil || found.DashboardID != pgUUID(t, imported) || found.GrafanaVersion != 7 {
		t.Errorf("the import is found by its uid as %+v, %v", found, err)
	}

	read := func(dash string) (checked pgtype.Int4, issues string) {
		t.Helper()
		tx, err := raw.SQLDB(t).BeginTx(t.Context(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(t.Context(), `SELECT set_config('slashobserve.workspace_id', $1, true)`, workspace.DefaultID); err != nil {
			t.Fatal(err)
		}
		var v *int32
		if err := tx.QueryRowContext(t.Context(), `SELECT checked_version, issues::text FROM dashboard_health_status WHERE id = $1`, dash).Scan(&v, &issues); err != nil {
			t.Fatal(err)
		}
		if v != nil {
			checked = pgtype.Int4{Int32: *v, Valid: true}
		}
		return checked, issues
	}
	if checked, issues := read(imported); !checked.Valid || checked.Int32 != 1 || compactJSON(t, []byte(issues)) != `[{"kind":"no_data"}]` {
		t.Errorf("the health view reads %v %s for the checked dashboard", checked, issues)
	}
	if checked, issues := read(unchecked); checked.Valid || issues != "[]" {
		t.Errorf("the health view reads %v %s for the dashboard never checked", checked, issues)
	}
	due, err := q.DashboardsDueForHealth(ctx, dbsqlc.DashboardsDueForHealthParams{
		RunStarted:    pgtype.Timestamptz{Time: time.Now(), Valid: true},
		CheckedBefore: pgtype.Timestamptz{Time: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Valid: true},
		RowLimit:      10,
	})
	if err != nil || len(due) != 1 || due[0].ID != pgUUID(t, unchecked) {
		t.Errorf("the dashboards due for a check are %d, %v, want only the one never checked", len(due), err)
	}
}

func TestAHealthRecordIsDueByItsVersionItsIssuesAndItsAge(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	board := dashboardIn(w.a, t, q, pgtype.UUID{}, w.user, "Board")
	now := time.Now()
	due := func() bool {
		t.Helper()
		rows, err := q.DashboardsDueForHealth(w.a, dbsqlc.DashboardsDueForHealthParams{
			RunStarted:    pgtype.Timestamptz{Time: now.Add(time.Minute), Valid: true},
			CheckedBefore: pgtype.Timestamptz{Time: now.Add(-time.Hour), Valid: true},
			RowLimit:      10,
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range rows {
			if r.ID == board.ID {
				return true
			}
		}
		return false
	}
	record := func(version int32, checkedAt time.Time, issues string) {
		t.Helper()
		if err := q.UpsertDashboardHealth(w.a, dbsqlc.UpsertDashboardHealthParams{DashboardID: board.ID, Version: version, CheckedAt: pgtype.Timestamptz{Time: checkedAt, Valid: true}, Issues: []byte(issues)}); err != nil {
			t.Fatal(err)
		}
	}
	if !due() {
		t.Error("a dashboard never checked is not due")
	}
	record(1, now, `[]`)
	if due() {
		t.Error("a dashboard checked now with no problems is due")
	}
	record(1, now, `[{"kind":"no_data"}]`)
	if due() {
		t.Error("a fresh no_data record is due")
	}
	record(1, now, `[{"kind":"query_failed"}]`)
	if !due() {
		t.Error("a fresh query_failed record is not due")
	}
	record(1, now.Add(-2*time.Hour), `[]`)
	if !due() {
		t.Error("a record older than the recheck age is not due")
	}
	record(0, now, `[]`)
	if !due() {
		t.Error("a record of an older version is not due")
	}
	raw.Exec(t, `DELETE FROM dashboards WHERE id = $1`, board.ID)
	record(1, now, `[]`)
}
