package dbtest

// AnswersOfFindings must follow a test's own insert into findings, since every query reads answers from their run outputs.
const AnswersOfFindings = `WITH missing AS (
  SELECT f.* FROM findings f
  WHERE NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.kind = 'answer' AND ((o.body ->> 'finding_id')::uuid = f.id OR o.run_id = coalesce(f.agent_request_id, f.id)))
), system_run AS (
  INSERT INTO runs (id, workspace_id, kind, intent, title, agent_id, requested_by_kind, requested_by_id, requested_by_name, origin, state,
      dashboard_id, input, created_at, started_at, finished_at, last_output_seq)
  SELECT m.id, m.workspace_id, 'ask', 'ask', left(m.title, 120),
      (SELECT a.id FROM agents a WHERE a.builtin AND a.owner_id IS NULL AND a.workspace_id = m.workspace_id),
      m.created_by_kind, m.created_by_id, m.created_by_name, 'system', 'succeeded', m.dashboard_id, '{}'::jsonb,
      m.created_at, m.created_at, m.created_at, 1
  FROM missing m
  WHERE m.agent_request_id IS NULL
  RETURNING id, last_output_seq
), next AS (
  UPDATE runs r SET last_output_seq = greatest(r.last_output_seq, (SELECT coalesce(max(o.seq), 0) FROM run_outputs o WHERE o.run_id = r.id)) + 1
  FROM missing m
  WHERE r.id = m.agent_request_id
  RETURNING r.id, r.last_output_seq
)
INSERT INTO run_outputs (workspace_id, run_id, seq, kind, ref_kind, ref_id, body, created_at)
SELECT m.workspace_id, n.id, n.last_output_seq, 'answer', CASE WHEN m.observation_id IS NOT NULL THEN 'observation' END, m.observation_id,
  (SELECT jsonb_object_agg(e.key, e.value) FROM jsonb_each(to_jsonb(m) - ARRAY['id', 'agent_request_id', 'workspace_id', 'observation_id', 'created_at']) e
    WHERE e.value <> 'null'::jsonb) || jsonb_build_object('finding_id', m.id),
  m.created_at
FROM missing m
JOIN (SELECT id, last_output_seq FROM system_run UNION ALL SELECT id, last_output_seq FROM next) n ON n.id = coalesce(m.agent_request_id, m.id)`
