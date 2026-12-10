package db_test

import "testing"

const (
	answerBackfillFile       = "00064_backfill_answers_and_saved_agent_runs.sql"
	savedAgentConversationID = `(SELECT id FROM conversations WHERE subject_kind = 'agent' AND agent_id = 'a515fd75-bedb-4d64-be28-9be0c511ad8d')`
	answerBackfillCases      = `UPDATE agents SET builtin = true WHERE owner_id IS NOT NULL AND grant_id IS NULL AND service_account_id IS NULL;
INSERT INTO findings SELECT (jsonb_populate_record(f, jsonb_build_object('id', 'f1000000-0000-4000-8000-000000000001', 'agent_request_id', NULL, 'title', 'Saved without a run', 'kept_at', NULL, 'created_at', '2026-12-08T10:00:00Z'))).*
FROM findings f WHERE f.id = '657b7c35-e6c9-43a3-8c59-98f41b1bb238';
INSERT INTO findings SELECT (jsonb_populate_record(f, jsonb_build_object('id', 'f1000000-0000-4000-8000-000000000002', 'agent_request_id', NULL, 'title', 'Kept without a run', 'kept_at', '2026-12-08T11:00:00Z', 'created_at', '2026-12-08T10:30:00Z'))).*
FROM findings f WHERE f.id = '657b7c35-e6c9-43a3-8c59-98f41b1bb238';
INSERT INTO threads (id, workspace_id, finding_id, created_at, updated_at) VALUES ('7d000000-0000-4000-8000-000000000004', '00000000-0000-0000-0000-000000000001', 'f1000000-0000-4000-8000-000000000001', '2026-12-09T21:00:00Z', '2026-12-09T21:00:00Z');
INSERT INTO thread_messages (id, workspace_id, thread_id, body, author_kind, author_id, author_name, origin, created_at, updated_at) VALUES
    ('7d000000-0000-4000-8000-000000000004', '00000000-0000-0000-0000-000000000001', '7d000000-0000-4000-8000-000000000004', 'Where did this come from?', 'user', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'Ada', 'web', '2026-12-09T21:00:00Z', '2026-12-09T21:00:00Z');
UPDATE activity SET run_id = NULL WHERE seq = 39;
INSERT INTO evidence_pins (id, workspace_id, chat_id, agent_request_id, evidence_id, dashboard_id, dashboard_version, pinned_by_id, pinned_at) VALUES
    ('e9000000-0000-4000-8000-000000000001', '00000000-0000-0000-0000-000000000001', 'eef1842d-12ca-41d9-b087-4c1d55c2b7e9', 'eef1842d-12ca-41d9-b087-4c1d55c2b7e9', 'e1', '4ca0a321-6a8b-4123-a889-9b901b979994', 1, 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', '2026-12-09T22:20:00Z');
INSERT INTO evidence_pins (id, workspace_id, chat_id, agent_request_id, evidence_id, observation_id, block_id, pinned_by_id, pinned_at) VALUES
    ('e9000000-0000-4000-8000-000000000002', '00000000-0000-0000-0000-000000000001', 'eef1842d-12ca-41d9-b087-4c1d55c2b7e9', 'eef1842d-12ca-41d9-b087-4c1d55c2b7e9', 'e2', '041f7b9e-938e-4449-bf9e-f6461a346ba6', '3da6ea8a-193b-4fd5-b151-49678b09a0dc', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', '2026-12-09T22:21:00Z');
INSERT INTO agent_request_builds (agent_request_id, workspace_id, spec, summary, saves, panels, planned_panels, created_at, updated_at) VALUES
    ('a0000000-0000-4000-8000-000000000002', '00000000-0000-0000-0000-000000000001', '{"title": "Checkout"}', 'Two panels so far', 1, 2, 3, '2026-12-09T22:00:00Z', '2026-12-09T22:05:00Z');
UPDATE agent_requests SET applies_finding_id = '9dfc678d-c835-4b85-a118-9de26a2a9794' WHERE id = 'a0000000-0000-4000-8000-000000000003';
INSERT INTO agent_triggers (id, workspace_id, agent_id, kind, filter) VALUES ('7a000000-0000-4000-8000-000000000001', '00000000-0000-0000-0000-000000000001', 'a515fd75-bedb-4d64-be28-9be0c511ad8d', 'schedule', '{}');
INSERT INTO agent_trigger_firings (workspace_id, agent_id, trigger_id, trigger_kind, fired_at, outcome, reason, summary, dedupe_key, hop, run_id) VALUES
    ('00000000-0000-0000-0000-000000000001', 'a515fd75-bedb-4d64-be28-9be0c511ad8d', '7a000000-0000-4000-8000-000000000001', 'schedule', '2025-03-10T09:59:00Z', 'woke', 'schedule', 'Every hour', 'seed', 0, 'a0000000-0000-4000-8000-000000000001');
INSERT INTO proposals (id, workspace_id, dashboard_id, title, author_kind, author_id, author_name, origin, run_id, created_at, updated_at) VALUES
    ('9b000000-0000-4000-8000-000000000001', '00000000-0000-0000-0000-000000000001', '4ca0a321-6a8b-4123-a889-9b901b979994', 'Split the latency panel', 'user', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'Ada', 'web', 'a0000000-0000-4000-8000-000000000003', '2026-12-09T23:00:00Z', '2026-12-09T23:00:00Z');
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object(
    'id', 'a0000000-0000-4000-8000-000000000005', 'kind', 'build', 'intent', 'suggest', 'investigation', false, 'dashboard_id', '4ca0a321-6a8b-4123-a889-9b901b979994',
    'panel_id', 'p1', 'base_version', 1, 'comment_id', NULL, 'thread_message_id', NULL, 'result_version', NULL, 'chat_id', NULL, 'retries_id', NULL, 'continues_id', NULL,
    'client_id', NULL, 'observation_id', NULL, 'subject_observation_id', NULL, 'anchor', NULL, 'block_id', NULL, 'applies_finding_id', NULL, 'scope', NULL,
    'context_from', NULL, 'context_to', NULL, 'pinned_at', NULL, 'archived_at', NULL, 'state', 'succeeded', 'status', 'succeeded', 'failure_code', NULL,
    'result_kind', 'suggestion', 'suggestion', '{"panel": {"title": "Errors"}}'::jsonb, 'draft', '{"panel": {"title": "Err"}}'::jsonb))).*
FROM agent_requests r WHERE r.id = 'f0982172-2629-4738-97e6-43f58bb65cb7'`
)

func TestEveryFindingIsAnAnswerOnARunAndEverySavedAgentRunAWake(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, agentRowsTheAgentBackfillAdds, conversationBackfillCases, threadBackfillCases, answerBackfillCases)
	checkBackfill(t, raw, []backfillCheck{
		{"every finding is one answer on its run with its title, markdown and evidence", `SELECT count(*) FILTER (WHERE o.run_id IS NULL OR o.body->>'title' <> f.title OR o.body->>'markdown' IS DISTINCT FROM f.markdown OR o.body->'evidence' IS DISTINCT FROM f.evidence
    OR o.body->>'finding_id' <> f.id::text) || '/' || count(*) FROM findings f LEFT JOIN run_outputs o ON o.kind = 'answer' AND o.run_id = COALESCE(f.agent_request_id, f.id)`, "0/7"},
		{"the answer body holds only the finding's content", `SELECT string_agg(key, ',' ORDER BY key) FROM run_outputs o, jsonb_object_keys(o.body) key WHERE o.kind = 'answer' AND o.run_id = 'e4659762-4915-41e1-ab02-3abda9a838d8'`, "evidence,finding_id,markdown,observe_worthy,time_from,time_to,title"},
		{"a finding with no run gets a succeeded system run for its creator", `SELECT string_agg(id || '=' || kind || '/' || origin || '/' || state || '/' || requested_by_name || '/' || (agent_id = ` + observerID + `)::text || '/' || (input->>'subject_observation_id'), ',' ORDER BY id) FROM runs WHERE origin = 'system'`, "f1000000-0000-4000-8000-000000000001=ask/system/succeeded/Ada/true/041f7b9e-938e-4449-bf9e-f6461a346ba6,f1000000-0000-4000-8000-000000000002=ask/system/succeeded/Ada/true/041f7b9e-938e-4449-bf9e-f6461a346ba6"},
		{"no run block is added to an observation", `SELECT string_agg(COALESCE(run_id::text, body->>'run_id'), ',' ORDER BY position) FROM observation_blocks WHERE kind = 'run' AND observation_id = '041f7b9e-938e-4449-bf9e-f6461a346ba6'`, "e4659762-4915-41e1-ab02-3abda9a838d8,09d66d9c-5bd6-44e4-8485-60be18e1864f"},
		{"activity keeps the run of whoever acted", `SELECT string_agg(seq || '=' || coalesce(run_id::text, '-'), ',' ORDER BY seq) FROM activity WHERE finding_id IS NOT NULL`, "32=e4659762-4915-41e1-ab02-3abda9a838d8,39=-"},
		{"a thread anchored on a finding names the finding's run", `SELECT refs #>> '{anchor,run_id}' FROM messages WHERE id = '7d000000-0000-4000-8000-000000000004'`, "f1000000-0000-4000-8000-000000000001"},
		{"an apply names the run of the finding it applies", `SELECT applies_run_id::text FROM runs WHERE id = 'a0000000-0000-4000-8000-000000000003'`, "f0982172-2629-4738-97e6-43f58bb65cb7"},
		{"evidence pins are placements of their run", `SELECT string_agg(o.run_id || ':' || o.ref_kind || ':' || o.ref_id || ':' || coalesce(o.ref_version::text, '-') || ':' || (o.body->>'evidence_id') || ':' || coalesce(o.body->>'block_id', '-') || ':' || (o.placed_by_id = 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4')::text, ',' ORDER BY o.seq) FROM run_outputs o WHERE o.kind = 'placement'`, "eef1842d-12ca-41d9-b087-4c1d55c2b7e9:dashboard:4ca0a321-6a8b-4123-a889-9b901b979994:1:e1:-:true,eef1842d-12ca-41d9-b087-4c1d55c2b7e9:observation:041f7b9e-938e-4449-bf9e-f6461a346ba6:-:e2:3da6ea8a-193b-4fd5-b151-49678b09a0dc:true"},
		{"a build draft is its run's draft output", `SELECT o.run_id || ':' || (o.body->>'summary') || ':' || (o.body->>'planned_panels') || ':' || (o.updated_at = b.updated_at)::text FROM run_outputs o JOIN agent_request_builds b ON b.agent_request_id = o.run_id WHERE o.kind = 'draft'`, "a0000000-0000-4000-8000-000000000002:Two panels so far:3:true"},
		{"a version a run made is its version output", `SELECT string_agg(run_id || ':' || ref_kind || ':' || ref_id || ':' || ref_version, ',' ORDER BY run_id, ref_version) FROM run_outputs WHERE kind = 'version'`, "a0000000-0000-4000-8000-000000000003:dashboard:4ca0a321-6a8b-4123-a889-9b901b979994:1"},
		{"a proposal and a suggestion are proposal outputs", `SELECT string_agg(run_id || ':' || ref_kind || ':' || ref_id || ':' || coalesce(ref_version::text, '-') || ':' || body::text, ',' ORDER BY run_id, ref_kind) FROM run_outputs WHERE kind = 'proposal'`,
			`a0000000-0000-4000-8000-000000000003:proposal:9b000000-0000-4000-8000-000000000001:-:{},a0000000-0000-4000-8000-000000000005:dashboard:4ca0a321-6a8b-4123-a889-9b901b979994:1:{"panel_id": "p1", "suggestion": {"panel": {"title": "Errors"}}}`},
		{"a run block or a kept finding's observation is a block output", `SELECT string_agg(o.run_id || ':' || o.ref_id || ':' || (b.id IS NOT NULL)::text, ',' ORDER BY o.run_id)
			FROM run_outputs o LEFT JOIN observation_blocks b ON b.id::text = o.body->>'block_id' AND b.observation_id = o.ref_id AND b.kind = 'run' WHERE o.kind = 'block'`,
			"09d66d9c-5bd6-44e4-8485-60be18e1864f:041f7b9e-938e-4449-bf9e-f6461a346ba6:true,e4659762-4915-41e1-ab02-3abda9a838d8:041f7b9e-938e-4449-bf9e-f6461a346ba6:true,f1000000-0000-4000-8000-000000000002:041f7b9e-938e-4449-bf9e-f6461a346ba6:false"},
		{"a suggest run's draft is its draft output", `SELECT ref_kind || ':' || ref_id || ':' || ref_version || ':' || body::text FROM run_outputs WHERE kind = 'draft' AND run_id = 'a0000000-0000-4000-8000-000000000005'`,
			`dashboard:4ca0a321-6a8b-4123-a889-9b901b979994:1:{"draft": {"panel": {"title": "Err"}}, "panel_id": "p1"}`},
		{"output numbers run from 1 within each run", `SELECT count(*)::text FROM (SELECT run_id FROM run_outputs GROUP BY run_id HAVING max(seq) <> count(*) OR min(seq) <> 1) gaps`, "0"},
		{"a saved agent has a shared conversation it answers in", `SELECT subject_kind || '/' || visibility || '/' || (responder_id = agent_id)::text FROM conversations WHERE agent_id = 'a515fd75-bedb-4d64-be28-9be0c511ad8d'`, "agent/shared/true"},
		{"a saved agent's runs start from a wake or a Run now message in its conversation", `SELECT string_agg(n.id || '=' || m.kind || ':' || m.body, ',' ORDER BY n.id) FROM runs n JOIN messages m ON m.id = n.message_id AND m.conversation_id = n.conversation_id WHERE n.conversation_id = ` + savedAgentConversationID + ``, "09d66d9c-5bd6-44e4-8485-60be18e1864f=system:Run now by Ada,a0000000-0000-4000-8000-000000000001=wake:Every hour,e4659762-4915-41e1-ab02-3abda9a838d8=system:Run now by Ada"},
		{"every run naming a saved agent moved to its conversation", `SELECT count(*) FILTER (WHERE conversation_id IS DISTINCT FROM ` + savedAgentConversationID + `) || '/' || count(*) FROM runs WHERE input #>> '{scope,agent,id}' = 'a515fd75-bedb-4d64-be28-9be0c511ad8d'`, "0/3"},
		{"a firing names its wake", `SELECT (f.message_id = n.message_id)::text FROM agent_trigger_firings f JOIN runs n ON n.id = f.run_id`, "true"},
		{"a finished saved-agent run answers in the thread under its wake", `SELECT string_agg(m.run_id::text, ',' ORDER BY m.run_id) FROM messages m JOIN runs n ON n.id = m.run_id AND m.thread_id = n.message_id WHERE m.kind = 'run' AND n.conversation_id = ` + savedAgentConversationID + ``, "09d66d9c-5bd6-44e4-8485-60be18e1864f,a0000000-0000-4000-8000-000000000001,e4659762-4915-41e1-ab02-3abda9a838d8"},
		{"a private chat that held only a saved agent's run is archived for its owner", `SELECT string_agg(target_id::text, ',' ORDER BY target_id) FROM person_state WHERE kind = 'archive' AND target_kind = 'conversation' AND user_id = 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4'`, "09d66d9c-5bd6-44e4-8485-60be18e1864f,e4659762-4915-41e1-ab02-3abda9a838d8"},
	})
	assertRunningAgainChangesNothing(t, raw, answerBackfillFile, "runs", "run_outputs", "observation_blocks", "activity", "messages", "conversations", "agent_trigger_firings", "person_state")
	raw.Exec(t, migrationDown(t, answerBackfillFile))
	checkBackfill(t, raw, []backfillCheck{
		{"going down puts a saved agent's runs back in their chats with no message", `SELECT count(*) FILTER (WHERE n.message_id IS NOT NULL
			OR n.conversation_id IS DISTINCT FROM (SELECT v.id FROM conversations v WHERE v.id = r.chat_id)) || '/' || count(*) FROM runs n JOIN agent_requests r USING (id) WHERE r.scope ? 'agent'`, "0/3"},
		{"going down removes only the archives it added", `SELECT string_agg(target_id::text, ',' ORDER BY target_id) FROM person_state WHERE kind = 'archive' AND target_kind = 'conversation'`, "09d66d9c-5bd6-44e4-8485-60be18e1864f"},
		{"going down removes the runs of runless findings and the anchors naming them", `SELECT (SELECT count(*) FROM runs WHERE origin = 'system') || '/' || (SELECT (refs #>> '{anchor,run_id}' IS NULL)::text FROM messages WHERE id = '7d000000-0000-4000-8000-000000000004')`, "0/true"},
		{"going down clears the applies it set", `SELECT count(*)::text FROM runs WHERE applies_run_id IS NOT NULL`, "0"},
	})
}

const savedAgentEdgeCases = `UPDATE findings SET kept_at = COALESCE(kept_at, '2026-12-08T09:00:00Z') WHERE agent_request_id = 'e4659762-4915-41e1-ab02-3abda9a838d8' AND observation_id IS NOT NULL;
DELETE FROM observation_blocks b WHERE b.kind = 'run' AND b.run_id = 'e4659762-4915-41e1-ab02-3abda9a838d8';
INSERT INTO activity (seq, workspace_id, type, target_kind, target_id, finding_id, observation_id, actor_kind, actor_id, actor_name, origin, data) OVERRIDING SYSTEM VALUE
SELECT (SELECT max(seq) + 1000 FROM activity), f.workspace_id, 'finding.moved', 'finding', f.id, f.id, f.observation_id, 'user', 'e3c85218-b35f-43a4-9e67-ec2baf17d4c4', 'Ada', 'web', '{}'
FROM findings f WHERE f.agent_request_id = 'e4659762-4915-41e1-ab02-3abda9a838d8';
UPDATE agent_requests SET read_restricted = true WHERE id = '09d66d9c-5bd6-44e4-8485-60be18e1864f';
INSERT INTO agent_requests SELECT (jsonb_populate_record(r, jsonb_build_object('id', 'a0000000-0000-4000-8000-0000000000aa', 'retries_id', r.id, 'client_id', NULL, 'created_at', r.created_at + interval '1 minute'))).*
FROM agent_requests r WHERE r.id = 'e4659762-4915-41e1-ab02-3abda9a838d8';
DELETE FROM agent_triggers WHERE id = '7a000000-0000-4000-8000-000000000001'`

func TestTheAnswerBackfillLeavesOldReadersAndRestrictedRunsAlone(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, agentRowsTheAgentBackfillAdds, conversationBackfillCases, threadBackfillCases, answerBackfillCases, savedAgentEdgeCases)
	checkBackfill(t, raw, []backfillCheck{
		{"a kept finding with no run block gets a block output, not a block", `SELECT (SELECT count(*) FROM observation_blocks WHERE kind = 'run' AND (run_id = 'e4659762-4915-41e1-ab02-3abda9a838d8' OR body->>'run_id' = 'e4659762-4915-41e1-ab02-3abda9a838d8')) || '/' ||
			(SELECT ref_kind || ':' || ref_id || ':' || (body ? 'block_id')::text FROM run_outputs WHERE kind = 'block' AND run_id = 'e4659762-4915-41e1-ab02-3abda9a838d8')`, "0/observation:041f7b9e-938e-4449-bf9e-f6461a346ba6:false"},
		{"a person's activity on a finding names no run", `SELECT coalesce(run_id::text, '-') FROM activity WHERE type = 'finding.moved'`, "-"},
		{"a read-restricted saved-agent run stays in its owner's private chat with its turn", `SELECT c.visibility || '/' || c.subject_kind || '/' || (n.message_id = n.id)::text || '/' ||
			(SELECT count(*) FROM person_state p JOIN chats ch ON ch.id = p.target_id WHERE p.target_id = c.id AND p.kind = 'archive' AND p.archived_at IS DISTINCT FROM ch.archived_at)
			FROM runs n JOIN conversations c ON c.id = n.conversation_id WHERE n.id = '09d66d9c-5bd6-44e4-8485-60be18e1864f'`, "private/observation/true/0"},
		{"a triggered run with no firing still starts from a wake", `SELECT m.kind || '/' || m.author_kind || '/' || (m.refs #>> '{wake,trigger_id}') FROM runs n JOIN messages m ON m.id = n.message_id WHERE n.id = 'a0000000-0000-4000-8000-000000000001'`,
			"wake/agent/7a000000-0000-4000-8000-000000000001"},
		{"a chat left with only a run and its retry is archived once both move", `SELECT (SELECT count(*) FROM runs n WHERE n.id IN ('a0000000-0000-4000-8000-0000000000aa', 'e4659762-4915-41e1-ab02-3abda9a838d8') AND n.conversation_id = ` + savedAgentConversationID + `) || '/' ||
			(SELECT count(*) FROM person_state p JOIN agent_requests r ON r.chat_id = p.target_id WHERE r.id = 'e4659762-4915-41e1-ab02-3abda9a838d8' AND p.kind = 'archive')`, "2/1"},
	})
	assertRunningAgainChangesNothing(t, raw, answerBackfillFile, "runs", "run_outputs", "observation_blocks", "activity", "messages", "conversations", "agent_trigger_firings", "person_state")
}
