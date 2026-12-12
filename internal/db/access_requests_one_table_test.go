package db_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const readsOfTheOldDatasourceRequests = `SELECT coalesce(string_agg(proname, ',' ORDER BY proname), '') FROM pg_proc
	WHERE pronamespace = 'public'::regnamespace AND prosrc ~ 'datasource_access_requests'`

func TestAnAccessRequestIsOpenByItsDecisionAndItsTargetAndDownReadsTheOldColumns(t *testing.T) {
	t.Parallel()
	raw := newBeforeTheDrop(t)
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
	if got := rawScalar[string](t, raw, readsOfTheOldDatasourceRequests); got != "" {
		t.Errorf("functions reading datasource_access_requests = %q, want none", got)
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

func TestNewFolderAndDatasourceRequestsLeaveTheSchemaCheckEmpty(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	ctx := workspace.With(t.Context(), workspace.Default())
	q := raw.Queries()
	user := pgUUID(t, rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups) VALUES ('test', 'ada', 'ada@example.com', 'Ada', 'editor', '{}') RETURNING id::text`))
	raw.Exec(t, `INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'editor')`, workspace.DefaultID, user)
	board := dashboardIn(ctx, t, q, folderIn(ctx, t, q, "Ops").ID, user, "Board")
	source := datasourceIn(ctx, t, q, "secret")
	seq, err := activityOn(ctx, q, board.ID, user)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []struct {
		kind string
		id   pgtype.UUID
	}{{"dashboard", board.ID}, {"datasource", source.ID}} {
		if _, err := q.InsertAccessRequest(ctx, dbsqlc.InsertAccessRequestParams{
			ID: pgUUID2(), TargetKind: target.kind, TargetID: target.id, RequesterKind: "user", RequesterID: user,
			RequesterName: "Ada", Granters: []pgtype.UUID{user}, ActivitySeq: seq,
		}); err != nil {
			t.Fatal(err)
		}
	}
	raw.Exec(t, `UPDATE access_requests SET created_at = now() - interval '31 days' WHERE target_kind = 'dashboard'`)
	if got := schemaProblems(t, raw); got != "" {
		t.Errorf("new requests leave schema problems:\n%s", got)
	}
}

func TestTheMigrationCatchesUpRequestsTheOldWritersLeftAfterTheBackfill(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, mustVersion(t, "read_access_requests_from_one_table")-1); err != nil {
		t.Fatal(err)
	}
	ws := workspace.DefaultID
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups) VALUES ('test', 'ada', 'ada@example.com', 'Ada', 'editor', '{}') RETURNING id::text`)
	folder := rawScalar[string](t, raw, `INSERT INTO folders (workspace_id, title, created_by_kind, created_by_id) VALUES ($1, 'Ops', 'user', $2) RETURNING id::text`, ws, user)
	board := rawScalar[string](t, raw, `INSERT INTO dashboards (workspace_id, title, latest_version, created_by_kind, created_by_id, created_by_name, created_via, folder_id)
		VALUES ($1, 'Board', 1, 'user', $2, 'Ada', 'direct', $3) RETURNING id::text`, ws, user, folder)
	source := rawScalar[string](t, raw, `INSERT INTO datasources (workspace_id, uid, type, name, config, audience) VALUES ($1, 'secret', 'loki', 'Logs', '{}', 'admins') RETURNING id::text`, ws)
	const (
		granted  = "0190a0a0-0000-7000-8000-0000000000a1"
		declined = "0190a0a0-0000-7000-8000-0000000000a2"
		asked    = "0190a0a0-0000-7000-8000-0000000000a3"
	)
	raw.Exec(t, `INSERT INTO access_requests (workspace_id, id, dashboard_id, requester_kind, requester_id, requester_name, granters, granted_at, granted_by_kind, granted_by_id)
		VALUES ($1, $2, $3, 'user', $4, 'Ada', '{}', now(), 'user', $4)`, ws, granted, board, user)
	raw.Exec(t, `INSERT INTO datasource_access_requests (workspace_id, id, datasource_id, requester_id, requester_name, reason, activity_seq, created_at, decision, decided_at, decided_by_kind, decided_by_id, decided_by_name)
		VALUES ($1, $2, $3, $4, 'Ada', 'first', 1, now() - interval '2 days', 'declined', now(), 'user', $4, 'Root')`, ws, declined, source, user)
	raw.Exec(t, `INSERT INTO access_requests (workspace_id, id, target_kind, target_id, requester_kind, requester_id, requester_name, note, granters, created_at)
		VALUES ($1, $2, 'datasource', $3, 'user', $4, 'Ada', 'first', '{}', now() - interval '2 days')`, ws, declined, source, user)
	raw.Exec(t, `INSERT INTO datasource_access_requests (workspace_id, id, datasource_id, requester_id, requester_name, reason, activity_seq)
		VALUES ($1, $2, $3, $4, 'Ada', 'again', 1)`, ws, asked, source, user)

	if err := migrateBeforeTheDrop(t, raw, d); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT target_kind || ':' || (target_id = dashboard_id) || ':' || decision || ':' || (decided_at = granted_at) || ':' || (decided_by_id = granted_by_id) FROM access_requests WHERE id = $1`, granted); got != "dashboard:true:granted:true:true" {
		t.Errorf("the grant the old writer left = %s, want its target and its decision filled in", got)
	}
	got := rawScalar[string](t, raw, `SELECT string_agg(id::text || ':' || note || ':' || coalesce(decision, 'open') || ':' || coalesce(decided_by_name, '-') || ':' || access_request_open(r), ',' ORDER BY created_at)
		FROM access_requests r WHERE target_kind = 'datasource' AND target_id = $1`, source)
	if want := declined + ":first:declined:Root:false," + asked + ":again:open:-:true"; got != want {
		t.Errorf("datasource requests after the catch-up = %s, want %s", got, want)
	}
	if got := schemaProblems(t, raw); got != "" {
		t.Errorf("the caught-up requests leave schema problems:\n%s", got)
	}
}
