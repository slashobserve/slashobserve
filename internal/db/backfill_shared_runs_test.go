package db_test

import "testing"

const (
	sharedRunRepliesFile   = "00071_copy_shared_run_replies_as_messages.sql"
	sharedRunWithAnswer    = "d3000000-0000-4000-8000-000000000001"
	sharedRunWithoutAnswer = "d3000000-0000-4000-8000-000000000002"
	pageThreadMentionRun   = "d4000000-0000-4000-8000-000000000001"
	sharedRunCases         = `
INSERT INTO threads (id, workspace_id, observation_id, created_at, updated_at) VALUES
    ('7f000000-0000-4000-8000-000000000010', '00000000-0000-0000-0000-000000000001', '041f7b9e-938e-4449-bf9e-f6461a346ba6', '2026-12-09T21:00:00Z', '2026-12-09T21:30:00Z');
INSERT INTO thread_messages (id, workspace_id, thread_id, body, author_kind, author_id, author_name, origin, created_at, updated_at) VALUES
    ('7f000000-0000-4000-8000-000000000001', '00000000-0000-0000-0000-000000000001', '7f000000-0000-4000-8000-000000000010', 'Why did checkout slow down?', 'user', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'Ada', 'web', '2026-12-09T21:00:00Z', '2026-12-09T21:00:00Z'),
    ('7f000000-0000-4000-8000-000000000003', '00000000-0000-0000-0000-000000000001', '7f000000-0000-4000-8000-000000000010', 'Which service was slow?', 'user', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'Ada', 'web', '2026-12-09T21:20:00Z', '2026-12-09T21:20:00Z');
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object(
    'id', s.id, 'chat_id', 'eef1842d-12ca-41d9-b087-4c1d55c2b7e9', 'kind', 'investigate', 'intent', 'ask', 'investigation', true,
    'state', 'succeeded', 'status', 'succeeded', 'failure_code', NULL, 'prompt', s.prompt, 'thread_message_id', s.shared_as,
    'comment_id', NULL, 'retries_id', NULL, 'continues_id', NULL, 'client_id', NULL, 'pinned_at', NULL, 'archived_at', NULL, 'scope', NULL))).*
FROM agent_requests r, (VALUES ('d3000000-0000-4000-8000-000000000001', 'Why did checkout slow down?', '7f000000-0000-4000-8000-000000000001'),
    ('d3000000-0000-4000-8000-000000000002', 'Which service was slow?', '7f000000-0000-4000-8000-000000000003')) s(id, prompt, shared_as)
WHERE r.id = 'f0982172-2629-4738-97e6-43f58bb65cb7';
INSERT INTO findings SELECT (jsonb_populate_record(f, jsonb_build_object('id', 'f3000000-0000-4000-8000-000000000001', 'agent_request_id', 'd3000000-0000-4000-8000-000000000001', 'kept_at', NULL))).*
FROM findings f WHERE f.id = '657b7c35-e6c9-43a3-8c59-98f41b1bb238';
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object(
    'id', 'd4000000-0000-4000-8000-000000000001', 'chat_id', NULL, 'kind', 'investigate', 'intent', 'ask', 'investigation', false,
    'state', 'succeeded', 'status', 'succeeded', 'failure_code', NULL, 'prompt', 'What happened here?', 'thread_message_id', '48479e31-131a-4f02-a7bc-d4db714cc339',
    'observation_id', (SELECT observation_id FROM threads WHERE id = 'b8426432-b895-49a1-9d6a-1ea5512f5c14'),
    'comment_id', NULL, 'retries_id', NULL, 'continues_id', NULL, 'client_id', NULL, 'pinned_at', NULL, 'archived_at', NULL, 'scope', NULL))).*
FROM agent_requests r WHERE r.id = 'f0982172-2629-4738-97e6-43f58bb65cb7';
INSERT INTO thread_messages SELECT (jsonb_populate_record(m, jsonb_build_object(
    'id', s.id, 'thread_id', s.thread_id, 'run_id', s.run_id, 'reply_to_id', NULL, 'observation_block_id', NULL, 'client_id', NULL,
    'body', s.body, 'created_at', s.at, 'updated_at', s.at))).*
FROM thread_messages m, (VALUES
    ('7f000000-0000-4000-8000-000000000002', '7f000000-0000-4000-8000-000000000010', 'd3000000-0000-4000-8000-000000000001', 'A slow payment call.', '2026-12-09T21:10:00Z'),
    ('7f000000-0000-4000-8000-000000000004', '7f000000-0000-4000-8000-000000000010', 'd3000000-0000-4000-8000-000000000002', 'The run ended.', '2026-12-09T21:30:00Z'),
    ('7f100000-0000-4000-8000-000000000002', 'b8426432-b895-49a1-9d6a-1ea5512f5c14', 'd4000000-0000-4000-8000-000000000001', 'Answered.', '2026-12-09T21:10:00Z')) s(id, thread_id, run_id, body, at)
WHERE m.id = (SELECT x.id FROM thread_messages x WHERE x.run_id IS NOT NULL ORDER BY x.id LIMIT 1)`
)

func TestAChatRunSharedIntoAThreadHasOneRunMessageInItsChat(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, conversationBackfillCases, threadBackfillCases, answerBackfillCases, sharedRunCases)
	checkBackfill(t, raw, []backfillCheck{
		{"a shared run stays in its chat under its turn", `SELECT string_agg(conversation_id || '/' || (message_id = id)::text, ',' ORDER BY id) FROM runs WHERE id::text LIKE 'd3000000%'`,
			"eef1842d-12ca-41d9-b087-4c1d55c2b7e9/true,eef1842d-12ca-41d9-b087-4c1d55c2b7e9/true"},
		{"a shared run's one run message answers its turn in the chat", `SELECT string_agg(run_id || ':' || (conversation_id = 'eef1842d-12ca-41d9-b087-4c1d55c2b7e9' AND thread_id = run_id)::text, ',' ORDER BY run_id) FROM messages WHERE kind = 'run' AND run_id::text LIKE 'd3000000%'`,
			sharedRunWithAnswer + ":true," + sharedRunWithoutAnswer + ":true"},
		{"a shared run's thread reply is an ordinary message, naming the answer only when there is one", `SELECT string_agg(kind || '/' || coalesce(run_id::text, '-') || '/' || body || '/' || coalesce((refs->'objects')::text, 'none'), ',' ORDER BY id) FROM messages WHERE id IN ('7f000000-0000-4000-8000-000000000002', '7f000000-0000-4000-8000-000000000004')`,
			`message/-/A slow payment call./[{"id": "` + sharedRunWithAnswer + `", "kind": "answer"}],message/-/The run ended./none`},
		{"a mention run on an observation page keeps its top-level run message", `SELECT kind || '/' || run_id || '/' || coalesce(thread_id::text, 'top') || '/' || coalesce((refs->'objects')::text, 'none') FROM messages WHERE id = '7f100000-0000-4000-8000-000000000002'`,
			"run/" + pageThreadMentionRun + "/top/none"},
		{"no run has two run messages", `SELECT count(*)::text FROM (SELECT run_id FROM messages WHERE kind = 'run' GROUP BY run_id HAVING count(*) > 1) twice`, "0"},
		{"every run message is in its run's conversation, in the thread of the run's message or at top level beside a top-level one", `SELECT count(*)::text FROM messages m JOIN runs n ON n.id = m.run_id JOIN messages own ON own.id = n.message_id
			WHERE m.kind = 'run' AND (m.conversation_id <> own.conversation_id
				OR (COALESCE(m.thread_id, m.id) <> COALESCE(own.thread_id, own.id) AND NOT (m.thread_id IS NULL AND own.thread_id IS NULL)))`, "0"},
		{"every run started from a comment with a thread reply keeps a run message", `SELECT count(*)::text FROM runs n JOIN agent_requests r ON r.id = n.id
			WHERE r.chat_id IS NULL AND EXISTS (SELECT 1 FROM thread_messages x WHERE x.run_id = n.id) AND NOT EXISTS (SELECT 1 FROM messages m WHERE m.run_id = n.id AND m.kind = 'run')`, "0"},
	})
	assertRunningAgainChangesNothing(t, raw, sharedRunRepliesFile, "messages", "runs")
	raw.Exec(t, migrationDown(t, sharedRunRepliesFile))
	checkBackfill(t, raw, []backfillCheck{
		{"going down makes the shared replies run messages again", `SELECT string_agg(kind || '/' || run_id || '/' || (refs ? 'objects')::text, ',' ORDER BY id) FROM messages WHERE id IN ('7f000000-0000-4000-8000-000000000002', '7f000000-0000-4000-8000-000000000004', '7f100000-0000-4000-8000-000000000002')`,
			"run/" + sharedRunWithAnswer + "/false,run/" + sharedRunWithoutAnswer + "/false,run/" + pageThreadMentionRun + "/false"},
	})
}
