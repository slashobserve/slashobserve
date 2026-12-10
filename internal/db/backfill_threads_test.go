package db_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"
)

const (
	threadBackfillFile  = "00069_backfill_chat_turns_and_threads.sql"
	threadBackfillCases = `
UPDATE threads SET status = 'resolved', resolved_at = '2026-12-09T23:00:00Z', resolved_by_kind = 'user', resolved_by_id = 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', resolved_by_name = 'Ada',
    resolved_origin = 'web', resolved_by_version = 1, resolved_run_id = 'b0161a08-7d31-418b-889e-36bd2e0d8d55' WHERE id = 'e2f57687-b3be-443d-a5b6-a0caea87ca4b';
INSERT INTO annotations (id, workspace_id, dashboard_id, time_from, text) VALUES
    ('a1100000-0000-4000-8000-000000000001', '00000000-0000-0000-0000-000000000001', '4ca0a321-6a8b-4123-a889-9b901b979994', '2026-12-09T20:00:00Z', 'Deploy'),
    ('a1100000-0000-4000-8000-000000000002', '00000000-0000-0000-0000-000000000001', NULL, '2026-12-09T20:00:00Z', 'Region failover');
INSERT INTO threads (id, workspace_id, annotation_id, finding_id, created_at, updated_at) VALUES
    ('7d000000-0000-4000-8000-000000000001', '00000000-0000-0000-0000-000000000001', 'a1100000-0000-4000-8000-000000000001', NULL, '2026-12-09T21:00:00Z', '2026-12-09T21:00:00Z'),
    ('7d000000-0000-4000-8000-000000000002', '00000000-0000-0000-0000-000000000001', 'a1100000-0000-4000-8000-000000000002', NULL, '2026-12-09T21:00:00Z', '2026-12-09T21:00:00Z'),
    ('7d000000-0000-4000-8000-000000000003', '00000000-0000-0000-0000-000000000001', NULL, '657b7c35-e6c9-43a3-8c59-98f41b1bb238', '2026-12-09T21:00:00Z', '2026-12-09T21:05:00Z');
INSERT INTO thread_messages (id, workspace_id, thread_id, body, author_kind, author_id, author_name, origin, created_at, updated_at) VALUES
    ('7d000000-0000-4000-8000-000000000001', '00000000-0000-0000-0000-000000000001', '7d000000-0000-4000-8000-000000000001', 'Was this the cause?', 'user', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'Ada', 'web', '2026-12-09T21:00:00Z', '2026-12-09T21:00:00Z'),
    ('7d000000-0000-4000-8000-000000000002', '00000000-0000-0000-0000-000000000001', '7d000000-0000-4000-8000-000000000002', 'Which regions?', 'user', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'Ada', 'web', '2026-12-09T21:00:00Z', '2026-12-09T21:00:00Z'),
    ('7d000000-0000-4000-8000-000000000003', '00000000-0000-0000-0000-000000000001', '7d000000-0000-4000-8000-000000000003', 'Is this answer still right?', 'user', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'Ada', 'web', '2026-12-09T21:00:00Z', '2026-12-09T21:00:00Z'),
    ('7e000000-0000-4000-8000-000000000003', '00000000-0000-0000-0000-000000000001', '7d000000-0000-4000-8000-000000000003', 'Yes.', 'user', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'Ada', 'web', '2026-12-09T21:05:00Z', '2026-12-09T21:05:00Z');
INSERT INTO chat_queued_turns (chat_id, prompt, kind, client_id, requested_by_name, origin, workspace_id, created_at, updated_at, due_at) VALUES
    ('eef1842d-12ca-41d9-b087-4c1d55c2b7e9', 'And in eu-west?', 'investigate', '9c000000-0000-4000-8000-000000000001', 'Ada', 'web', '00000000-0000-0000-0000-000000000001', '2026-12-09T22:10:00Z', '2026-12-09T22:10:00Z', '2026-12-09T22:11:00Z');
UPDATE agent_requests SET comment_id = 'e2f57687-b3be-443d-a5b6-a0caea87ca4b', chat_id = NULL WHERE id = 'a0000000-0000-4000-8000-000000000003';
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object(
    'id', 'a0000000-0000-4000-8000-000000000004', 'investigation', true, 'prompt', 'Investigate the checkout errors'))).*
FROM agent_requests r WHERE r.id = 'f0982172-2629-4738-97e6-43f58bb65cb7';
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object(
    'id', 'a0000000-0000-4000-8000-000000000006', 'thread_message_id', '7e000000-0000-4000-8000-000000000003', 'prompt', 'Share this in the thread',
    'client_id', NULL, 'retries_id', NULL, 'continues_id', NULL, 'pinned_at', NULL, 'archived_at', NULL))).*
FROM agent_requests r WHERE r.id = 'f0982172-2629-4738-97e6-43f58bb65cb7';
INSERT INTO thread_reads (user_id, thread_id, read_at, workspace_id) VALUES ('495d5279-a4d0-4baa-abaa-b42f15e89e91', '633da596-86b7-4b2a-8b84-eefff4cf4a92', '2026-12-09T22:30:00Z', '00000000-0000-0000-0000-000000000001')`
)

func TestEveryTurnThreadAndQueuedTurnBecomesAMessage(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, conversationBackfillCases, threadBackfillCases)
	checkBackfill(t, raw, []backfillCheck{
		{"every thread message is a message with its id and body", `SELECT count(*) FILTER (WHERE m.id IS NULL OR m.body <> t.body) || '/' || count(*) FROM thread_messages t LEFT JOIN messages m USING (id)`, "0/12"},
		{"each subject with threads has one shared conversation", `SELECT string_agg(subject_kind, ',' ORDER BY subject_kind) FROM conversations WHERE visibility = 'shared' AND subject_kind <> 'agent'`, "dashboard,home,observation,observation,proposal"},
		{"an annotation thread is anchored in its dashboard's conversation", `SELECT c.subject_kind || '/' || c.dashboard_id || '/' || (m.refs #>> '{anchor,annotation_id}') FROM messages m JOIN conversations c ON c.id = m.conversation_id WHERE m.id = '7d000000-0000-4000-8000-000000000001'`, "dashboard/4ca0a321-6a8b-4123-a889-9b901b979994/a1100000-0000-4000-8000-000000000001"},
		{"a thread on an annotation with no dashboard is in the shared home conversation", `SELECT c.subject_kind || '/' || c.visibility || '/' || (m.refs #>> '{anchor,annotation_id}') FROM messages m JOIN conversations c ON c.id = m.conversation_id WHERE m.id = '7d000000-0000-4000-8000-000000000002'`, "home/shared/a1100000-0000-4000-8000-000000000002"},
		{"a finding thread is anchored on the answer in the finding's observation", `SELECT c.observation_id || '/' || (m.refs #>> '{anchor,kind}') || '/' || (m.refs #>> '{anchor,run_id}') FROM messages m JOIN conversations c ON c.id = m.conversation_id WHERE m.id = '7d000000-0000-4000-8000-000000000003'`, "041f7b9e-938e-4449-bf9e-f6461a346ba6/answer/e4659762-4915-41e1-ab02-3abda9a838d8"},
		{"a thread's other messages reply to its first", `SELECT string_agg(id || '>' || thread_id, ',' ORDER BY id) FROM messages WHERE thread_id IN ('e2f57687-b3be-443d-a5b6-a0caea87ca4b', '7d000000-0000-4000-8000-000000000003')`, "7e000000-0000-4000-8000-000000000003>7d000000-0000-4000-8000-000000000003,d81d9f69-dc4f-4fc5-a25e-6849e6c714df>e2f57687-b3be-443d-a5b6-a0caea87ca4b"},
		{"a reply stays in its root's conversation", `SELECT bool_and(r.conversation_id = t.conversation_id)::text FROM messages r JOIN messages t ON t.id = r.thread_id`, "true"},
		{"an observation's page thread is its conversation's top level", `SELECT count(*) FILTER (WHERE thread_id IS NULL) || '/' || count(*) FROM messages WHERE id IN ('b8426432-b895-49a1-9d6a-1ea5512f5c14', '48479e31-131a-4f02-a7bc-d4db714cc339')`, "2/2"},
		{"a root keeps the thread's resolution, version anchor and last reply", `SELECT (m.resolved_at = t.resolved_at AND m.resolved_by_kind = t.resolved_by_kind AND m.resolved_by_id = t.resolved_by_id AND m.resolved_by_name = t.resolved_by_name
    AND m.resolved_by_version = t.resolved_by_version AND m.resolved_run_id = t.resolved_run_id AND m.dashboard_id = t.dashboard_id AND m.dashboard_version = t.dashboard_version
    AND m.last_reply_at = t.updated_at AND m.refs #>> '{anchor,panel_id}' = t.panel_id)::text FROM messages m JOIN threads t ON t.id = m.id WHERE t.id = 'e2f57687-b3be-443d-a5b6-a0caea87ca4b'`, "true"},
		{"a root keeps the thread's following agent", `SELECT string_agg(CASE agent_id WHEN ` + observerID + ` THEN 'observer' WHEN ` + grantAgentID + ` THEN 'grant' ELSE coalesce(agent_id::text, 'none') END, ',' ORDER BY id) FROM messages WHERE id IN ('11d1b6b9-e0ea-468e-8eb3-4f7b41f750aa', '633da596-86b7-4b2a-8b84-eefff4cf4a92', 'e2f57687-b3be-443d-a5b6-a0caea87ca4b')`, "observer,grant,none"},
		{"mentions name the agent row they mention", `SELECT string_agg((refs->'mentions' = jsonb_build_array(jsonb_build_object('kind', 'agent', 'id', CASE id WHEN '11d1b6b9-e0ea-468e-8eb3-4f7b41f750aa' THEN ` + observerID + ` ELSE ` + grantAgentID + ` END, 'name', CASE id WHEN '11d1b6b9-e0ea-468e-8eb3-4f7b41f750aa' THEN 'observe' ELSE 'Cursor' END)))::text, ',' ORDER BY id) FROM messages WHERE id IN ('11d1b6b9-e0ea-468e-8eb3-4f7b41f750aa', '633da596-86b7-4b2a-8b84-eefff4cf4a92')`, "true,true"},
		{"a message about a block names it", `SELECT refs #>> '{anchor,block_id}' FROM messages WHERE id = '48479e31-131a-4f02-a7bc-d4db714cc339'`, "556ec434-e481-4dd5-94c8-0cce339bc743"},
		{"a run's reply in a thread is a run message", `SELECT kind || '/' || run_id FROM messages WHERE id = '380a2a6d-c388-4566-a7ad-ea0395dddc0d'`, "run/b0161a08-7d31-418b-889e-36bd2e0d8d55"},
		{"a mention or comment run starts from its thread message", `SELECT string_agg(id || '=' || coalesce(message_id::text, '-'), ',' ORDER BY id) FROM runs WHERE id IN ('9613729f-0b77-4eca-81b7-3863335b1139', 'a0000000-0000-4000-8000-000000000003', 'b0161a08-7d31-418b-889e-36bd2e0d8d55')`, "9613729f-0b77-4eca-81b7-3863335b1139=633da596-86b7-4b2a-8b84-eefff4cf4a92,a0000000-0000-4000-8000-000000000003=e2f57687-b3be-443d-a5b6-a0caea87ca4b,b0161a08-7d31-418b-889e-36bd2e0d8d55=11d1b6b9-e0ea-468e-8eb3-4f7b41f750aa"},
		{"a run answers in its message's conversation", `SELECT bool_and(n.conversation_id = m.conversation_id)::text FROM runs n JOIN messages m ON m.id = n.message_id`, "true"},
		{"every old thread id maps to its root or, for a page thread, its conversation", `SELECT count(*) FILTER (WHERE mp.thread_id IS NULL) || '/' || count(*) || '/' || string_agg(CASE WHEN mp.message_id IS NULL THEN t.id::text END, ',') FROM threads t LEFT JOIN thread_id_map mp ON mp.thread_id = t.id`, "0/8/b8426432-b895-49a1-9d6a-1ea5512f5c14"},
		{"every chat turn not woken by a saved agent is a message by its requester with its prompt", `SELECT count(*) FILTER (WHERE m.id IS NULL OR m.body <> r.prompt OR m.author_kind <> r.requested_by_kind OR m.author_id <> r.requested_by_id OR m.created_at <> r.created_at
    OR m.thread_id IS NOT NULL OR m.kind <> 'message' OR m.conversation_id <> r.chat_id) || '/' || count(*) FROM agent_requests r JOIN runs n USING (id) LEFT JOIN messages m ON m.id = n.message_id WHERE r.chat_id IS NOT NULL AND r.scope IS NULL`, "0/4"},
		{"a turn other than an ask answers in a thread under its message", `SELECT string_agg(n.id::text, ',' ORDER BY n.id) FROM runs n JOIN messages m ON m.run_id = n.id AND m.kind = 'run' AND m.thread_id = n.message_id AND m.conversation_id = n.conversation_id
			JOIN conversations c ON c.id = n.conversation_id AND c.subject_kind <> 'agent'`, "a0000000-0000-4000-8000-000000000004,b0161a08-7d31-418b-889e-36bd2e0d8d55"},
		{"a queued turn is a queued message by the chat's owner", `SELECT m.state || '/' || m.body || '/' || (m.refs->>'run_kind') || '/' || m.author_id || '/' || (m.due_at = q.due_at AND m.client_id = q.client_id::text AND m.conversation_id = q.chat_id)::text
    FROM messages m JOIN chat_queued_turns q ON q.client_id::text = m.client_id WHERE m.state = 'queued'`, "queued/And in eu-west?/investigate/e3c85218-b35f-43a4-9e67-ec2baf17d4c4/true"},
		{"thread reads are reads of the root or the page thread's conversation", `SELECT string_agg(r.thread_id || '=' || p.target_kind, ',' ORDER BY r.thread_id) FROM thread_reads r JOIN thread_id_map mp ON mp.thread_id = r.thread_id
    JOIN person_state p ON p.workspace_id = r.workspace_id AND p.user_id = r.user_id AND p.kind = 'read' AND p.target_id = coalesce(mp.message_id, mp.conversation_id) AND p.read_at = r.read_at`, "633da596-86b7-4b2a-8b84-eefff4cf4a92=message,b8426432-b895-49a1-9d6a-1ea5512f5c14=conversation,e2f57687-b3be-443d-a5b6-a0caea87ca4b=message"},
		{"a chat run shared into a thread keeps its chat and its turn message", `SELECT (n.conversation_id = r.chat_id AND n.message_id = n.id)::text || '/' || m.body FROM runs n JOIN agent_requests r USING (id) JOIN messages m ON m.id = n.message_id WHERE n.id = 'a0000000-0000-4000-8000-000000000006'`, "true/Share this in the thread"},
		{"every message on an annotation or answer thread sits under a root anchored to that object", `SELECT count(*) FILTER (WHERE root.id IS NULL
			OR (t.annotation_id IS NOT NULL AND root.refs #>> '{anchor,annotation_id}' IS DISTINCT FROM t.annotation_id::text)
			OR (t.finding_id IS NOT NULL AND root.refs #>> '{anchor,finding_id}' IS DISTINCT FROM t.finding_id::text)
			OR EXISTS (SELECT 1 FROM thread_messages tm JOIN messages m ON m.id = tm.id WHERE tm.thread_id = t.id AND m.id <> root.id AND m.thread_id IS DISTINCT FROM root.id)) || '/' || count(*)
			FROM threads t LEFT JOIN thread_id_map mp ON mp.thread_id = t.id LEFT JOIN messages root ON root.id = mp.message_id
			WHERE t.annotation_id IS NOT NULL OR t.finding_id IS NOT NULL`, "0/3"},
	})
	assertRunningAgainChangesNothing(t, raw, threadBackfillFile, "conversations", "messages", "runs", "person_state", "thread_id_map")
	raw.Exec(t, migrationDown(t, threadBackfillFile))
	checkBackfill(t, raw, []backfillCheck{
		{"going down puts every run back in its chat with no message", `SELECT count(*) FILTER (WHERE n.message_id IS NOT NULL
			OR n.conversation_id IS DISTINCT FROM (SELECT v.id FROM conversations v WHERE v.id = r.chat_id)) || '/' || count(*) FROM runs n JOIN agent_requests r USING (id)`, "0/11"},
	})
}

func migrationDown(t *testing.T, file string) string {
	t.Helper()
	body, err := fs.ReadFile(os.DirFS("migrations"), file)
	if err != nil {
		t.Fatal(err)
	}
	_, down, found := strings.Cut(string(body), "-- +goose Down")
	if !found {
		t.Fatalf("%s has no Down section", file)
	}
	return down
}
