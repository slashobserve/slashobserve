package db_test

import (
	"testing"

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
	thread, err := threadOnDashboard(w.a, q, board.ID)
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
	if n, err := q.MarkThreadRead(w.a, dbsqlc.MarkThreadReadParams{UserID: w.user, ThreadID: thread.ID}); err != nil || n != 1 {
		t.Fatalf("mark thread read = %d, %v", n, err)
	}

	for kind, want := range map[string]int{"star": 1, "home": 1, "inbox_cursor": 1, "read": 1, "inbox_item": 0} {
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

func TestAThreadReadIsKeptOnTheMessageTheThreadMapsTo(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	board := dashboardIn(w.a, t, q, folderIn(w.a, t, q, "Ops").ID, w.user, "Board")
	thread, err := threadOnDashboard(w.a, q, board.ID)
	if err != nil {
		t.Fatal(err)
	}
	author := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'bea', 'bea@example.com', 'Bea', 'editor', '{}') RETURNING id::text`)
	raw.Exec(t, `INSERT INTO thread_messages (workspace_id, thread_id, body, author_kind, author_id, author_name, client_id) VALUES ($3, $1, 'hello', 'user', $2, 'Bea', gen_random_uuid())`, thread.ID, author, w.aID)
	conversation := rawScalar[string](t, raw, `INSERT INTO conversations (workspace_id, subject_kind, dashboard_id, visibility) VALUES ($1, 'dashboard', $2, 'shared') RETURNING id::text`, w.aID, board.ID)
	message := rawScalar[string](t, raw, `INSERT INTO messages (workspace_id, conversation_id, author_kind, author_id, author_name, body) VALUES ($1, $2, 'user', $3, 'Bea', 'hello') RETURNING id::text`, w.aID, conversation, author)
	raw.Exec(t, `INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($1, $2, $3, $4)`, w.aID, thread.ID, conversation, message)

	unread := func() int {
		ids, err := q.UnreadThreads(w.a, dbsqlc.UnreadThreadsParams{ThreadIds: []pgtype.UUID{thread.ID}, ReaderKind: "user", ReaderID: w.user})
		if err != nil {
			t.Fatal(err)
		}
		return len(ids)
	}
	if unread() != 1 {
		t.Fatal("a thread with a message from someone else is not unread before it is read")
	}
	if n, err := q.MarkThreadRead(w.a, dbsqlc.MarkThreadReadParams{UserID: w.user, ThreadID: thread.ID}); err != nil || n != 1 {
		t.Fatalf("mark thread read = %d, %v", n, err)
	}
	if got := rawScalar[string](t, raw, `SELECT target_kind || ':' || target_id::text FROM person_state WHERE kind = 'read'`); got != "message:"+message {
		t.Errorf("the read is kept on %s, want the mapped message", got)
	}
	if unread() != 0 {
		t.Error("a thread stays unread after it is read")
	}
}
