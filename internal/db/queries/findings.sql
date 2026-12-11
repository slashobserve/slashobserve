-- name: InsertFinding :one
WITH made AS (
  INSERT INTO findings (id, answer_id, agent_request_id, dashboard_id, ask_dashboard_id, observation_id, title, markdown, evidence, time_from, time_to,
    created_by_kind, created_by_id, created_by_name, origin, origin_client, suggested_change, observe_worthy, as_of,
    root_cause_component, root_cause_kind, root_cause_summary, onset, impact, confidence, ruled_out, next_steps, no_incident, unverified, causes, claims, evidence_windows, coverage, hypotheses, existing, kept_at)
  SELECT n.id, coalesce(sqlc.narg('agent_request_id')::uuid, n.id), sqlc.narg('agent_request_id')::uuid, sqlc.narg('dashboard_id')::uuid, sqlc.narg('ask_dashboard_id')::uuid, sqlc.narg('observation_id')::uuid,
    @title, @markdown, @evidence::jsonb, @time_from, @time_to, @created_by_kind, @created_by_id, @created_by_name,
    sqlc.narg('origin')::text, sqlc.narg('origin_client')::text, sqlc.narg('suggested_change')::text, @observe_worthy, sqlc.narg('as_of')::timestamptz,
    sqlc.narg('root_cause_component')::text, sqlc.narg('root_cause_kind')::text, sqlc.narg('root_cause_summary')::text, sqlc.narg('onset')::timestamptz,
    sqlc.narg('impact')::text, sqlc.narg('confidence')::text, sqlc.narg('ruled_out')::text[], sqlc.narg('next_steps')::text[], sqlc.narg('no_incident')::boolean, sqlc.narg('unverified')::jsonb, sqlc.narg('causes')::jsonb, sqlc.narg('claims')::jsonb, sqlc.narg('evidence_windows')::jsonb, sqlc.narg('coverage')::jsonb, sqlc.narg('hypotheses')::jsonb, sqlc.narg('existing')::jsonb,
    CASE WHEN sqlc.narg('observation_id')::uuid IS NOT NULL THEN clock_timestamp() END
  FROM (SELECT coalesce(sqlc.narg('id')::uuid, gen_random_uuid()) AS id) n
  ON CONFLICT (agent_request_id) WHERE agent_request_id IS NOT NULL DO NOTHING
    RETURNING *
), system_run AS (
  INSERT INTO runs (id, kind, intent, title, agent_id, requested_by_kind, requested_by_id, requested_by_name, origin, state,
      dashboard_id, input, created_at, started_at, finished_at, last_output_seq)
  SELECT m.id, 'ask', 'ask', left(m.title, 120), (SELECT a.id FROM agents a WHERE a.builtin AND a.owner_id IS NULL),
      m.created_by_kind, m.created_by_id, m.created_by_name, 'system', 'succeeded', m.dashboard_id,
      jsonb_strip_nulls(jsonb_build_object(
          'anchor', CASE WHEN m.annotation_id IS NOT NULL THEN jsonb_build_object('annotation_id', m.annotation_id) END,
          'ask_dashboard_id', m.ask_dashboard_id,
          'subject_observation_id', m.observation_id,
          'origin', m.origin,
          'origin_client', m.origin_client)),
      m.created_at, m.created_at, m.created_at, 1
  FROM made m
  WHERE m.agent_request_id IS NULL
  RETURNING id, last_output_seq
), next AS (
  UPDATE runs r SET last_output_seq = r.last_output_seq + 1
  FROM made m
  WHERE r.id = m.agent_request_id
  RETURNING r.id, r.last_output_seq
), answer AS (
  INSERT INTO run_outputs (run_id, seq, kind, ref_kind, ref_id, body, created_at)
  SELECT n.id, n.last_output_seq, 'answer', CASE WHEN m.observation_id IS NOT NULL THEN 'observation' END, m.observation_id,
    (SELECT jsonb_object_agg(e.key, e.value) FROM jsonb_each(to_jsonb(m) - ARRAY['id', 'agent_request_id', 'workspace_id', 'observation_id', 'created_at']) e
      WHERE e.value <> 'null'::jsonb) || jsonb_build_object('finding_id', m.id),
    m.created_at
  FROM made m
  JOIN (SELECT id, last_output_seq FROM system_run UNION ALL SELECT id, last_output_seq FROM next) n ON n.id = coalesce(m.agent_request_id, m.id)
)
SELECT m.id, m.answer_id, m.agent_request_id, m.dashboard_id, m.observation_id, m.title FROM made m;

-- name: GetFinding :one
SELECT sqlc.embed(f), o.folder_id AS observation_folder_id, (r.input #>> '{window,to}')::timestamptz AS request_to,
  r.requested_by_kind AS requested_by_kind, r.requested_by_id AS requested_by_id, ask.title AS ask_dashboard_title,
  r.thread_message_id AS request_thread_message_id, COALESCE(run_answer_kept_with_admins(r.id, '{}'), false)::boolean AS kept_with_admins
FROM run_answers f
LEFT JOIN observations o ON o.id = f.observation_id
LEFT JOIN run_rows r ON r.id = f.agent_request_id
LEFT JOIN dashboards ask ON ask.id = f.ask_dashboard_id
WHERE f.id = @id OR f.answer_id = @id;

-- name: GetFindingByAgentRequest :one
SELECT sqlc.embed(f), o.folder_id AS observation_folder_id,
  r.requested_by_kind AS requested_by_kind, r.requested_by_id AS requested_by_id, ask.title AS ask_dashboard_title,
  r.thread_message_id AS request_thread_message_id, run_answer_kept_with_admins(r.id, '{}')::boolean AS kept_with_admins
FROM run_answers f
LEFT JOIN observations o ON o.id = f.observation_id
JOIN run_rows r ON r.id = f.agent_request_id
LEFT JOIN dashboards ask ON ask.id = f.ask_dashboard_id
WHERE f.run_id = @agent_request_id AND f.agent_request_id IS NOT NULL;

-- name: LockFinding :one
SELECT o.ref_id AS observation_id, (o.body ->> 'kept_at')::timestamptz AS kept_at
FROM run_outputs o
WHERE o.kind = 'answer' AND (o.body ->> 'finding_id')::uuid = @id::uuid
FOR UPDATE;

-- name: UnsetFindingObservation :execrows
WITH mirror AS (
  UPDATE findings SET observation_id = NULL
  WHERE agent_request_id = @agent_request_id AND observation_id = @observation_id AND kept_at IS NULL
)
UPDATE run_outputs SET ref_kind = NULL, ref_id = NULL
WHERE run_id = @agent_request_id AND kind = 'answer' AND ref_id = @observation_id AND NOT body ? 'kept_at'
  AND run_id <> (body ->> 'finding_id')::uuid;

-- name: KeepFindingInObservation :exec
WITH kept AS (
  UPDATE run_outputs o SET ref_kind = 'observation', ref_id = @observation_id, body = o.body || jsonb_build_object('kept_at', clock_timestamp())
  WHERE o.kind = 'answer' AND (o.body ->> 'finding_id')::uuid = @id::uuid AND (o.ref_id IS NULL OR o.ref_id = @observation_id) AND NOT o.body ? 'kept_at'
  RETURNING (o.body ->> 'finding_id')::uuid AS id, (o.body ->> 'kept_at')::timestamptz AS kept_at
)
UPDATE findings f SET observation_id = @observation_id, kept_at = k.kept_at
FROM kept k
WHERE f.id = k.id;

-- name: SetFindingObservation :execrows
WITH mirror AS (
  UPDATE findings SET observation_id = @observation_id WHERE id = @id AND observation_id IS NULL
)
UPDATE run_outputs SET ref_kind = 'observation', ref_id = @observation_id
WHERE kind = 'answer' AND (body ->> 'finding_id')::uuid = @id::uuid AND ref_id IS NULL;

-- name: ListObservationFindingFields :many
SELECT f.* FROM run_answers f
WHERE f.observation_id = @observation_id
  AND f.agent_request_id IS NOT NULL
  AND EXISTS (
    SELECT 1 FROM observation_blocks b
    WHERE b.observation_id = f.observation_id AND b.run_id = f.agent_request_id AND b.kind = 'text'
  )
  AND (root_cause_kind IS NOT NULL OR onset IS NOT NULL OR impact IS NOT NULL OR confidence IS NOT NULL
    OR ruled_out IS NOT NULL OR next_steps IS NOT NULL OR no_incident IS NOT NULL OR unverified IS NOT NULL OR causes IS NOT NULL)
ORDER BY f.created_at, f.id;

-- name: MarkRunFindingCommitted :execrows
SELECT r.id FROM runs r
WHERE r.id = @id AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch
FOR NO KEY UPDATE;
