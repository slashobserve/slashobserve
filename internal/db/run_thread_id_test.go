package db_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const (
	beforeRunThreadID = 83
	runThreadID       = 85
	replyRun          = "a1000000-0000-4000-8000-000000000001"
	replyMessage      = "a1000000-0000-4000-8000-0000000000e1"
)

const runThreadIDCases = `
INSERT INTO messages (id, workspace_id, conversation_id, thread_id, kind, state, author_kind, author_id, author_name, body)
SELECT '` + replyMessage + `', r.workspace_id, r.conversation_id, r.message_id, 'message', 'sent', 'user', r.requested_by_id, r.requested_by_name, 'again'
FROM runs r WHERE r.origin = 'mention' ORDER BY r.created_at, r.id LIMIT 1;
INSERT INTO runs (id, workspace_id, conversation_id, message_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin)
SELECT '` + replyRun + `', r.workspace_id, r.conversation_id, '` + replyMessage + `', 'ask', 'ask', r.requested_by_kind, r.requested_by_id, r.requested_by_name, 'person'
FROM runs r WHERE r.origin = 'mention' ORDER BY r.created_at, r.id LIMIT 1`

func TestTheRunThreadBackfillPutsEveryFixtureRunWhereItsMessageAnswers(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, conversationBackfillCases, threadBackfillCases, answerBackfillCases, savedAgentEdgeCases)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeRunThreadID); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, runThreadIDCases)

	if err := db.MigrateTo(t.Context(), d, runThreadID); err != nil {
		t.Fatal(err)
	}

	place := `SELECT coalesce(string_agg(r.id::text, ',' ORDER BY r.id), '') FROM runs r JOIN messages m ON m.id = r.message_id WHERE `
	checkBackfill(t, raw, []backfillCheck{
		{"a wake or system root is the thread", place + `m.kind IN ('wake', 'system') AND r.thread_id IS DISTINCT FROM m.id`, ""},
		{"there are wake and system roots to check", `SELECT count(*)::text FROM runs r JOIN messages m ON m.id = r.message_id WHERE m.kind IN ('wake', 'system') AND r.thread_id = m.id`, "3"},
		{"a mention on a root is the thread", place + `r.origin = 'mention' AND m.thread_id IS NULL AND r.thread_id IS DISTINCT FROM m.id`, ""},
		{"there are mentions on a root to check", `SELECT count(*)::text FROM runs r JOIN messages m ON m.id = r.message_id WHERE r.origin = 'mention' AND r.thread_id = m.id`, "2"},
		{"a run written in a thread answers in that thread", `SELECT thread_id::text FROM runs WHERE id = '` + replyRun + `'`, rawScalar[string](t, raw, `SELECT thread_id::text FROM messages WHERE id = '`+replyMessage+`'`)},
		{"a chat turn stays inline", place + `m.id = r.id AND r.thread_id IS NOT NULL`, ""},
		{"there are chat turns to check", `SELECT count(*)::text FROM runs r JOIN messages m ON m.id = r.message_id WHERE m.id = r.id AND r.thread_id IS NULL`, "5"},
		{"a run on a message that is no root or reply stays inline", `SELECT count(*)::text FROM runs WHERE thread_id IS NOT NULL`, "6"},
		{"no run answers outside its conversation", `SELECT count(*)::text FROM runs r JOIN messages m ON m.id = r.thread_id WHERE m.conversation_id IS DISTINCT FROM r.conversation_id OR m.thread_id IS NOT NULL`, "0"},
		{"the schema check passes", `SELECT count(*)::text FROM schema_problems()`, "0"},
		{"the schema check keeps the retired rules out", `SELECT (position('no longer open' IN pg_get_functiondef('schema_problems'::regproc)) + position('datasource_access_requests' IN pg_get_functiondef('schema_problems'::regproc)))::text`, "0"},
	})
}

func TestARunThreadIsKeptInItsOwnConversationAndGoesWhenItsRootOrConversationIsDeleted(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, conversationBackfillCases, threadBackfillCases, answerBackfillCases, savedAgentEdgeCases)
	if _, err := open(t, db.Config{URL: raw.URL()}).Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	run := rawScalar[string](t, raw, `SELECT id::text FROM runs WHERE origin = 'mention' ORDER BY created_at, id LIMIT 1`)
	foreign := rawScalar[string](t, raw, `SELECT m.id::text FROM messages m JOIN runs r ON r.id = '`+run+`' WHERE m.conversation_id <> r.conversation_id AND m.thread_id IS NULL ORDER BY m.created_at, m.id LIMIT 1`)

	_, err := raw.SQLDB(t).ExecContext(t.Context(), `UPDATE runs SET thread_id = $2 WHERE id = $1`, run, foreign)
	if sqlState(err) != foreignKeyViolation {
		t.Errorf("a run naming a thread of another conversation = %v, want a foreign key refusal", err)
	}
	_, err = raw.SQLDB(t).ExecContext(t.Context(), `UPDATE runs SET conversation_id = NULL WHERE id = $1`, run)
	if sqlState(err) != checkViolation {
		t.Errorf("a run losing its conversation but keeping its thread = %v, want a check refusal", err)
	}

	root := rawScalar[string](t, raw, `SELECT thread_id::text FROM runs WHERE id = $1`, run)
	raw.Exec(t, `DELETE FROM messages WHERE id = $1`, root)
	if got := rawScalar[string](t, raw, `SELECT concat_ws('|', thread_id IS NULL, conversation_id IS NOT NULL) FROM runs WHERE id = $1`, run); got != "t|t" {
		t.Errorf("a run after its thread root was deleted has thread null and conversation kept = %s", got)
	}

	other := rawScalar[string](t, raw, `SELECT id::text FROM runs WHERE thread_id IS NOT NULL AND id <> $1 ORDER BY created_at, id LIMIT 1`, run)
	conversation := rawScalar[string](t, raw, `SELECT conversation_id::text FROM runs WHERE id = $1`, other)
	_, err = raw.SQLDB(t).ExecContext(t.Context(), `DELETE FROM conversations WHERE id = $1`, conversation)
	if sqlState(err) != checkViolation {
		t.Errorf("deleting a conversation without clearing its run threads = %v, want a check refusal", err)
	}
}

func TestDeletingTheChatsOfADashboardClearsTheThreadsOfTheirRuns(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	ops := folderIn(w.a, t, q, "Ops")
	board := dashboardIn(w.a, t, q, ops.ID, w.user, "Board")
	chat, err := chatIn(w.a, q, w.user, board.ID, pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}
	turn, err := chatTurnIn(w.a, q, chat.ID, w.user, "9a000000-0000-4000-8000-000000000001")
	if err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, `UPDATE runs SET dashboard_id = $2 WHERE id = $1`, turn.ID, board.ID)
	threaded, err := q.InsertRun(w.a, dbsqlc.InsertRunParams{
		ConversationID: chat.ID, MessageID: turn.MessageID, ThreadID: turn.MessageID, DashboardID: board.ID, Kind: "build", Intent: "ask",
		RequestedByKind: "user", RequestedByID: w.user, RequestedByName: "Ada", Origin: "mention", Input: []byte(`{}`),
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := q.DeleteChatsEmptiedByDashboardDelete(w.a, board.ID); err != nil {
		t.Fatalf("deleting the chats the dashboard delete empties = %v", err)
	}
	if got := rawScalar[string](t, raw, `SELECT concat_ws('|', thread_id IS NULL, conversation_id IS NULL) FROM runs WHERE id = $1`, threaded); got != "t|t" {
		t.Errorf("a threaded run of a deleted chat has thread and conversation null = %s", got)
	}
}

func TestTheSchemaCheckNamesARunThreadOnAReply(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, conversationBackfillCases, threadBackfillCases, answerBackfillCases, savedAgentEdgeCases)
	if _, err := open(t, db.Config{URL: raw.URL()}).Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	run := rawScalar[string](t, raw, `SELECT id::text FROM runs WHERE origin = 'mention' ORDER BY created_at, id LIMIT 1`)
	reply := rawScalar[string](t, raw, `SELECT m.id::text FROM messages m JOIN runs r ON r.id = '`+run+`' WHERE m.conversation_id = r.conversation_id AND m.thread_id IS NOT NULL ORDER BY m.created_at, m.id LIMIT 1`)
	raw.Exec(t, `UPDATE runs SET thread_id = $2 WHERE id = $1`, run, reply)
	if got := schemaProblems(t, raw); got == "" {
		t.Error("a run whose thread is a reply passed the schema check")
	}
}
