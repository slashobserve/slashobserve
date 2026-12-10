package db_test

import "testing"

const (
	sharedRunRepliesFile = "00072_copy_shared_run_replies_as_messages.sql"
	sharedChatRun        = "d3000000-0000-4000-8000-000000000001"
	sharedRunReply       = "7f000000-0000-4000-8000-000000000002"
	sharedRunCases       = `
INSERT INTO threads (id, workspace_id, observation_id, created_at, updated_at) VALUES
    ('7f000000-0000-4000-8000-000000000010', '00000000-0000-0000-0000-000000000001', '041f7b9e-938e-4449-bf9e-f6461a346ba6', '2026-12-09T21:00:00Z', '2026-12-09T21:10:00Z');
INSERT INTO thread_messages (id, workspace_id, thread_id, body, author_kind, author_id, author_name, origin, created_at, updated_at) VALUES
    ('7f000000-0000-4000-8000-000000000001', '00000000-0000-0000-0000-000000000001', '7f000000-0000-4000-8000-000000000010', 'Why did checkout slow down?', 'user', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'Ada', 'web', '2026-12-09T21:00:00Z', '2026-12-09T21:00:00Z');
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object(
    'id', 'd3000000-0000-4000-8000-000000000001', 'chat_id', 'eef1842d-12ca-41d9-b087-4c1d55c2b7e9', 'kind', 'investigate', 'intent', 'ask', 'investigation', true,
    'state', 'succeeded', 'status', 'succeeded', 'failure_code', NULL, 'prompt', 'Why did checkout slow down?', 'thread_message_id', '7f000000-0000-4000-8000-000000000001',
    'comment_id', NULL, 'retries_id', NULL, 'continues_id', NULL, 'client_id', NULL, 'pinned_at', NULL, 'archived_at', NULL, 'scope', NULL))).*
FROM agent_requests r WHERE r.id = 'f0982172-2629-4738-97e6-43f58bb65cb7';
INSERT INTO thread_messages SELECT (jsonb_populate_record(m, jsonb_build_object(
    'id', '7f000000-0000-4000-8000-000000000002', 'thread_id', '7f000000-0000-4000-8000-000000000010', 'run_id', 'd3000000-0000-4000-8000-000000000001',
    'reply_to_id', NULL, 'observation_block_id', NULL, 'client_id', NULL, 'body', 'The run ended: a slow payment call.', 'created_at', '2026-12-09T21:10:00Z', 'updated_at', '2026-12-09T21:10:00Z'))).*
FROM thread_messages m WHERE m.run_id IS NOT NULL ORDER BY m.id LIMIT 1`
)

func TestAChatRunSharedIntoAThreadHasOneRunMessageInItsChat(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, conversationBackfillCases, threadBackfillCases, answerBackfillCases, sharedRunCases)
	checkBackfill(t, raw, []backfillCheck{
		{"the run stays in its chat under its turn", `SELECT conversation_id || '/' || message_id FROM runs WHERE id = '` + sharedChatRun + `'`, "eef1842d-12ca-41d9-b087-4c1d55c2b7e9/" + sharedChatRun},
		{"its one run message answers its turn in the chat", `SELECT count(*) || '/' || bool_and(conversation_id = 'eef1842d-12ca-41d9-b087-4c1d55c2b7e9' AND thread_id = '` + sharedChatRun + `') FROM messages WHERE kind = 'run' AND run_id = '` + sharedChatRun + `'`, "1/true"},
		{"the thread reply is an ordinary message that refers to the run", `SELECT kind || '/' || coalesce(run_id::text, '-') || '/' || body || '/' || (refs->'objects' @> '[{"kind": "run", "id": "` + sharedChatRun + `"}]')::text FROM messages WHERE id = '` + sharedRunReply + `'`,
			"message/-/The run ended: a slow payment call./true"},
		{"no run has two run messages", `SELECT count(*)::text FROM (SELECT run_id FROM messages WHERE kind = 'run' GROUP BY run_id HAVING count(*) > 1) twice`, "0"},
		{"every run message sits in the thread of its run's message", `SELECT count(*)::text FROM messages m JOIN runs n ON n.id = m.run_id JOIN messages own ON own.id = n.message_id
			WHERE m.kind = 'run' AND (m.conversation_id <> own.conversation_id OR COALESCE(m.thread_id, m.id) <> COALESCE(own.thread_id, own.id))`, "0"},
	})
	assertRunningAgainChangesNothing(t, raw, sharedRunRepliesFile, "messages", "runs")
	raw.Exec(t, migrationDown(t, sharedRunRepliesFile))
	checkBackfill(t, raw, []backfillCheck{
		{"going down makes the reply a run message again", `SELECT kind || '/' || run_id || '/' || (refs ? 'objects')::text FROM messages WHERE id = '` + sharedRunReply + `'`, "run/" + sharedChatRun + "/false"},
	})
}
