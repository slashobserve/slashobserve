package db_test

import (
	"os"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const (
	beforePersonStateBackfill = 64
	personStateBackfill       = 65
	personStateBackfillFile   = "migrations/00065_backfill_person_state_and_workspace_merges.sql"
)

func oldRequest(name, requesterKey, createdAt, activitySeq string) string {
	requester := "(SELECT md5('" + requesterKey + "')::uuid)"
	return `INSERT INTO access_requests (workspace_id, id, dashboard_id, requester_kind, requester_id, requester_name, granters, created_at, activity_seq)
		VALUES ($1, gen_random_uuid(), ` + seededDashboard + `, 'user', ` + requester + `, ` + name + `, ARRAY[` + seededPerson + `], ` + createdAt + `, ` + activitySeq + `)`
}

func personStateBackfillUp(t *testing.T) string {
	t.Helper()
	body, err := os.ReadFile(personStateBackfillFile)
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(strings.TrimPrefix(string(body), "-- +goose Up"), "-- +goose Down")
	return up
}

func TestThePersonStateBackfillCopiesEveryOldRowAndRunsTwiceToTheSameResult(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforePersonStateBackfill); err != nil {
		t.Fatal(err)
	}
	tables := []string{"access_requests", "activity", "annotations", "dashboard_stars", "dashboard_viewers", "dashboard_views", "datasource_access_requests",
		"home_dashboards", "inbox_cursors", "inbox_item_states", "observation_dashboards", "observation_links", "observation_pins", "person_state"}
	a, b := dbtest.SeedWorkspaceFor(t, raw, tables...), dbtest.SeedWorkspaceFor(t, raw, tables...)
	raw.Exec(t, `DELETE FROM person_state`)
	raw.Exec(t, `DELETE FROM observation_links`)
	for _, w := range []uuid.UUID{a, b} {
		for _, sql := range []string{
			`UPDATE dashboard_stars SET starred_at = '2026-01-02 03:04:05+00' WHERE workspace_id = $1`,
			`UPDATE home_dashboards SET set_at = '2026-01-03 03:04:05+00' WHERE workspace_id = $1`,
			`UPDATE inbox_item_states SET updated_at = '2026-01-04 03:04:05+00', done = true WHERE workspace_id = $1`,
			`UPDATE inbox_cursors SET read_seq = 7, updated_at = '2026-01-05 03:04:05+00' WHERE workspace_id = $1`,
			`UPDATE observation_pins SET created_at = '2026-01-06 03:04:05+00' WHERE workspace_id = $1`,
			`UPDATE observation_dashboards SET created_at = '2026-01-07 03:04:05+00' WHERE workspace_id = $1`,
			`UPDATE dashboard_views SET viewed_at = '2026-01-08 23:30:00+00' WHERE workspace_id = $1`,
			`UPDATE dashboard_viewers SET seen_at = '2026-01-09 00:10:00+00' WHERE workspace_id = $1`,
			`UPDATE access_requests SET granted_at = '2026-02-03 00:00:00+00', granted_by_kind = 'user', granted_by_id = ` + seededPerson + ` WHERE workspace_id = $1`,
			oldRequest(`'Old'`, `a`, `now() - interval '60 days'`, `NULL`),
			oldRequest(`'Superseded'`, `b`, `now() - interval '2 days'`, `NULL`),
			oldRequest(`'Newest'`, `b`, `now() - interval '1 day'`, `NULL`),
			oldRequest(`'Dismissed'`, `c`, `now()`, seededActivity),
			`UPDATE datasource_access_requests SET reason = 'Needs it' WHERE workspace_id = $1`,
			`INSERT INTO datasource_access_requests (workspace_id, id, datasource_id, requester_id, requester_name, activity_seq, decision, decided_at, decided_by_kind, decided_by_id, decided_by_name)
				VALUES ($1, gen_random_uuid(), (SELECT id FROM datasources WHERE workspace_id = $1 AND kind = 'query'), ` + seededPerson + `, 'Gone', 999999, 'declined', '2026-02-04 00:00:00+00', 'user', ` + seededPerson + `, 'Ada')`,
		} {
			raw.Exec(t, strings.ReplaceAll(sql, "$1", "$1::uuid"), w)
		}
	}

	if err := db.MigrateTo(t.Context(), d, personStateBackfill); err != nil {
		t.Fatal(err)
	}

	for _, w := range []uuid.UUID{a, b} {
		count := func(query string) int {
			return rawScalar[int](t, raw, "SELECT count(*)::int FROM "+query, w)
		}
		for kind, want := range map[string]int{"star": 1, "home": 1, "inbox_item": 1, "inbox_cursor": 1} {
			if got := count("person_state WHERE workspace_id = $1 AND kind = '" + kind + "'"); got != want {
				t.Errorf("%s rows of %s = %d, want %d", kind, w, got, want)
			}
		}
		if got := count("person_state WHERE workspace_id = $1 AND kind = 'star' AND target_kind = 'dashboard' AND target_id = (SELECT id FROM dashboards WHERE workspace_id = $1) AND created_at = '2026-01-02 03:04:05+00' AND updated_at = created_at"); got != 1 {
			t.Errorf("the star of %s was not copied with its time and target", w)
		}
		if got := count("person_state WHERE workspace_id = $1 AND kind = 'home' AND target_id = (SELECT id FROM dashboards WHERE workspace_id = $1) AND created_at = '2026-01-03 03:04:05+00'"); got != 1 {
			t.Errorf("the home dashboard of %s was not copied", w)
		}
		if got := count("person_state WHERE workspace_id = $1 AND kind = 'inbox_item' AND seq = (SELECT seq FROM activity WHERE workspace_id = $1) AND unread AND done AND updated_at = '2026-01-04 03:04:05+00'"); got != 1 {
			t.Errorf("the Inbox item of %s was not copied", w)
		}
		if got := count("person_state WHERE workspace_id = $1 AND kind = 'inbox_cursor' AND read_seq = 7 AND read_xid = '1'::xid8 AND updated_at = '2026-01-05 03:04:05+00' AND target_id IS NULL"); got != 1 {
			t.Errorf("the Inbox cursor of %s was not copied", w)
		}
		if got := count("observation_links WHERE workspace_id = $1 AND kind = 'pin' AND annotation_id = (SELECT id FROM annotations WHERE workspace_id = $1) AND created_at = '2026-01-06 03:04:05+00'"); got != 1 {
			t.Errorf("the pin of %s was not copied", w)
		}
		if got := count("observation_links WHERE workspace_id = $1 AND kind = 'link' AND block_id IS NULL AND created_by_kind = 'user' AND created_at = '2026-01-07 03:04:05+00'"); got != 1 {
			t.Errorf("the link of %s was not copied", w)
		}
		if got := count("dashboard_views WHERE workspace_id = $1 AND day = '2026-01-09' AND views = 1 AND last_viewed_at = '2026-01-09 00:10:00+00' AND viewed_at = '2026-01-08 23:30:00+00'"); got != 1 {
			t.Errorf("the view of %s did not get its day, count and last time", w)
		}
		if got := count("access_requests WHERE workspace_id = $1 AND target_kind = 'dashboard' AND target_id = dashboard_id AND decision = 'granted' AND decided_at = granted_at AND decided_by_id = granted_by_id AND decided_by_kind = 'user'"); got != 1 {
			t.Errorf("the dashboard request of %s did not get its target and decision", w)
		}
		for name, decision := range map[string]string{"Old": "expired", "Superseded": "expired", "Dismissed": "expired", "Newest": ""} {
			want := 1
			if decision == "" {
				decision = "NULL"
			}
			if got := count("access_requests WHERE workspace_id = $1 AND target_kind = 'dashboard' AND requester_name = '" + name + "' AND coalesce(decision, 'NULL') = '" + decision + "' AND (decision IS NULL) = (decided_at IS NULL)"); got != want {
				t.Errorf("the %s request of %s did not get decision %s", name, w, decision)
			}
		}
		if got := count("access_requests WHERE workspace_id = $1 AND target_kind = 'datasource' AND dashboard_id IS NULL AND observation_id IS NULL AND requester_kind = 'user' AND note = 'Needs it' AND granters = '{}' AND decision IS NULL AND activity_seq = (SELECT seq FROM activity WHERE workspace_id = $1)"); got != 1 {
			t.Errorf("the open datasource request of %s was not copied", w)
		}
		if got := count("access_requests WHERE workspace_id = $1 AND target_kind = 'datasource' AND requester_name = 'Gone' AND activity_seq IS NULL AND decision = 'declined' AND decided_by_name = 'Ada' AND decided_at = '2026-02-04 00:00:00+00'"); got != 1 {
			t.Errorf("the decided datasource request of %s was not copied", w)
		}
	}
	if got, want := rawScalar[int](t, raw, `SELECT count(*)::int FROM access_requests WHERE target_kind = 'datasource'`), rawScalar[int](t, raw, `SELECT count(*)::int FROM datasource_access_requests`); got != want {
		t.Errorf("%d datasource requests copied of %d", got, want)
	}
	if got, want := rawScalar[int](t, raw, `SELECT count(*)::int FROM person_state`), rawScalar[int](t, raw, `SELECT (SELECT count(*) FROM dashboard_stars) + (SELECT count(*) FROM home_dashboards) + (SELECT count(*) FROM inbox_item_states) + (SELECT count(*) FROM inbox_cursors)`); got != want {
		t.Errorf("%d person_state rows for %d old rows", got, want)
	}
	if got, want := rawScalar[int](t, raw, `SELECT count(*)::int FROM observation_links`), rawScalar[int](t, raw, `SELECT (SELECT count(*) FROM observation_pins) + (SELECT count(*) FROM observation_dashboards)`); got != want {
		t.Errorf("%d observation_links rows for %d old rows", got, want)
	}

	const snapshot = `SELECT md5(
		coalesce((SELECT string_agg(v::text, '|' ORDER BY v.workspace_id, v.user_id, v.dashboard_id) FROM dashboard_views v), '') ||
		coalesce((SELECT string_agg(p::text, '|' ORDER BY p.id) FROM person_state p), '') ||
		coalesce((SELECT string_agg(l::text, '|' ORDER BY l.id) FROM observation_links l), '') ||
		coalesce((SELECT string_agg(r::text, '|' ORDER BY r.id) FROM access_requests r), ''))`
	before := rawScalar[string](t, raw, snapshot)
	raw.Exec(t, personStateBackfillUp(t))
	if after := rawScalar[string](t, raw, snapshot); after != before {
		t.Error("running the backfill a second time changed rows")
	}
}
