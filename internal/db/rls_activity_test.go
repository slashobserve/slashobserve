package db_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const beforeActivityMigrations = 41

func seedActivityBeforeWorkspaces(t *testing.T, raw *dbtest.Database) (user string) {
	t.Helper()
	user = rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'ed', 'ed@example.com', 'Ed', 'editor', '{}') RETURNING id::text`)
	general := rawScalar[string](t, raw, `SELECT id::text FROM folders WHERE general`)
	dash := rawScalar[string](t, raw, `INSERT INTO dashboards (workspace_id, title, folder_id, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
		VALUES ('00000000-0000-0000-0000-000000000001', 'Kept', $1, 1, 'user', $2, 'Ed', 'direct') RETURNING id::text`, general, user)
	seq := rawScalar[int](t, raw, `INSERT INTO activity (type, target_kind, target_id, actor_kind, actor_id, actor_name)
		VALUES ('user.invited', 'user', $1, 'user', $1, 'Ed') RETURNING seq::int`, user)
	raw.Exec(t, `INSERT INTO access_requests (id, dashboard_id, requester_kind, requester_id, requester_name, granters, activity_seq)
		VALUES (gen_random_uuid(), $1, 'user', $2, 'Ed', ARRAY[$2]::uuid[], $3)`, dash, user, seq)
	raw.Exec(t, `INSERT INTO inbox_cursors (user_id, read_xid, read_seq) VALUES ($1, '1'::xid8, 1)`, user)
	raw.Exec(t, `INSERT INTO inbox_item_states (user_id, seq, unread) VALUES ($1, $2, true)`, user, seq)
	raw.Exec(t, `SELECT audit_events_add_partition(current_date)`)
	raw.Exec(t, `INSERT INTO audit_events (id, occurred_at, category, action, outcome, actor_kind, initiator, origin, server_id, server_version)
		VALUES (gen_random_uuid(), now(), 'system', 'server.start', 'success', 'system', 'system', 'job', 's1', 'v1')`)
	return user
}

func TestActivityOfAnOlderDatabaseKeepsItsFilesAndLandsInTheOneWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeActivityMigrations); err != nil {
		t.Fatal(err)
	}
	seedActivityBeforeWorkspaces(t, raw)

	files := `SELECT string_agg(relname || ':' || relfilenode, ',' ORDER BY relname) FROM pg_class WHERE relname IN ('activity', 'access_requests', 'inbox_cursors', 'inbox_item_states') OR relname ~ '^audit_events_[0-9]{8}$'`
	before := rawScalar[string](t, raw, files)
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := rawScalar[string](t, raw, files); after != before {
		t.Errorf("the migration rewrote a table: %s, then %s", before, after)
	}
	for _, table := range []string{"activity", "audit_events", "access_requests", "inbox_cursors", "inbox_item_states"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table+` WHERE workspace_id = $1`, workspace.DefaultID); n != 1 {
			t.Errorf("%s has %d rows in the one workspace, want 1", table, n)
		}
		if got := rawScalar[string](t, raw, `SELECT pg_get_expr(d.adbin, d.adrelid) FROM pg_attrdef d JOIN pg_attribute a ON a.attrelid = d.adrelid AND a.attnum = d.adnum WHERE d.adrelid = $1::regclass AND a.attname = 'workspace_id'`, table); !strings.Contains(got, "current_setting") {
			t.Errorf("the default of %s.workspace_id is %s, want the statement's workspace", table, got)
		}
	}
	for index, want := range map[string]string{
		"activity_workspace_id_seq_key": "UNIQUE INDEX activity_workspace_id_seq_key ON public.activity USING btree (workspace_id, seq)",
		"activity_position_idx":         "(workspace_id, xid, seq)",
		"activity_inbox_idx":            "(workspace_id, xid, seq) WHERE",
		"activity_created_idx":          "(workspace_id, created_at)",
		"access_requests_requester_idx": "(workspace_id, requester_kind, requester_id) WHERE",
		"inbox_cursors_pkey":            "(workspace_id, user_id)",
	} {
		if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef($1::regclass)`, index); !strings.Contains(got, want) {
			t.Errorf("%s is %s, want %s", index, got, want)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_index WHERE NOT indisvalid AND indrelid = 'activity'::regclass`); n != 0 {
		t.Errorf("%d invalid indexes on activity after the migration", n)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_indexes WHERE tablename = 'activity' AND indexname LIKE '%\_ws\_idx'`); n != 0 {
		t.Errorf("%d _ws_idx indexes are left on activity", n)
	}
	for _, table := range []string{"activity", "audit_events", "access_requests", "inbox_cursors", "inbox_item_states"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_policies WHERE tablename = $1 AND policyname = $1 || '_workspace'`, table); n != 1 {
			t.Errorf("%s has %d workspace policies, want 1", table, n)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_constraint WHERE NOT convalidated AND connamespace = 'public'::regnamespace`); n != 0 {
		t.Errorf("%d constraints are left unvalidated", n)
	}
}

func TestTakingTheActivityIndexesBackLeavesNoWorkspaceColumn(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	if err := db.MigrateDownTo(t.Context(), raw.DB, beforeActivityMigrations); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"activity", "audit_events"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_attribute WHERE attrelid = $1::regclass AND attname = 'workspace_id' AND NOT attisdropped`, table); n != 0 {
			t.Errorf("%s keeps workspace_id after the way back", table)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_indexes WHERE tablename = 'activity' AND (indexname LIKE '%\_ws\_idx' OR indexname = 'activity_workspace_id_seq_key')`); n != 0 {
		t.Errorf("%d workspace indexes are left on activity after the way back", n)
	}
	for index, want := range map[string]string{
		"activity_position_idx":         "(xid, seq)",
		"activity_inbox_idx":            "(xid, seq) WHERE",
		"activity_created_idx":          "(created_at)",
		"access_requests_requester_idx": "(requester_kind, requester_id) WHERE",
		"inbox_cursors_pkey":            "(user_id)",
	} {
		if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef($1::regclass)`, index); !strings.Contains(got, want) || strings.Contains(got, "workspace_id") {
			t.Errorf("%s after the way back is %s, want %s", index, got, want)
		}
	}
	for constraint, want := range map[string]string{
		"activity_folder_id_fkey":           "FOREIGN KEY (folder_id) REFERENCES folders(id) ON DELETE CASCADE",
		"access_requests_dashboard_id_fkey": "FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE",
		"access_requests_activity_seq_fkey": "FOREIGN KEY (activity_seq) REFERENCES activity(seq) ON DELETE SET NULL",
		"inbox_item_states_seq_fkey":        "FOREIGN KEY (seq) REFERENCES activity(seq) ON DELETE CASCADE",
	} {
		if got := rawScalar[string](t, raw, `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname = $1`, constraint); got != want {
			t.Errorf("%s after the way back is %s, want %s", constraint, got, want)
		}
	}
}

func activityOn(ctx context.Context, q *dbsqlc.Queries, dashboard, by pgtype.UUID) (int64, error) {
	return q.InsertActivity(ctx, dbsqlc.InsertActivityParams{
		Type: "dashboard.created", TargetKind: "dashboard", TargetID: dashboard, OwnerKind: "dashboard", OwnerID: dashboard,
		ActorKind: "user", ActorID: by, ActorName: "Ada", Data: []byte(`{}`),
	})
}

func accessRequestFor(ctx context.Context, q *dbsqlc.Queries, dashboard, by pgtype.UUID, seq int64) error {
	_, err := q.InsertAccessRequest(ctx, dbsqlc.InsertAccessRequestParams{
		ID: pgUUID2(), DashboardID: dashboard, RequesterKind: "user", RequesterID: by, RequesterName: "Ada",
		Granters: []pgtype.UUID{by}, ActivitySeq: seq,
	})
	return err
}

func TestActivityInboxAndAccessRequestsOfTwoWorkspacesStayApart(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	boardA := dashboardIn(w.a, t, q, folderIn(w.a, t, q, "Ops").ID, w.user, "Board")
	boardB := dashboardIn(w.b, t, q, folderIn(w.b, t, q, "Ops").ID, w.user, "Board")

	seqA, err := activityOn(w.a, q, boardA.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	seqB, err := activityOn(w.b, q, boardB.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM activity WHERE seq = $1`, seqB); got != w.bID {
		t.Errorf("activity appended in workspace B landed in %s", got)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM activity`); n != 1 {
		t.Errorf("workspace A sees %d activity rows, want its own 1", n)
	}
	if got := rawScalar[string](t, raw, `SELECT folder_id::text FROM activity WHERE seq = $1`, seqB); got != rawScalar[string](t, raw, `SELECT folder_id::text FROM dashboards WHERE id = $1`, boardB.ID) {
		t.Errorf("activity of workspace B names folder %s", got)
	}
	if _, err := activityOn(w.a, q, boardB.ID, w.user); err != nil {
		t.Fatalf("an append naming another workspace's dashboard = %v, want a row with no folder", err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM activity WHERE workspace_id = $1 AND folder_id IS NULL`, w.aID); n != 1 {
		t.Errorf("%d rows of workspace A have no folder, want the one that named workspace B's dashboard", n)
	}
	if _, err := db.ScopedPool(w.d).Exec(w.a, `INSERT INTO activity (type, target_kind, target_id, actor_kind, actor_id, actor_name, folder_id) VALUES ('dashboard.created', 'dashboard', gen_random_uuid(), 'user', gen_random_uuid(), 'Ada', $1)`, rawScalar[string](t, raw, `SELECT folder_id::text FROM dashboards WHERE id = $1`, boardB.ID)); sqlState(err) != foreignKeyViolation {
		t.Errorf("activity of workspace A in workspace B's folder = %v, want a foreign key refusal", err)
	}

	read := pgtype.Uint64{Uint64: 5, Valid: true}
	for _, ctx := range []context.Context{w.a, w.b} {
		if err := q.MarkInboxRead(ctx, dbsqlc.MarkInboxReadParams{UserID: w.user, ReadXid: read, ReadSeq: 5}); err != nil {
			t.Fatal(err)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM inbox_cursors WHERE user_id = $1`, w.user); n != 2 {
		t.Errorf("a person has %d inbox cursors across two workspaces, want one in each", n)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM inbox_cursors`); n != 1 {
		t.Errorf("workspace A sees %d cursors, want its own 1", n)
	}
	if err := q.MarkInboxRead(w.a, dbsqlc.MarkInboxReadParams{UserID: w.user, ReadXid: pgtype.Uint64{Uint64: 9, Valid: true}, ReadSeq: 9}); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[int](t, raw, `SELECT read_seq::int FROM inbox_cursors WHERE user_id = $1 AND workspace_id = $2`, w.user, w.bID); got != 5 {
		t.Errorf("moving workspace A's cursor moved workspace B's to %d", got)
	}

	if err := q.SetInboxItemUnread(w.a, dbsqlc.SetInboxItemUnreadParams{UserID: w.user, Seq: seqA, Unread: true}); err != nil {
		t.Fatal(err)
	}
	if err := q.SetInboxItemUnread(w.a, dbsqlc.SetInboxItemUnreadParams{UserID: w.user, Seq: seqB, Unread: true}); sqlState(err) != foreignKeyViolation {
		t.Errorf("an inbox state of workspace A on workspace B's activity = %v, want a foreign key refusal", err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM inbox_item_states WHERE seq = $1`, seqA); got != w.aID {
		t.Errorf("an inbox state made in workspace A landed in %s", got)
	}
	if n := w.countIn(w.b, t, `SELECT count(*) FROM inbox_item_states`); n != 0 {
		t.Errorf("workspace B sees %d inbox states of workspace A", n)
	}

	if err := accessRequestFor(w.a, q, boardA.ID, w.user, seqA); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM access_requests`); got != w.aID {
		t.Errorf("an access request made in workspace A landed in %s", got)
	}
	if err := accessRequestFor(w.a, q, boardB.ID, w.user, seqA); sqlState(err) != foreignKeyViolation {
		t.Errorf("an access request of workspace A for workspace B's dashboard = %v, want a foreign key refusal", err)
	}
	if err := accessRequestFor(w.a, q, boardA.ID, w.user, seqB); sqlState(err) != foreignKeyViolation {
		t.Errorf("an access request of workspace A noting workspace B's activity = %v, want a foreign key refusal", err)
	}
	if n := w.countIn(w.b, t, `SELECT count(*) FROM access_requests`); n != 0 {
		t.Errorf("workspace B sees %d access requests of workspace A", n)
	}

	raw.Exec(t, `DELETE FROM activity WHERE seq = $1`, seqA)
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text || ',' || (activity_seq IS NULL)::text FROM access_requests`); got != w.aID+",true" {
		t.Errorf("pruning the activity left the access request as %s, want its workspace kept and the link cleared", got)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM inbox_item_states WHERE seq = $1`, seqA); n != 0 {
		t.Errorf("%d inbox states outlive the activity they point to", n)
	}
}

func TestTakingTheActivityMigrationBackKeepsTheDefaultWorkspacesRowsAndTheAuditTrail(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	boardA := dashboardIn(w.a, t, q, folderIn(w.a, t, q, "Ops").ID, w.user, "Board")
	boardB := dashboardIn(w.b, t, q, folderIn(w.b, t, q, "Ops").ID, w.user, "Board")
	seqA, err := activityOn(w.a, q, boardA.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	seqB, err := activityOn(w.b, q, boardB.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	for _, ctx := range []context.Context{w.a, w.b} {
		if err := q.MarkInboxRead(ctx, dbsqlc.MarkInboxReadParams{UserID: w.user, ReadXid: pgtype.Uint64{Uint64: 5, Valid: true}, ReadSeq: 5}); err != nil {
			t.Fatal(err)
		}
	}
	if err := q.SetInboxItemUnread(w.a, dbsqlc.SetInboxItemUnreadParams{UserID: w.user, Seq: seqA, Unread: true}); err != nil {
		t.Fatal(err)
	}
	if err := q.SetInboxItemUnread(w.b, dbsqlc.SetInboxItemUnreadParams{UserID: w.user, Seq: seqB, Unread: true}); err != nil {
		t.Fatal(err)
	}
	if err := accessRequestFor(w.b, q, boardB.ID, w.user, seqB); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, `SELECT audit_events_add_partition(current_date)`)
	for _, workspaceID := range []string{w.aID, w.bID} {
		raw.Exec(t, `INSERT INTO audit_events (workspace_id, id, occurred_at, category, action, outcome, actor_kind, initiator, origin, server_id, server_version)
			VALUES ($1, $2, now(), 'system', 'server.start', 'success', 'system', 'system', 'job', 's1', 'v1')`, workspaceID, uuid.New())
	}

	if err := db.MigrateDownTo(t.Context(), raw.DB, beforeActivityMigrations); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"activity": 1, "inbox_cursors": 1, "inbox_item_states": 1, "access_requests": 0, "audit_events": 2} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table); n != want {
			t.Errorf("%d rows in %s after the way back, want %d", n, table, want)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM activity WHERE seq = $1`, seqA); n != 1 {
		t.Error("the default workspace's activity is gone after the way back")
	}
	unconverted := dbtest.Unconverted{NotYetInAWorkspace: []string{"access_requests", "activity", "audit_events", "inbox_cursors", "inbox_item_states", "oauth_codes", "oauth_grants", "oauth_requests", "oauth_tokens", "user_invites"}}
	for _, problem := range dbtest.IsolationProblems(t, raw, unconverted) {
		t.Errorf("after the way back: %s", problem)
	}
}
