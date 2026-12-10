package db_test

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestTheRunCutoverReadsEveryRequestBackAsItWas(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, conversationBackfillCases, threadBackfillCases, answerBackfillCases)
	if _, err := open(t, db.Config{URL: raw.URL()}).Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := schemaProblems(t, raw); got != "" {
		t.Fatalf("the cut over fixture has problems:\n%s", got)
	}
	differ := func(column string) string {
		return `SELECT coalesce(string_agg(r.id::text, ',' ORDER BY r.id), '') FROM agent_requests r JOIN run_rows n USING (id) WHERE n.` + column + ` IS DISTINCT FROM r.` + column
	}
	for _, column := range []string{"prompt", "status", "attempts", "comment_id", "thread_message_id", "thread_context", "retries_id", "client_id", "observation_id", "subject_observation_id", "thread_reply_abandoned_at"} {
		t.Run(column, func(t *testing.T) {
			if got := rawScalar[string](t, raw, differ(column)); got != "" {
				t.Errorf("%s reads otherwise for %s", column, got)
			}
		})
	}
	checkBackfill(t, raw, []backfillCheck{
		{"every run outside a saved agent keeps its chat", differ("chat_id") + ` AND NOT r.scope ? 'agent'`, ""},
		{"a session keeps the attempt it belongs to", `SELECT session::text FROM runs WHERE id = '` + canceledRun + `'`, `{"turn": 2, "attempt": 2}`},
		{"a retry is marked in the input", `SELECT (input -> 'retry')::text FROM runs WHERE id = '` + canceledRun + `'`, "true"},
		{"a token names its run", `SELECT count(*)::text FROM run_tokens WHERE run_id IS NULL`, "0"},
	})
}

func TestARunCommitsAtMostOneVersion(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name) VALUES ('https://idp.example', 'ed', 'ed@example.com', 'Ed') RETURNING id::text`)
	dash := rawScalar[string](t, raw, `INSERT INTO dashboards (workspace_id, title, folder_id, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
		VALUES ($1, 'Board', (SELECT id FROM folders WHERE general), 1, 'user', $2, 'Ed', 'direct') RETURNING id::text`, workspace.DefaultID, user)
	run := rawScalar[string](t, raw, `INSERT INTO runs (workspace_id, dashboard_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin)
		VALUES ($1, $2, 'revise', 'apply', 'user', $3, 'Ed', 'person') RETURNING id::text`, workspace.DefaultID, dash, user)
	version := `INSERT INTO dashboard_versions (workspace_id, dashboard_id, version, spec, summary, author_kind, author_id, author_name, run_id) VALUES ($1, $2, $3, '{}', 's', 'user', $4, 'Ed', $5)`
	raw.Exec(t, version, workspace.DefaultID, dash, 1, user, run)
	_, err := raw.SQLDB(t).ExecContext(t.Context(), version, workspace.DefaultID, dash, 2, user, run)
	if err == nil || !strings.Contains(err.Error(), "dashboard_versions_run_id_key") {
		t.Errorf("a second version of one run = %v, want dashboard_versions_run_id_key", err)
	}
}

func TestAGranterKeepsAClosedRequestOnlyWhenPersonStateMarksItDone(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	granter := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name) VALUES ('https://idp.example', 'ann', 'ann@example.com', 'Ann') RETURNING id::text`)
	asker := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name) VALUES ('https://idp.example', 'bob', 'bob@example.com', 'Bob') RETURNING id::text`)
	dash := rawScalar[string](t, raw, `INSERT INTO dashboards (workspace_id, title, folder_id, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
		VALUES ($1, 'Board', (SELECT id FROM folders WHERE general), 1, 'user', $2, 'Ann', 'direct') RETURNING id::text`, workspace.DefaultID, granter)
	request := rawScalar[string](t, raw, `SELECT gen_random_uuid()::text`)
	seq := rawScalar[int64](t, raw, `INSERT INTO activity (workspace_id, type, target_kind, target_id, actor_kind, actor_id, actor_name)
		VALUES ($1, 'access_request.opened', 'access_request', $2, 'user', $3, 'Bob') RETURNING seq`, workspace.DefaultID, request, asker)
	raw.Exec(t, `INSERT INTO access_requests (workspace_id, id, dashboard_id, requester_kind, requester_id, requester_name, granters, activity_seq, created_at)
		VALUES ($1, $2, $3, 'user', $4, 'Bob', ARRAY[$5::uuid], $6, now() - interval '31 days')`, workspace.DefaultID, request, dash, asker, granter, seq)
	reason := func() string {
		return rawScalar[string](t, raw, `SELECT coalesce(inbox_reason(a, $2::uuid, '{}', 'repair'), 'none') FROM activity a WHERE seq = $1`, seq, granter)
	}

	if got := reason(); got != "none" {
		t.Errorf("an expired request nobody marked reads %s, want none", got)
	}
	raw.Exec(t, `INSERT INTO inbox_item_states (workspace_id, user_id, seq, unread, done) VALUES ($1, $2, $3, false, true)`, workspace.DefaultID, granter, seq)
	if got := reason(); got != "none" {
		t.Errorf("a mark left only in inbox_item_states reads %s, want none", got)
	}
	raw.Exec(t, `INSERT INTO person_state (workspace_id, user_id, kind, seq, unread, done) VALUES ($1, $2, 'inbox_item', $3, false, true)`, workspace.DefaultID, granter, seq)
	if got := reason(); got != "access_request" {
		t.Errorf("a request the granter marked done reads %s, want access_request", got)
	}
}
