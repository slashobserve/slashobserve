package db_test

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/opaquetoken"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

type difference struct {
	reason string
	rows   string
}

func TestTheRunCutoverReadsEveryRequestBackAsItWas(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, conversationBackfillCases, threadBackfillCases, answerBackfillCases)
	if err := db.MigrateTo(t.Context(), open(t, db.Config{URL: raw.URL()}), beforeTheDrop(t)); err != nil {
		t.Fatal(err)
	}
	if got := schemaProblems(t, raw); got != "" {
		t.Fatalf("the cut over fixture has problems:\n%s", got)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*) FROM findings WHERE answer_id IS DISTINCT FROM coalesce(agent_request_id, id)`); n != 0 || rawScalar[int](t, raw, `SELECT count(*) FROM findings`) == 0 {
		t.Errorf("%d answers do not take their run's id, or their own, as their answer id", n)
	}
	copies := difference{"the cases copy a request that saved a finding without its finding, and attach a version to a failed one", `r.id::text LIKE 'a0000000-%'`}
	allowed := map[string]difference{
		"chat_id":                {"saved-agent runs left their private chats for the agent's conversation", `r.scope ? 'agent'`},
		"thread_replied_at":      {"the reply's message keeps its own creation time", `abs(extract(epoch FROM n.thread_replied_at - r.thread_replied_at)) < 0.001`},
		"trigger":                {"a saved agent's trigger that woke the run now names its kind, where the old engine stored person", `r.trigger = 'person' AND EXISTS (SELECT 1 FROM agent_trigger_firings f WHERE f.run_id = r.id AND f.trigger_kind = n.trigger)`},
		"result_kind":            copies,
		"committed_kind":         copies,
		"result_version":         copies,
		"committed_version":      copies,
		"committed_dashboard_id": copies,
	}
	shared := strings.Split(rawScalar[string](t, raw, `SELECT string_agg(a.column_name, ',' ORDER BY a.ordinal_position)
		FROM information_schema.columns a
		JOIN information_schema.columns b ON b.table_schema = a.table_schema AND b.table_name = 'run_rows' AND b.column_name = a.column_name
		WHERE a.table_schema = 'public' AND a.table_name = 'agent_requests'`), ",")
	if len(shared) < 50 {
		t.Fatalf("run_rows shares only %d columns with agent_requests: %v", len(shared), shared)
	}
	differ := func(column string) string {
		return `SELECT coalesce(string_agg(r.id::text, ',' ORDER BY r.id), '') FROM agent_requests r JOIN run_rows n USING (id) WHERE n.` + column + `::text IS DISTINCT FROM r.` + column + `::text`
	}
	for _, column := range shared {
		t.Run(column, func(t *testing.T) {
			query, beyond := differ(column), "nothing"
			if except, ok := allowed[column]; ok {
				query, beyond = query+` AND NOT (`+except.rows+`)`, except.reason
			}
			if got := rawScalar[string](t, raw, query); got != "" {
				t.Errorf("%s reads otherwise for %s, beyond what %s explains", column, got, beyond)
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

func TestTakingTheCutoverBackDropsTheTokensOnlyARunNames(t *testing.T) {
	t.Parallel()
	raw := newBeforeTheDrop(t)
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name) VALUES ('https://idp.example', 'ed', 'ed@example.com', 'Ed') RETURNING id::text`)
	run := rawScalar[string](t, raw, `INSERT INTO runs (workspace_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin, state)
		VALUES ($1, 'ask', 'ask', 'user', $2, 'Ed', 'person', 'running') RETURNING id::text`, workspace.DefaultID, user)
	raw.Exec(t, `INSERT INTO run_tokens (workspace_id, token_hash, run_id, attempt, claim_epoch, expires_at) VALUES ($1, $2, $3, 1, 1, now() + interval '1 hour')`, workspace.DefaultID, opaquetoken.Hash("sot_new"), run)

	if err := db.MigrateDownTo(t.Context(), raw.DB, 80); err != nil {
		t.Fatalf("taking the cutover back with a token written the new way: %v", err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM run_tokens`); n != 0 {
		t.Errorf("%d tokens with no request are left", n)
	}
}

func TestASecondRetryOfOneRunStaysARunAndLosesOnlyItsRetryMark(t *testing.T) {
	t.Parallel()
	const secondRetry = "a0000000-0000-4000-8000-000000000004"
	raw := backfilledFixture(t, beforeConversationBackfill, `DROP INDEX agent_requests_successor_key`, conversationBackfillCases, `
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object('id', '`+secondRetry+`', 'created_at', '2025-03-11T10:00:00Z'))).*
FROM agent_requests r WHERE r.id = '`+canceledRun+`'`)
	if err := db.MigrateTo(t.Context(), open(t, db.Config{URL: raw.URL()}), beforeTheDrop(t)); err != nil {
		t.Fatalf("the cutover over two retries of one run: %v", err)
	}
	checkBackfill(t, raw, []backfillCheck{
		{"the first retry keeps its mark", `SELECT coalesce((input -> 'retry')::text, 'none') FROM runs WHERE id = '` + canceledRun + `'`, "true"},
		{"the second loses it", `SELECT coalesce((input -> 'retry')::text, 'none') FROM runs WHERE id = '` + secondRetry + `'`, "none"},
		{"and says why", `SELECT data::text FROM run_events WHERE run_id = '` + secondRetry + `' AND kind = 'note' AND data ? 'retry'`, `{"retry": "another_successor_came_first"}`},
		{"both still name the run they reran", `SELECT count(*)::text FROM runs WHERE rerun_of = '` + fixtureRetriedRun + `'`, "2"},
	})
}
