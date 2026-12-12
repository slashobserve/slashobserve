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

func threadOnDashboard(ctx context.Context, q *dbsqlc.Queries, dashboard pgtype.UUID) (dbsqlc.Thread, error) {
	return q.CreateThread(ctx, dbsqlc.CreateThreadParams{DashboardID: dashboard, DashboardVersion: pgtype.Int4{Int32: 1, Valid: true}})
}

func messageIn(ctx context.Context, q *dbsqlc.Queries, thread, by pgtype.UUID, mutate func(*dbsqlc.CreateMessageParams)) (dbsqlc.ThreadMessage, error) {
	in := dbsqlc.CreateMessageParams{ThreadID: thread, Body: "hello", AuthorKind: "user", AuthorID: by, AuthorName: "Ada"}
	if mutate != nil {
		mutate(&in)
	}
	return q.CreateMessage(ctx, in)
}

func TestThreadsOfTwoWorkspacesStayApart(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	scoped := db.ScopedPool(w.d)
	opsA := folderIn(w.a, t, q, "Ops")
	opsB := folderIn(w.b, t, q, "Ops")
	boardA := dashboardIn(w.a, t, q, opsA.ID, w.user, "Board")
	boardB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Board")
	obsA := observationIn(w.a, t, q, opsA.ID, w.user, "Outage")
	obsB := observationIn(w.b, t, q, opsB.ID, w.user, "Outage")
	blockB, err := q.InsertBlock(w.b, dbsqlc.InsertBlockParams{ObservationID: obsB.ID, Kind: "text", State: "live", Width: "full", Body: []byte(`{}`), CreatedByKind: "user", CreatedByID: w.user, CreatedByName: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	annotationB, err := q.InsertAnnotation(w.b, dbsqlc.InsertAnnotationParams{DashboardID: boardB.ID, TimeFrom: pgtype.Timestamptz{Time: time.Now(), Valid: true}, Text: "deploy", Tags: []string{}})
	if err != nil {
		t.Fatal(err)
	}
	proposalB, err := proposalIn(w.b, q, boardB.ID, w.user, pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}
	runA, err := runOnDashboardIn(w.a, q, boardA.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	runB, err := runOnDashboardIn(w.b, q, boardB.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	findingB, err := q.InsertFinding(w.b, dbsqlc.InsertFindingParams{
		DashboardID: boardB.ID, ObservationID: obsB.ID, Title: "Cause", Markdown: "text", Evidence: []byte(`[]`),
		TimeFrom: pgtype.Timestamptz{Time: now.Add(-time.Hour), Valid: true}, TimeTo: pgtype.Timestamptz{Time: now, Valid: true},
		CreatedByKind: "user", CreatedByID: w.user, CreatedByName: "Ada",
	})
	if err != nil {
		t.Fatal(err)
	}

	threadA, err := threadOnDashboard(w.a, q, boardA.ID)
	if err != nil {
		t.Fatal(err)
	}
	threadB, err := threadOnDashboard(w.b, q, boardB.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM threads WHERE id = $1`, threadB.ID); got != w.bID {
		t.Errorf("a thread made in workspace B landed in %s", got)
	}
	if _, err := q.GetThread(w.a, threadB.ID); err == nil {
		t.Error("workspace A reads workspace B's thread")
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM threads`); n != 1 {
		t.Errorf("workspace A sees %d threads, want its own 1", n)
	}
	if tag, err := scoped.Exec(w.a, `UPDATE threads SET agent_off = false WHERE id = $1`, threadB.ID); err != nil || tag.RowsAffected() != 0 {
		t.Errorf("workspace A updated workspace B's thread: %v, %v", tag, err)
	}
	if tag, err := scoped.Exec(w.a, `DELETE FROM threads WHERE id = $1`, threadB.ID); err != nil || tag.RowsAffected() != 0 {
		t.Errorf("workspace A deleted workspace B's thread: %v, %v", tag, err)
	}

	refused := func(what string, err error) {
		t.Helper()
		if sqlState(err) != foreignKeyViolation {
			t.Errorf("%s = %v, want a foreign key refusal", what, err)
		}
	}
	_, err = threadOnDashboard(w.a, q, boardB.ID)
	refused("a thread of workspace A on workspace B's dashboard", err)
	_, err = q.CreateThread(w.a, dbsqlc.CreateThreadParams{AnnotationID: annotationB.ID})
	refused("a thread of workspace A on workspace B's annotation", err)
	_, err = q.CreateThread(w.a, dbsqlc.CreateThreadParams{ObservationID: obsB.ID})
	refused("a thread of workspace A on workspace B's observation", err)
	_, err = q.CreateThread(w.a, dbsqlc.CreateThreadParams{ProposalID: proposalB.ID})
	refused("a thread of workspace A on workspace B's proposal", err)
	_, err = q.CreateThread(w.a, dbsqlc.CreateThreadParams{ObservationID: obsA.ID, Anchor: []byte(`{}`), BlockID: blockB.ID})
	refused("a thread of workspace A on workspace B's block", err)
	_, err = scoped.Exec(w.a, `INSERT INTO threads (finding_id) VALUES ($1)`, findingB.ID)
	refused("a thread of workspace A on workspace B's finding", err)
	if _, err := q.CreateThread(w.b, dbsqlc.CreateThreadParams{AnnotationID: annotationB.ID}); err != nil {
		t.Errorf("workspace B opens a thread on its own annotation: %v", err)
	}
	if _, err := q.CreateThread(w.b, dbsqlc.CreateThreadParams{ProposalID: proposalB.ID}); err != nil {
		t.Errorf("workspace B opens a thread on its own proposal: %v", err)
	}

	messageB, err := messageIn(w.b, q, threadB.ID, w.user, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM thread_messages WHERE id = $1`, messageB.ID); got != w.bID {
		t.Errorf("a message written in workspace B landed in %s", got)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM thread_messages`); n != 0 {
		t.Errorf("workspace A sees %d messages of workspace B", n)
	}
	_, err = messageIn(w.a, q, threadB.ID, w.user, nil)
	refused("a message of workspace A in workspace B's thread", err)
	_, err = messageIn(w.a, q, threadA.ID, w.user, func(in *dbsqlc.CreateMessageParams) { in.ReplyToID = messageB.ID })
	refused("a message of workspace A replying to workspace B's message", err)
	_, err = messageIn(w.a, q, threadA.ID, w.user, func(in *dbsqlc.CreateMessageParams) { in.ObservationBlockID = blockB.ID })
	refused("a message of workspace A naming workspace B's block", err)
	messageA, err := messageIn(w.a, q, threadA.ID, w.user, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = scoped.Exec(w.a, `UPDATE thread_messages SET run_id = $1 WHERE id = $2`, runB.ID, messageA.ID)
	refused("a message of workspace A answered by workspace B's run", err)
	if _, err := scoped.Exec(w.a, `UPDATE thread_messages SET run_id = $1 WHERE id = $2`, runA.ID, messageA.ID); err != nil {
		t.Errorf("a message of workspace A answered by its own run: %v", err)
	}
	if _, err := messageIn(w.b, q, threadB.ID, w.user, func(in *dbsqlc.CreateMessageParams) { in.ReplyToID = messageB.ID }); err != nil {
		t.Errorf("workspace B replies to its own message: %v", err)
	}

	mention := func(ctx context.Context, message pgtype.UUID) error {
		return mentionIn(ctx, w.d, message, "Ada", w.user, pgtype.UUID{}, pgtype.UUID{})
	}
	refused("a mention of workspace A on workspace B's message", mention(w.a, messageB.ID))
	if err := mention(w.b, messageB.ID); err != nil {
		t.Fatal(err)
	}
	accountA := pgUUID(t, rawScalar[string](t, raw, `INSERT INTO service_accounts (name, workspace_id) VALUES ('a-bot', $1) RETURNING id::text`, w.aID))
	accountB := pgUUID(t, rawScalar[string](t, raw, `INSERT INTO service_accounts (name, workspace_id) VALUES ('b-bot', $1) RETURNING id::text`, w.bID))
	agentMention := func(ctx context.Context, message, account pgtype.UUID) error {
		return mentionIn(ctx, w.d, message, "bot", pgtype.UUID{}, pgtype.UUID{}, account)
	}
	refused("a mention of workspace A naming workspace B's service account", agentMention(w.a, messageA.ID, accountB))
	if err := agentMention(w.a, messageA.ID, accountA); err != nil {
		t.Errorf("a mention of workspace A naming its own service account: %v", err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM thread_mentions WHERE message_id = $1`, messageB.ID); got != w.bID {
		t.Errorf("a mention made in workspace B landed in %s", got)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM thread_mentions WHERE user_id IS NOT NULL`); n != 0 {
		t.Errorf("workspace A sees %d mentions of workspace B", n)
	}

	conversationB := rawScalar[string](t, raw, `INSERT INTO conversations (workspace_id, subject_kind, dashboard_id, visibility) VALUES ($1, 'dashboard', $2, 'shared') RETURNING id::text`, w.bID, boardB.ID)
	raw.Exec(t, `INSERT INTO messages (id, workspace_id, conversation_id, author_kind, author_id, author_name, body) VALUES ($1, $2, $3, 'user', $4, 'Ada', 'hello')`, threadB.ID, w.bID, conversationB, w.user)
	raw.Exec(t, `INSERT INTO messages (id, workspace_id, conversation_id, thread_id, author_kind, author_id, author_name, body) VALUES ($1, $2, $3, $4, 'user', $5, 'Ada', 'hello')`, messageB.ID, w.bID, conversationB, threadB.ID, w.user)
	if n, err := q.MarkThreadRead(w.a, dbsqlc.MarkThreadReadParams{ThreadID: threadB.ID, UserID: w.user}); err != nil || n != 0 {
		t.Errorf("workspace A read workspace B's thread: %d rows, %v", n, err)
	}
	if n, err := q.MarkThreadRead(w.b, dbsqlc.MarkThreadReadParams{ThreadID: threadB.ID, UserID: w.user}); err != nil || n != 1 {
		t.Fatalf("workspace B read its own thread: %d rows, %v", n, err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM person_state WHERE kind = 'read' AND target_id = $1`, threadB.ID); got != w.bID {
		t.Errorf("a read made in workspace B landed in %s", got)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM person_state WHERE kind = 'read'`); n != 0 {
		t.Errorf("workspace A sees %d reads of workspace B", n)
	}

	naming := `UPDATE runs SET input = input || jsonb_build_object('comment_id', $1::uuid, 'thread_message_id', $2::uuid) WHERE id = $3`
	if _, err := scoped.Exec(w.a, naming, threadB.ID, messageB.ID, runA.ID); err != nil {
		t.Fatal(err)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM run_rows WHERE id = $1 AND comment_id IS NULL AND thread_message_id IS NULL`, runA.ID); n != 1 {
		t.Error("a run of workspace A reads workspace B's thread and message")
	}
	if _, err := scoped.Exec(w.b, naming, threadB.ID, messageB.ID, runB.ID); err != nil {
		t.Fatal(err)
	}
	if n := w.countIn(w.b, t, `SELECT count(*) FROM run_rows WHERE id = $1 AND comment_id = $2 AND thread_message_id = $3`, runB.ID, threadB.ID, messageB.ID); n != 1 {
		t.Error("a run of workspace B does not read its own thread and message")
	}

	if tag, err := scoped.Exec(w.b, `DELETE FROM threads WHERE id = $1`, threadB.ID); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("workspace B deleted %v of its threads, %v", tag, err)
	}
	raw.Exec(t, `DELETE FROM messages WHERE conversation_id = $1`, conversationB)
	for table, count := range map[string]string{
		"thread_messages": `SELECT count(*)::int FROM thread_messages WHERE workspace_id = $1`,
		"thread_mentions": `SELECT count(*)::int FROM thread_mentions WHERE workspace_id = $1`,
		"thread_reads":    `SELECT count(*)::int FROM thread_reads WHERE workspace_id = $1`,
	} {
		if n := rawScalar[int](t, raw, count, w.bID); n != 0 {
			t.Errorf("deleting the thread left %d rows in %s", n, table)
		}
	}
	if n := w.countIn(w.b, t, `SELECT count(*) FROM run_rows WHERE id = $1 AND comment_id IS NULL AND thread_message_id IS NULL`, runB.ID); n != 1 {
		t.Error("deleting the thread left the run gone or still pointing at it")
	}
	if !enforced(t, w.d) {
		t.Error("row security reads as not enforced")
	}
}

func TestADashboardsThreadsGoWithItInItsWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	opsA := folderIn(w.a, t, q, "Ops")
	opsB := folderIn(w.b, t, q, "Ops")
	boardA := dashboardIn(w.a, t, q, opsA.ID, w.user, "Board")
	boardB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Board")
	if _, err := threadOnDashboard(w.a, q, boardA.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := threadOnDashboard(w.b, q, boardB.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ScopedPool(w.d).Exec(w.b, `DELETE FROM dashboards WHERE id = $1`, boardB.ID); err != nil {
		t.Fatal(err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM threads WHERE workspace_id = $1`, w.bID); n != 0 {
		t.Errorf("deleting the dashboard left %d of its threads", n)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM threads WHERE workspace_id = $1`, w.aID); n != 1 {
		t.Errorf("workspace A has %d threads after workspace B deleted a dashboard, want 1", n)
	}
}

func TestTheClientKeyOfAMessageIsPerWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	opsA := folderIn(w.a, t, q, "Ops")
	opsB := folderIn(w.b, t, q, "Ops")
	threadA, err := threadOnDashboard(w.a, q, dashboardIn(w.a, t, q, opsA.ID, w.user, "Board").ID)
	if err != nil {
		t.Fatal(err)
	}
	threadB, err := threadOnDashboard(w.b, q, dashboardIn(w.b, t, q, opsB.ID, w.user, "Board").ID)
	if err != nil {
		t.Fatal(err)
	}
	client := pgUUID2()
	withClient := func(in *dbsqlc.CreateMessageParams) { in.ClientID = client }

	first, err := messageIn(w.a, q, threadA.ID, w.user, withClient)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := messageIn(w.a, q, threadA.ID, w.user, withClient); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("the same client id twice in workspace A = %v, want the second to be a no-op", err)
	}
	other, err := messageIn(w.b, q, threadB.ID, w.user, withClient)
	if err != nil {
		t.Fatalf("the same client id in workspace B: %v", err)
	}
	if other.ID == first.ID {
		t.Error("workspace B returned workspace A's message for the same client id")
	}
}

func TestThreadsOfAnOlderDatabaseLandInTheOneWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 37); err != nil {
		t.Fatal(err)
	}
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'ed', 'ed@example.com', 'Ed', 'editor', '{}') RETURNING id::text`)
	general := rawScalar[string](t, raw, `SELECT id::text FROM folders WHERE general`)
	dash := rawScalar[string](t, raw, `INSERT INTO dashboards (workspace_id, title, folder_id, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
		VALUES ($1, 'Board', $2, 1, 'user', $3, 'Ed', 'direct') RETURNING id::text`, workspace.DefaultID, general, user)
	raw.Exec(t, `INSERT INTO dashboard_versions (workspace_id, dashboard_id, version, spec, summary, author_kind, author_id, author_name) VALUES ($1, $2, 1, '{}', 's', 'user', $3, 'Ed')`, workspace.DefaultID, dash, user)
	obs := rawScalar[string](t, raw, `INSERT INTO observations (workspace_id, folder_id, title, created_by_kind, created_by_id, created_by_name)
		VALUES ($1, $2, 'Outage', 'user', $3, 'Ed') RETURNING id::text`, workspace.DefaultID, general, user)
	block := rawScalar[string](t, raw, `INSERT INTO observation_blocks (workspace_id, observation_id, kind, position, body, created_by_kind, created_by_id, created_by_name)
		VALUES ($1, $2, 'text', 0, '{}', 'user', $3, 'Ed') RETURNING id::text`, workspace.DefaultID, obs, user)
	run := rawScalar[string](t, raw, `INSERT INTO agent_requests (workspace_id, dashboard_id, prompt, intent, base_version, requested_by_kind, requested_by_id, requested_by_name)
		VALUES ($1, $2, 'why', 'apply', 1, 'user', $3, 'Ed') RETURNING id::text`, workspace.DefaultID, dash, user)
	thread := rawScalar[string](t, raw, `INSERT INTO threads (dashboard_id, dashboard_version) VALUES ($1, 1) RETURNING id::text`, dash)
	pageThread := rawScalar[string](t, raw, `INSERT INTO threads (observation_id, anchor, block_id) VALUES ($1, '{"kind":"text"}', $2) RETURNING id::text`, obs, block)
	first := rawScalar[string](t, raw, `INSERT INTO thread_messages (id, thread_id, body, author_kind, author_id, author_name, client_id) VALUES ($1, $1, 'one', 'user', $2, 'Ed', gen_random_uuid()) RETURNING id::text`, thread, user)
	raw.Exec(t, `INSERT INTO thread_messages (id, thread_id, body, author_kind, author_id, author_name, reply_to_id, run_id, observation_block_id) VALUES ($1, $1, 'two', 'user', $2, 'Ed', $3, $4, $5)`, pageThread, user, nil, nil, block)
	raw.Exec(t, `INSERT INTO thread_messages (thread_id, body, author_kind, author_id, author_name, reply_to_id, run_id) VALUES ($1, 'three', 'user', $2, 'Ed', $3, $4)`, thread, user, first, run)
	raw.Exec(t, `INSERT INTO thread_mentions (message_id, user_id, name) VALUES ($1, $2, 'Ed')`, first, user)
	account := rawScalar[string](t, raw, `INSERT INTO service_accounts (name, workspace_id) VALUES ('bot', $1) RETURNING id::text`, workspace.DefaultID)
	raw.Exec(t, `INSERT INTO thread_mentions (message_id, agent_service_account_id, name) VALUES ($1, $2, 'bot')`, first, account)
	raw.Exec(t, `INSERT INTO thread_reads (user_id, thread_id, read_at) VALUES ($1, $2, now())`, user, thread)
	raw.Exec(t, `UPDATE agent_requests SET comment_id = $1, thread_message_id = $2 WHERE id = $3`, thread, first, run)

	tables := []string{"threads", "thread_messages", "thread_mentions", "thread_reads"}
	quoted := "'" + strings.Join(tables, "', '") + "'"
	files := `SELECT string_agg(relname || ':' || relfilenode, ',' ORDER BY relname) FROM pg_class WHERE relname IN (` + quoted + `)`
	before := rawScalar[string](t, raw, files)

	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := rawScalar[string](t, raw, files); after != before {
		t.Errorf("the migration rewrote a table: %s, then %s", before, after)
	}
	for table, want := range map[string]int{"threads": 2, "thread_messages": 3, "thread_mentions": 2, "thread_reads": 1} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table+` WHERE workspace_id = $1`, workspace.DefaultID); n != want {
			t.Errorf("%s has %d rows in the one workspace, want %d", table, n, want)
		}
	}
	for _, check := range []struct{ index, want string }{
		{"thread_messages_client_idx", "(workspace_id, author_kind, author_id, client_id)"},
		{"thread_messages_workspace_id_id_key", "(workspace_id, id)"},
		{"threads_workspace_id_id_key", "(workspace_id, id)"},
		{"thread_mentions_message_idx", "(workspace_id, message_id)"},
		{"thread_mentions_user_idx", "(user_id)"},
	} {
		if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef($1::regclass)`, check.index); !strings.Contains(got, check.want) {
			t.Errorf("%s is %s, want %s", check.index, got, check.want)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_indexes WHERE tablename = ANY($1) AND indexname LIKE '%\_ws\_idx'`, tables); n != 0 {
		t.Errorf("%d build indexes were left under their temporary names", n)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_index WHERE NOT indisvalid AND indrelid::regclass::text = ANY($1)`, tables); n != 0 {
		t.Errorf("%d invalid indexes after the migration", n)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_constraint WHERE NOT convalidated AND conrelid::regclass::text = ANY($1)`, append(tables, "agent_requests")); n != 0 {
		t.Errorf("%d foreign keys left not validated", n)
	}
	ctx := workspace.With(t.Context(), workspace.Default())
	q := d.Queries()
	if got, err := q.GetThread(ctx, pgUUID(t, thread)); err != nil || got.ID != pgUUID(t, thread) {
		t.Errorf("the one workspace reads its thread as %v, %v", got.ID, err)
	}
	other := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	if _, err := q.GetThread(other, pgUUID(t, thread)); err == nil {
		t.Error("another workspace reads the thread")
	}
	if !enforced(t, d) {
		t.Error("row security reads as not enforced after the upgrade")
	}
}

func TestTakingTheThreadsMigrationBackLeavesOnlyTheDefaultWorkspacesRows(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	opsA := folderIn(w.a, t, q, "Kept")
	opsB := folderIn(w.b, t, q, "Ops")
	threadA, err := threadOnDashboard(w.a, q, dashboardIn(w.a, t, q, opsA.ID, w.user, "Kept").ID)
	if err != nil {
		t.Fatal(err)
	}
	boardB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Gone")
	threadB, err := threadOnDashboard(w.b, q, boardB.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := messageIn(w.a, q, threadA.ID, w.user, nil); err != nil {
		t.Fatal(err)
	}
	messageB, err := messageIn(w.b, q, threadB.ID, w.user, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := mentionIn(w.b, w.d, messageB.ID, "Ada", w.user, pgtype.UUID{}, pgtype.UUID{}); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, `INSERT INTO thread_reads (workspace_id, user_id, thread_id, read_at) VALUES ($1, $2, $3, now())`, w.bID, w.user, threadB.ID)
	runB, err := runOnDashboardIn(w.b, q, boardB.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ScopedPool(w.d).Exec(w.b, `UPDATE runs SET input = input || jsonb_build_object('comment_id', $1::uuid) WHERE id = $2`, threadB.ID, runB.ID); err != nil {
		t.Fatal(err)
	}

	if err := db.MigrateDownTo(t.Context(), raw.DB, 37); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"threads": 1, "thread_messages": 1, "thread_mentions": 0, "thread_reads": 0} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table); n != want {
			t.Errorf("%d rows in %s after the way back, want %d", n, table, want)
		}
	}
	if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef('thread_messages_client_idx'::regclass)`); !strings.Contains(got, "(author_kind, author_id, client_id)") || strings.Contains(got, "workspace_id") {
		t.Errorf("thread_messages_client_idx after the way back is %s", got)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_indexes WHERE indexname = 'thread_mentions_message_idx'`); n != 0 {
		t.Errorf("the mention index is left after the way back")
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_indexes WHERE tablename IN ('threads', 'thread_messages') AND (indexname LIKE '%\_ws\_idx' OR indexname LIKE '%\_workspace\_id\_id\_%')`); n != 0 {
		t.Errorf("%d workspace indexes are left after the way back", n)
	}
	for _, problem := range isolationProblemsExcept(t, raw, []string{"access_requests", "activity", "audit_events", "inbox_cursors", "inbox_item_states", "oauth_codes", "oauth_grants", "oauth_requests", "oauth_tokens", "thread_mentions", "thread_messages", "thread_reads", "threads", "user_invites"}) {
		t.Errorf("after the way back: %s", problem)
	}
}

func mentionIn(ctx context.Context, d *db.DB, message pgtype.UUID, name string, user, grant, account pgtype.UUID) error {
	_, err := db.ScopedPool(d).Exec(ctx, `INSERT INTO thread_mentions (message_id, user_id, agent_grant_id, agent_service_account_id, name) VALUES ($1, $2, $3, $4, $5)`, message, user, grant, account, name)
	return err
}
