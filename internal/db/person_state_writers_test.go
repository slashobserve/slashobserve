package db_test

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const personStateShapeViolations = `SELECT count(*)::int FROM person_state WHERE NOT (
	kind IN ('read', 'pin', 'archive', 'mute', 'star', 'home', 'inbox_item', 'inbox_cursor')
	AND CASE WHEN kind IN ('inbox_item', 'inbox_cursor') THEN target_kind IS NULL AND target_id IS NULL
		ELSE target_kind IS NOT NULL AND target_id IS NOT NULL END
	AND (kind <> 'inbox_item' OR (seq IS NOT NULL AND unread IS NOT NULL AND done IS NOT NULL))
	AND (kind <> 'inbox_cursor' OR (read_xid IS NOT NULL AND read_seq IS NOT NULL))
	AND (kind <> 'read' OR read_at IS NOT NULL))`

func TestEveryPersonStateWriterKeepsItsRowsInShape(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	board := dashboardIn(w.a, t, q, folderIn(w.a, t, q, "Ops").ID, w.user, "Board")
	other := dashboardIn(w.a, t, q, folderIn(w.a, t, q, "More").ID, w.user, "Other")
	seq, err := activityOn(w.a, q, board.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	xid, err := q.ActivityXid(w.a, seq)
	if err != nil {
		t.Fatal(err)
	}

	if found, err := q.StarDashboard(w.a, dbsqlc.StarDashboardParams{UserID: w.user, DashboardID: board.ID}); err != nil || !found {
		t.Fatalf("star = %v, %v", found, err)
	}
	if found, err := q.StarDashboard(w.a, dbsqlc.StarDashboardParams{UserID: w.user, DashboardID: board.ID}); err != nil || !found {
		t.Fatalf("starring twice = %v, %v", found, err)
	}
	for _, d := range []pgtype.UUID{board.ID, other.ID, other.ID} {
		if err := q.SetHomeDashboard(w.a, dbsqlc.SetHomeDashboardParams{UserID: w.user, DashboardID: d}); err != nil {
			t.Fatal(err)
		}
	}
	if err := q.SetInboxItemUnread(w.a, dbsqlc.SetInboxItemUnreadParams{UserID: w.user, Seq: seq, Unread: true}); err != nil {
		t.Fatal(err)
	}
	if err := q.SetInboxItemDone(w.a, dbsqlc.SetInboxItemDoneParams{UserID: w.user, Seq: seq}); err != nil {
		t.Fatal(err)
	}
	if err := q.ReopenInboxItem(w.a, dbsqlc.ReopenInboxItemParams{UserID: w.user, Seq: seq}); err != nil {
		t.Fatal(err)
	}
	if err := q.MarkInboxRead(w.a, dbsqlc.MarkInboxReadParams{UserID: w.user, ReadXid: xid, ReadSeq: seq}); err != nil {
		t.Fatal(err)
	}

	for kind, want := range map[string]int{"star": 1, "home": 1, "inbox_cursor": 1, "inbox_item": 0} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM person_state WHERE kind = $1`, kind); n != want {
			t.Errorf("%d rows of kind %s, want %d", n, kind, want)
		}
	}
	if got := rawScalar[string](t, raw, `SELECT target_id::text FROM person_state WHERE kind = 'home'`); got != uuid.UUID(other.ID.Bytes).String() {
		t.Errorf("the home dashboard is %s, want the last one set", got)
	}
	if n := rawScalar[int](t, raw, personStateShapeViolations); n != 0 {
		t.Errorf("%d person_state rows break the shape the writers keep", n)
	}
}

func TestAStarDuringADashboardDeleteAnswersNotFoundAndLeavesNoOrphan(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	board := dashboardIn(w.a, t, q, folderIn(w.a, t, q, "Ops").ID, w.user, "Board")

	locked := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	letTheDeleteGo := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(letTheDeleteGo)
	deleted := make(chan error, 1)
	go func() {
		deleted <- raw.InTx(w.a, func(tq *dbsqlc.Queries) error {
			if _, err := tq.LockDashboardForDelete(w.a, board.ID); err != nil {
				return err
			}
			close(locked)
			<-release
			if _, err := tq.DeleteDashboard(w.a, board.ID); err != nil {
				return err
			}
			return tq.DeleteDashboardStars(w.a, board.ID)
		})
	}()
	<-locked

	type starred struct {
		found bool
		err   error
	}
	starring := make(chan starred, 1)
	go func() {
		found, err := q.StarDashboard(w.a, dbsqlc.StarDashboardParams{UserID: w.user, DashboardID: board.ID})
		starring <- starred{found, err}
	}()
	select {
	case got := <-starring:
		t.Fatalf("a star finished while the dashboard delete held the row: %+v", got)
	case <-time.After(500 * time.Millisecond):
	}
	letTheDeleteGo()
	if err := <-deleted; err != nil {
		t.Fatal(err)
	}
	if got := <-starring; got.err != nil || got.found {
		t.Errorf("a star that waited for the delete = %+v, want not found", got)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM person_state WHERE kind = 'star'`); n != 0 {
		t.Errorf("%d stars outlive the dashboard", n)
	}
}

func TestDeletingAPersonDeletesTheStarsOnTheirPersonalDashboards(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	bea := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'bea', 'bea@example.com', 'Bea', 'editor', '{}') RETURNING id::text`)
	raw.Exec(t, `INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'editor')`, w.aID, bea)
	personal := rawScalar[string](t, raw, `SELECT id::text FROM folders WHERE owner_id = $1`, bea)
	mine := dashboardIn(w.a, t, q, pgUUID(t, personal), pgUUID(t, bea), "Beas")
	kept := dashboardIn(w.a, t, q, folderIn(w.a, t, q, "Ops").ID, w.user, "Kept")
	for _, d := range []pgtype.UUID{mine.ID, kept.ID} {
		if found, err := q.StarDashboard(w.a, dbsqlc.StarDashboardParams{UserID: w.user, DashboardID: d}); err != nil || !found {
			t.Fatalf("star = %v, %v", found, err)
		}
	}

	raw.Exec(t, `DELETE FROM users WHERE id = $1`, bea)

	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM dashboards WHERE id = $1`, mine.ID); n != 0 {
		t.Fatal("the personal dashboard outlives its owner")
	}
	if got := rawScalar[string](t, raw, `SELECT string_agg(target_id::text, ',') FROM person_state WHERE kind = 'star'`); got != uuid.UUID(kept.ID.Bytes).String() {
		t.Errorf("stars left = %s, want only the one on the kept dashboard", got)
	}
}
