package db_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const (
	uniqueViolationState = "23505"
	checkViolationState  = "23514"
	seededPerson         = `(SELECT id FROM users WHERE oidc_subject = $1::text)`
	seededDashboard      = `(SELECT id FROM dashboards WHERE workspace_id = $1)`
	seededObservation    = `(SELECT id FROM observations WHERE workspace_id = $1)`
	seededAnnotation     = `(SELECT id FROM annotations WHERE workspace_id = $1)`
	seededBlock          = `(SELECT id FROM observation_blocks WHERE workspace_id = $1)`
	seededActivity       = `(SELECT seq FROM activity WHERE workspace_id = $1)`
)

type stateCase struct {
	name  string
	setup []string
	stmt  string
	want  string
}

func runStateCases(t *testing.T, cases []stateCase) {
	t.Helper()
	d := dbtest.New(t)
	db := d.SQLDB(t)
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ws := dbtest.SeedWorkspace(t, d)
			for _, setup := range c.setup {
				if _, err := db.ExecContext(t.Context(), typed(setup), ws); err != nil {
					t.Fatalf("setup %q: %v", setup, err)
				}
			}
			err := execState(t.Context(), db, typed(c.stmt), ws)
			if got := sqlState(err); got != c.want {
				t.Fatalf("state = %q (%v), want %q", got, err, c.want)
			}
		})
	}
}

func typed(stmt string) string {
	return strings.ReplaceAll(stmt, "$1", "$1::uuid")
}

func execState(ctx context.Context, db *sql.DB, stmt string, ws uuid.UUID) error {
	_, err := db.ExecContext(ctx, stmt, ws)
	return err
}

func personState(columns, values string) string {
	return `INSERT INTO person_state (workspace_id, user_id, kind, ` + columns + `) VALUES ($1, ` + seededPerson + `, ` + values + `)`
}

func TestPersonStateRefusesWhatItsKindForbids(t *testing.T) {
	t.Parallel()
	star := personState("target_kind, target_id", `'star', 'dashboard', `+seededDashboard)
	home := personState("target_kind, target_id", `'home', 'dashboard', `+seededDashboard)
	cursor := personState("read_xid, read_seq", `'inbox_cursor', '1'::xid8, 0`)
	runStateCases(t, []stateCase{
		{name: "every kind of mark is accepted", setup: []string{
			personState("target_kind, target_id, read_at", `'read', 'message', gen_random_uuid(), now()`),
			personState("target_kind, target_id, pinned_at", `'pin', 'conversation', gen_random_uuid(), now()`),
			personState("target_kind, target_id, archived_at", `'archive', 'run', gen_random_uuid(), now()`),
			personState("target_kind, target_id, muted", `'mute', 'conversation', gen_random_uuid(), true`),
			star, home, cursor,
		}, stmt: personState("target_kind, target_id", `'star', 'dashboard', gen_random_uuid()`)},
		{name: "a person stars a target once", setup: []string{star}, stmt: star, want: uniqueViolationState},
		{name: "a person has one home", setup: []string{home}, stmt: personState("target_kind, target_id", `'home', 'dashboard', gen_random_uuid()`), want: uniqueViolationState},
		{name: "a person has one inbox cursor", setup: []string{cursor}, stmt: personState("read_xid, read_seq", `'inbox_cursor', '2'::xid8, 5`), want: uniqueViolationState},
		{name: "an inbox item is kept once per activity", stmt: personState("seq, unread, done", `'inbox_item', `+seededActivity+`, false, false`), want: uniqueViolationState},
		{name: "an inbox item needs its activity", stmt: personState("unread, done", `'inbox_item', true, false`), want: checkViolationState},
		{name: "an inbox item needs its flags", stmt: personState("seq", `'inbox_item', `+seededActivity), want: checkViolationState},
		{name: "a cursor needs both halves of its position", stmt: personState("read_xid", `'inbox_cursor', '1'::xid8`), want: checkViolationState},
		{name: "a read mark needs its time", stmt: personState("target_kind, target_id", `'read', 'message', gen_random_uuid()`), want: checkViolationState},
		{name: "a pin needs its time", stmt: personState("target_kind, target_id", `'pin', 'conversation', gen_random_uuid()`), want: checkViolationState},
		{name: "a mute needs the flag", stmt: personState("target_kind, target_id", `'mute', 'conversation', gen_random_uuid()`), want: checkViolationState},
		{name: "a star needs a target", stmt: personState("read_at", `'star', now()`), want: checkViolationState},
		{name: "an inbox item names no target", stmt: personState("seq, unread, done, target_kind, target_id", `'inbox_item', `+seededActivity+`+1, true, false, 'dashboard', gen_random_uuid()`), want: checkViolationState},
		{name: "a target needs its kind", stmt: personState("target_id", `'star', gen_random_uuid()`), want: checkViolationState},
		{name: "an unknown kind is refused", stmt: personState("target_kind, target_id", `'bookmark', 'dashboard', gen_random_uuid()`), want: checkViolationState},
	})
}

func observationLink(columns, values string) string {
	return `INSERT INTO observation_links (workspace_id, observation_id, dashboard_id, ` + columns + `) VALUES ($1, ` + seededObservation + `, ` + seededDashboard + `, ` + values + `)`
}

func TestObservationLinksKeepOneLinkPerBlockAndOnePinPerDashboard(t *testing.T) {
	t.Parallel()
	creator := `'link', 'user', ` + seededPerson
	runStateCases(t, []stateCase{
		{name: "a link and a block link are accepted together", setup: []string{
			observationLink("kind, created_by_kind, created_by_id", creator),
		}, stmt: observationLink("kind, created_by_kind, created_by_id, block_id", creator+`, `+seededBlock)},
		{name: "a dashboard is pinned to an observation once", stmt: observationLink("kind, annotation_id", `'pin', `+seededAnnotation), want: uniqueViolationState},
		{name: "a person links one dashboard to an observation once", setup: []string{observationLink("kind, created_by_kind, created_by_id", creator)}, stmt: observationLink("kind, created_by_kind, created_by_id", creator), want: uniqueViolationState},
		{name: "a person links one dashboard to a block once", setup: []string{observationLink("kind, created_by_kind, created_by_id, block_id", creator+`, `+seededBlock)}, stmt: observationLink("kind, created_by_kind, created_by_id, block_id", creator+`, `+seededBlock), want: uniqueViolationState},
		{name: "a pin needs its annotation", stmt: observationLink("kind", `'pin'`), want: checkViolationState},
		{name: "a pin sits on no block", stmt: observationLink("kind, annotation_id, block_id", `'pin', `+seededAnnotation+`, `+seededBlock), want: checkViolationState},
		{name: "a link needs its creator", stmt: observationLink("kind", `'link'`), want: checkViolationState},
		{name: "a link carries no annotation", stmt: observationLink("kind, created_by_kind, created_by_id, annotation_id", creator+`, `+seededAnnotation), want: checkViolationState},
	})
}

func TestObservationLinksIndexEveryKeyTheirCascadesFollow(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	for index, want := range map[string]string{
		"observation_links_observation_idx": "(observation_id)",
		"observation_links_block_idx":       "(block_id) WHERE (block_id IS NOT NULL)",
		"observation_links_dashboard_idx":   "(dashboard_id)",
		"observation_links_annotation_idx":  "(annotation_id) WHERE (annotation_id IS NOT NULL)",
	} {
		var def string
		if err := d.SQLDB(t).QueryRowContext(t.Context(), `SELECT indexdef FROM pg_indexes WHERE indexname = $1`, index).Scan(&def); err != nil {
			t.Fatalf("%s: %v", index, err)
		}
		if !strings.Contains(def, want) {
			t.Errorf("%s = %s, want it on %s", index, def, want)
		}
	}
}

func TestAccessRequestsTakeDatasourceRequestsBesideDashboardAndObservationOnes(t *testing.T) {
	t.Parallel()
	datasource := func(extra string) string {
		return `INSERT INTO access_requests (workspace_id, id, requester_kind, requester_id, requester_name, granters, target_kind, target_id` + extra + `)
			VALUES ($1, gen_random_uuid(), 'user', ` + seededPerson + `, 'Seed', '{}', 'datasource', (SELECT id FROM datasources WHERE workspace_id = $1)`
	}
	open := datasource("") + `)`
	decided := datasource(", decision, decided_at") + `, 'declined', now())`
	runStateCases(t, []stateCase{
		{name: "a datasource request names no dashboard or observation", stmt: open},
		{name: "a person has one open request per datasource", setup: []string{open}, stmt: open, want: uniqueViolationState},
		{name: "a decided request does not block a new one", setup: []string{decided}, stmt: open},
		{name: "a decision needs its time", stmt: datasource(", decision") + `, 'granted')`, want: checkViolationState},
		{name: "a target needs its kind", stmt: `UPDATE access_requests SET target_id = gen_random_uuid() WHERE workspace_id = $1`, want: checkViolationState},
		{name: "a request with no object is refused", stmt: `INSERT INTO access_requests (workspace_id, id, requester_kind, requester_id, requester_name, granters) VALUES ($1, gen_random_uuid(), 'user', ` + seededPerson + `, 'Seed', '{}')`, want: checkViolationState},
		{name: "a datasource request carrying a dashboard is refused", stmt: datasource(", dashboard_id") + `, ` + seededDashboard + `)`, want: checkViolationState},
	})
}

func TestWorkspaceMembersCarryAnIdAndAStateThatMatchesTheirUser(t *testing.T) {
	t.Parallel()
	runStateCases(t, []stateCase{
		{name: "a member written as before is active with an id", stmt: `UPDATE workspace_members SET role = 'viewer' WHERE workspace_id = $1 AND state = 'active' AND id IS NOT NULL`},
		{name: "an invited row with a user is refused", stmt: `UPDATE workspace_members SET state = 'invited', email = 'a@b.test', invited_by_kind = 'user', invited_by_id = gen_random_uuid() WHERE workspace_id = $1`, want: checkViolationState},
		{name: "an unknown state is refused", stmt: `UPDATE workspace_members SET state = 'pending' WHERE workspace_id = $1`, want: checkViolationState},
		{name: "an email is bounded", stmt: `UPDATE workspace_members SET email = 'a' WHERE workspace_id = $1`, want: checkViolationState},
	})
	d := dbtest.New(t)
	ws := dbtest.SeedWorkspace(t, d)
	var distinct, rows int
	if err := d.SQLDB(t).QueryRowContext(t.Context(), `SELECT count(DISTINCT id), count(*) FROM workspace_members WHERE workspace_id = $1`, ws).Scan(&distinct, &rows); err != nil || rows == 0 || distinct != rows {
		t.Fatalf("distinct ids = %d of %d rows (%v)", distinct, rows, err)
	}
}

func TestDashboardViewsTakeADayACountAndALastView(t *testing.T) {
	t.Parallel()
	runStateCases(t, []stateCase{
		{name: "a view is counted for its day", stmt: `UPDATE dashboard_views SET day = current_date, views = 3, last_viewed_at = now() WHERE workspace_id = $1`},
		{name: "a count is positive", stmt: `UPDATE dashboard_views SET views = 0 WHERE workspace_id = $1`, want: checkViolationState},
	})
}
