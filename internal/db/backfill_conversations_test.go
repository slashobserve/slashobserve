package db_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const (
	beforeConversationBackfill = 60
	conversationBackfillFile   = "00061_backfill_conversations_and_runs.sql"
	serviceAccountChat         = "c0000000-0000-4000-8000-000000000001"
	canceledRun                = "a0000000-0000-4000-8000-000000000001"
	buildRun                   = "a0000000-0000-4000-8000-000000000002"
	reviseRun                  = "a0000000-0000-4000-8000-000000000003"
	fixtureAda                 = "e3c85218-b35f-43a4-9e67-ec2baf17d4c4"
	fixtureRetriedRun          = "f0982172-2629-4738-97e6-43f58bb65cb7"
)

const agentRowsTheAgentBackfillAdds = `
INSERT INTO service_accounts (id, name, workspace_id) VALUES ('5a000000-0000-4000-8000-000000000001', 'ci-bot', '00000000-0000-0000-0000-000000000001');
INSERT INTO agents (workspace_id, name, owner_kind, builtin, protocol, cost_cap_usd)
SELECT w.id, 'Observer', 'user', true, 'mcp', 1 FROM workspaces w
WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = w.id AND a.builtin AND a.owner_id IS NULL);
INSERT INTO agents (workspace_id, name, owner_kind, protocol, cost_cap_usd, grant_id)
SELECT g.workspace_id, 'Claude', 'user', 'mcp', 1, g.id FROM oauth_grants g
WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.grant_id = g.id);
INSERT INTO agents (workspace_id, name, owner_kind, protocol, cost_cap_usd, service_account_id)
VALUES ('00000000-0000-0000-0000-000000000001', 'CI bot', 'user', 'mcp', 1, '5a000000-0000-4000-8000-000000000001')`

const conversationBackfillCases = `
INSERT INTO chats (id, owner_kind, owner_id, title, workspace_id, created_at, last_turn_at)
VALUES ('c0000000-0000-4000-8000-000000000001', 'service_account', '5a000000-0000-4000-8000-000000000001', 'Nightly checks', '00000000-0000-0000-0000-000000000001', '2026-12-01T09:00:00Z', '2026-12-01T09:30:00Z');
UPDATE chats SET pinned_at = '2026-12-01T10:00:00Z', archived_at = '2026-12-02T10:00:00Z' WHERE id = '09d66d9c-5bd6-44e4-8485-60be18e1864f';
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object(
    'id', 'a0000000-0000-4000-8000-000000000001', 'state', 'canceled', 'status', 'failed', 'failure_code', 'canceled',
    'cancel_requested_at', '2025-03-10T10:05:00Z', 'canceled_by_kind', 'user', 'canceled_by_id', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'canceled_by_name', 'Ada',
    'check_failures', 2, 'attempts', 2, 'created_at', '2025-03-10T10:00:00Z', 'started_at', '2025-03-10T10:01:00Z', 'finished_at', '2025-03-10T10:06:00Z',
    'steps', '[{"at": "2025-03-10T10:02:00Z", "tool": "query", "status": "ok", "message": "one"}, {"at": "2025-03-10T10:03:00Z", "tool": "query", "status": "error", "message": "two"}]'::jsonb,
    'retries_id', 'f0982172-2629-4738-97e6-43f58bb65cb7', 'pinned_at', '2026-12-03T00:00:00Z', 'archived_at', '2026-12-04T00:00:00Z',
    'context_from', '2025-03-10T08:00:00Z', 'context_to', '2025-03-10T09:00:00Z', 'time_zone', 'Europe/Berlin',
    'scope', '{"agent": {"id": "a515fd75-bedb-4d64-be28-9be0c511ad8d", "name": "Checkout watcher", "trigger_id": "7a000000-0000-4000-8000-000000000001"}}'::jsonb))).*
FROM agent_requests r WHERE r.id = 'f0982172-2629-4738-97e6-43f58bb65cb7';
INSERT INTO run_sessions (agent_request_id, attempt, state, workspace_id) VALUES
    ('a0000000-0000-4000-8000-000000000001', 1, '{"turn": 1}', '00000000-0000-0000-0000-000000000001'),
    ('a0000000-0000-4000-8000-000000000001', 2, '{"turn": 2}', '00000000-0000-0000-0000-000000000001');
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object(
    'id', 'a0000000-0000-4000-8000-000000000002', 'kind', 'build', 'intent', 'ask', 'investigation', false, 'dashboard_id', NULL, 'chat_id', NULL,
    'prompt', 'Build a checkout dashboard', 'state', 'queued', 'status', 'queued', 'result_kind', 'none', 'steps', '[]'::jsonb,
    'started_at', NULL, 'finished_at', NULL, 'run_usage', NULL))).*
FROM agent_requests r WHERE r.id = 'f0982172-2629-4738-97e6-43f58bb65cb7';
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object(
    'id', 'a0000000-0000-4000-8000-000000000003', 'kind', 'build', 'intent', 'apply', 'investigation', false, 'base_version', 1,
    'state', 'failed', 'status', 'failed', 'failure_code', 'model_error', 'result_kind', 'none'))).*
FROM agent_requests r WHERE r.id = 'f0982172-2629-4738-97e6-43f58bb65cb7';
UPDATE dashboard_versions SET agent_request_id = 'a0000000-0000-4000-8000-000000000003' WHERE dashboard_id = '4ca0a321-6a8b-4123-a889-9b901b979994' AND version = 1`

func loadConversationFixture(t *testing.T, raw *dbtest.Database) {
	t.Helper()
	fixture, err := os.ReadFile("dbtest/conversations_fixture.sql")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := raw.SQLDB(t).BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(t.Context(), "SET LOCAL session_replication_role = replica"); err != nil {
		t.Fatal(err)
	}
	for stmt := range strings.SplitSeq(strings.TrimSpace(string(fixture)), ";\n") {
		if _, err := tx.ExecContext(t.Context(), stmt); err != nil {
			t.Fatalf("load the fixture: %v in %.200s", err, stmt)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func backfilledFixture(t *testing.T, before int64, cases ...string) *dbtest.Database {
	t.Helper()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeConversationMigrations); err != nil {
		t.Fatal(err)
	}
	loadConversationFixture(t, raw)
	if err := db.MigrateTo(t.Context(), d, before); err != nil {
		t.Fatal(err)
	}
	for _, sql := range cases {
		raw.Exec(t, sql)
	}
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatalf("migrating the fixture to the head: %v", err)
	}
	return raw
}

func migrationUp(t *testing.T, file string) string {
	t.Helper()
	body, err := fs.ReadFile(os.DirFS("migrations"), file)
	if err != nil {
		t.Fatal(err)
	}
	up, _, found := strings.Cut(string(body), "-- +goose Down")
	if !found {
		t.Fatalf("%s has no Down section", file)
	}
	return up
}

type backfillCheck struct {
	name, sql, want string
}

func checkBackfill(t *testing.T, raw *dbtest.Database, checks []backfillCheck) {
	t.Helper()
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			if got := rawScalar[string](t, raw, c.sql); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

func tableDigests(t *testing.T, raw *dbtest.Database, tables ...string) map[string]string {
	t.Helper()
	digests := map[string]string{}
	for _, table := range tables {
		digests[table] = rawScalar[string](t, raw, `SELECT coalesce(md5(string_agg(t::text, ',' ORDER BY t::text)), '') FROM `+table+` t`)
	}
	return digests
}

func assertRunningAgainChangesNothing(t *testing.T, raw *dbtest.Database, file string, tables ...string) {
	t.Helper()
	before := tableDigests(t, raw, tables...)
	raw.Exec(t, migrationUp(t, file))
	for table, digest := range tableDigests(t, raw, tables...) {
		if digest != before[table] {
			t.Errorf("running %s again changed %s", file, table)
		}
	}
}

const (
	observerID   = `(SELECT id FROM agents WHERE builtin AND owner_id IS NULL)`
	grantAgentID = `(SELECT id FROM agents WHERE grant_id = 'ed309087-38c1-4554-81c6-3dda66ee0a37')`
	ciBotAgentID = `(SELECT id FROM agents WHERE service_account_id = '5a000000-0000-4000-8000-000000000001')`
	savedAgentID = `'a515fd75-bedb-4d64-be28-9be0c511ad8d'::uuid`
)

func TestEveryChatBecomesAPrivateConversationAndEveryRequestARun(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, agentRowsTheAgentBackfillAdds, conversationBackfillCases)
	checkBackfill(t, raw, []backfillCheck{
		{"every chat is a private conversation with its id", `SELECT count(*) FILTER (WHERE v.id IS NULL OR v.visibility <> 'private') || '/' || count(*) FROM chats c LEFT JOIN conversations v USING (id)`, "0/4"},
		{"the subject follows the chat's dashboard or observation", `SELECT string_agg(subject_kind, ',' ORDER BY id) FROM conversations WHERE visibility = 'private'`, "observation,home,observation,dashboard"},
		{"title, scope, subject and times are copied", `SELECT bool_and(v.title IS NOT DISTINCT FROM c.title AND v.scope IS NOT DISTINCT FROM c.scope AND v.created_at = c.created_at
			AND v.last_message_at = c.last_turn_at AND v.dashboard_id IS NOT DISTINCT FROM c.dashboard_id AND v.observation_id IS NOT DISTINCT FROM c.observation_id)::text
			FROM chats c JOIN conversations v USING (id)`, "true"},
		{"a person's chat is owned by the person", `SELECT owner_kind || '/' || (owner_id = '` + fixtureAda + `')::text FROM conversations WHERE id = 'eef1842d-12ca-41d9-b087-4c1d55c2b7e9'`, "person/true"},
		{"a service account's chat is owned by its agent row", `SELECT owner_kind || '/' || (owner_id = ` + ciBotAgentID + `)::text FROM conversations WHERE id = '` + serviceAccountChat + `'`, "agent/true"},
		{"Observer answers in every conversation", `SELECT count(*) FILTER (WHERE responder_id = ` + observerID + `)::text FROM conversations WHERE visibility = 'private'`, "4"},
		{"a chat's pin and archive are the owner's person state", `SELECT string_agg(p.kind, ',' ORDER BY p.kind) FROM person_state p JOIN chats c ON c.id = p.target_id
			WHERE p.target_kind = 'conversation' AND p.user_id = c.owner_id AND p.workspace_id = c.workspace_id
			AND ((p.kind = 'pin' AND p.pinned_at = c.pinned_at) OR (p.kind = 'archive' AND p.archived_at = c.archived_at))`, "archive,pin"},

		{"every agent request is a run with its id", `SELECT count(*) FILTER (WHERE n.id IS NULL) || '/' || count(*) FROM agent_requests r LEFT JOIN runs n USING (id)`, "0/9"},
		{"the kind follows the request's kind, investigation and dashboard", `SELECT string_agg(kind, ',' ORDER BY id) FROM runs`, "investigate,ask,ask,build,revise,ask,investigate,ask,ask"},
		{"the origin follows the trigger and a saved agent's trigger", `SELECT string_agg(origin, ',' ORDER BY id) FROM runs`, "person,mention,agent,person,person,mention,person,person,person"},
		{"the agent is the saved agent, the grant's agent or Observer", `SELECT string_agg(CASE agent_id WHEN ` + observerID + ` THEN 'observer' WHEN ` + grantAgentID + ` THEN 'grant' WHEN ` + savedAgentID + ` THEN 'saved' ELSE coalesce(agent_id::text, 'none') END, ',' ORDER BY id) FROM runs`,
			"saved,grant,saved,observer,observer,observer,saved,observer,observer"},
		{"the columns a run keeps are copied", `SELECT bool_and((r.chat_id IS NULL OR r.scope ? 'agent' OR n.conversation_id = r.chat_id) AND n.intent = r.intent AND n.title IS NOT DISTINCT FROM r.title
			AND n.requested_by_kind = r.requested_by_kind AND n.requested_by_id = r.requested_by_id AND n.requested_by_name = r.requested_by_name
			AND n.state = r.state AND n.failure_code IS NOT DISTINCT FROM r.failure_code AND n.dashboard_id IS NOT DISTINCT FROM r.dashboard_id
			AND n.continues_id IS NOT DISTINCT FROM r.continues_id AND n.read_restricted = r.read_restricted AND n.model IS NOT DISTINCT FROM r.model
			AND n.effort IS NOT DISTINCT FROM r.effort AND n.attempt = r.attempts AND n.claim_epoch = r.claim_epoch AND n.lease_until IS NOT DISTINCT FROM r.lease_until
			AND n.started_at IS NOT DISTINCT FROM r.started_at AND n.cancel_requested_at IS NOT DISTINCT FROM r.cancel_requested_at
			AND n.conclude_requested_at IS NOT DISTINCT FROM r.conclude_requested_at AND n.error IS NOT DISTINCT FROM r.error
			AND n.usage IS NOT DISTINCT FROM r.run_usage AND n.created_at = r.created_at AND n.finished_at IS NOT DISTINCT FROM r.finished_at)::text
			FROM agent_requests r JOIN runs n USING (id)`, "true"},
		{"scope, window, time zone and origin go to the input", `SELECT (n.input->'scope' = r.scope AND (n.input #>> '{window,from}')::timestamptz = r.context_from
			AND (n.input #>> '{window,to}')::timestamptz = r.context_to AND n.input->>'time_zone' = r.time_zone AND n.input->>'origin' = r.origin AND NOT n.input ? 'prompt')::text
			FROM agent_requests r JOIN runs n USING (id) WHERE n.id = '` + canceledRun + `'`, "true"},
		{"only a run with no chat or thread keeps its prompt in the input", `SELECT string_agg(id || '=' || (input->>'prompt'), ',') FROM runs WHERE input ? 'prompt'`, buildRun + "=Build a checkout dashboard"},
		{"the session is the latest attempt's", `SELECT session::text FROM runs WHERE id = '` + canceledRun + `'`, `{"turn": 2}`},
		{"steps, check failures and the cancel become events in time order", `SELECT string_agg(seq || ':' || kind || ':' || coalesce(tool, '') || ':' || coalesce(status, '') || ':' || data::text, ' | ' ORDER BY seq) FROM run_events WHERE run_id = '` + canceledRun + `'`,
			`1:step:query:ok:{"message": "one"} | 2:step:query:error:{"message": "two"} | 3:state:::{"by": {"id": "` + fixtureAda + `", "kind": "user", "name": "Ada"}, "state": "canceling"} | 4:note:::{"check_failures": 2}`},
		{"an event lands in the partition of its month", `SELECT string_agg(DISTINCT tableoid::regclass::text, ',') FROM run_events WHERE run_id = '` + canceledRun + `'`, "run_events_202503"},
		{"the event counter is the last event's seq", `SELECT bool_and(n.last_event_seq = (SELECT count(*) FROM run_events e WHERE e.run_id = n.id)
			AND n.last_event_seq = coalesce((SELECT max(e.seq) FROM run_events e WHERE e.run_id = n.id), 0))::text FROM runs n`, "true"},
		{"a retry reruns the run it retries", `SELECT rerun_of::text FROM runs WHERE id = '` + canceledRun + `'`, fixtureRetriedRun},
		{"a run's pin and archive are the requester's person state", `SELECT string_agg(kind, ',' ORDER BY kind) FROM person_state WHERE target_kind = 'run' AND target_id = '` + canceledRun + `' AND user_id = '` + fixtureAda + `'`, "archive,pin"},
		{"run tokens name their run", `SELECT bool_and(run_id = agent_request_id)::text FROM run_tokens`, "true"},
		{"a version made by a run names it", `SELECT run_id::text FROM dashboard_versions WHERE agent_request_id = '` + reviseRun + `'`, reviseRun},
	})
	assertRunningAgainChangesNothing(t, raw, conversationBackfillFile, "conversations", "runs", "run_events", "person_state", "run_tokens", "dashboard_versions")
}

const upgradeEdgeCases = `
INSERT INTO chats (id, owner_kind, owner_id, title, workspace_id, pinned_at, archived_at)
VALUES ('d0000000-0000-4000-8000-000000000001', 'user', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'Pinned chat', '00000000-0000-0000-0000-000000000001', '2026-12-01T10:00:00Z', '2026-12-01T11:00:00Z');
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object(
    'id', 'd0000000-0000-4000-8000-000000000001', 'chat_id', 'd0000000-0000-4000-8000-000000000001', 'requested_by_kind', 'user',
    'requested_by_id', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'retries_id', NULL, 'continues_id', NULL, 'client_id', NULL,
    'pinned_at', '2026-12-05T00:00:00Z', 'archived_at', '2026-12-06T00:00:00Z'))).*
FROM agent_requests r WHERE r.id = 'f0982172-2629-4738-97e6-43f58bb65cb7';
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object(
    'id', s.id, 'created_at', s.created_at, 'kind', 'build', 'intent', 'suggest', 'investigation', false, 'dashboard_id', '4ca0a321-6a8b-4123-a889-9b901b979994',
    'panel_id', 'p1', 'base_version', 1, 'comment_id', NULL, 'result_version', NULL, 'chat_id', NULL, 'retries_id', NULL, 'continues_id', NULL, 'client_id', NULL,
    'state', 'running', 'status', 'running', 'result_kind', 'none', 'context_from', NULL, 'context_to', NULL, 'draft', NULL, 'suggestion', NULL, 'finished_at', NULL,
    'pinned_at', NULL, 'archived_at', NULL))).*
FROM agent_requests r, (VALUES ('d1000000-0000-4000-8000-000000000001', '2026-12-09T10:00:00Z'), ('d1000000-0000-4000-8000-000000000002', '2026-12-09T11:00:00Z')) s(id, created_at)
WHERE r.id = 'f0982172-2629-4738-97e6-43f58bb65cb7';
INSERT INTO chats (id, owner_kind, owner_id, title, workspace_id)
VALUES ('d2000000-0000-4000-8000-000000000001', 'service_account', '5a000000-0000-4000-8000-000000000099', 'Gone bot', '00000000-0000-0000-0000-000000000001');
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object(
    'id', 'd2000000-0000-4000-8000-000000000002', 'chat_id', 'd2000000-0000-4000-8000-000000000001', 'prompt', 'Check the nightly jobs',
    'retries_id', NULL, 'continues_id', NULL, 'client_id', NULL, 'pinned_at', NULL, 'archived_at', NULL))).*
FROM agent_requests r WHERE r.id = 'f0982172-2629-4738-97e6-43f58bb65cb7'`

func TestTheConversationBackfillSettlesWhatTheNewKeysRefuse(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, agentRowsTheAgentBackfillAdds, upgradeEdgeCases)
	checkBackfill(t, raw, []backfillCheck{
		{"the person state key names the target kind", `SELECT indexdef FROM pg_indexes WHERE indexname = 'person_state_target_key'`,
			"CREATE UNIQUE INDEX person_state_target_key ON public.person_state USING btree (workspace_id, user_id, kind, target_kind, target_id)"},
		{"a chat and its first run keep their own pin and archive", `SELECT string_agg(target_kind || ':' || kind, ',' ORDER BY target_kind, kind) FROM person_state WHERE target_id = 'd0000000-0000-4000-8000-000000000001'`,
			"conversation:archive,conversation:pin,run:archive,run:pin"},
		{"only the newest running change to a dashboard keeps running", `SELECT string_agg(id || ':' || state || ':' || coalesce(failure_code, '') || ':' || (finished_at IS NOT NULL)::text, ',' ORDER BY id) FROM runs WHERE id::text LIKE 'd1000000%'`,
			"d1000000-0000-4000-8000-000000000001:failed:interrupted_by_upgrade:true,d1000000-0000-4000-8000-000000000002:running::false"},
		{"a chat of a service account that no longer exists is left out and its run keeps the prompt", `SELECT (SELECT count(*) FROM conversations WHERE id = 'd2000000-0000-4000-8000-000000000001') || '/' || coalesce(conversation_id::text, 'none') || '/' || coalesce(input->>'prompt', '') FROM runs WHERE id = 'd2000000-0000-4000-8000-000000000002'`,
			"0/none/Check the nightly jobs"},
	})
	assertRunningAgainChangesNothing(t, raw, conversationBackfillFile, "conversations", "runs", "run_events", "person_state")
}
