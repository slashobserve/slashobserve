-- name: InsertFinding :one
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
RETURNING *;

-- name: GetFinding :one
SELECT sqlc.embed(f), o.folder_id AS observation_folder_id, (r.input #>> '{window,to}')::timestamptz AS request_to,
  r.requested_by_kind AS requested_by_kind, r.requested_by_id AS requested_by_id, ask.title AS ask_dashboard_title,
  r.thread_message_id AS request_thread_message_id, COALESCE(run_answer_kept_with_admins(r.id, '{}'), false)::boolean AS kept_with_admins
FROM findings f
LEFT JOIN observations o ON o.id = f.observation_id
LEFT JOIN run_rows r ON r.id = f.agent_request_id
LEFT JOIN dashboards ask ON ask.id = f.ask_dashboard_id
WHERE f.id = @id OR f.agent_request_id = @id;

-- name: GetFindingByAgentRequest :one
SELECT sqlc.embed(f), o.folder_id AS observation_folder_id,
  r.requested_by_kind AS requested_by_kind, r.requested_by_id AS requested_by_id, ask.title AS ask_dashboard_title,
  r.thread_message_id AS request_thread_message_id, run_answer_kept_with_admins(r.id, '{}')::boolean AS kept_with_admins
FROM findings f
LEFT JOIN observations o ON o.id = f.observation_id
JOIN run_rows r ON r.id = f.agent_request_id
LEFT JOIN dashboards ask ON ask.id = f.ask_dashboard_id
WHERE f.agent_request_id = @agent_request_id;

-- name: ListFindingsByDashboard :many
SELECT sqlc.embed(f), o.folder_id AS observation_folder_id, COALESCE(run_answer_kept_with_admins(r.id, '{}'), false)::boolean AS kept_with_admins
FROM findings f
JOIN observations o ON o.id = f.observation_id
LEFT JOIN run_rows r ON r.id = f.agent_request_id
WHERE f.dashboard_id = @dashboard_id
  AND o.folder_id = ANY(@folders::uuid[])
  AND (sqlc.narg('cursor_created_at')::timestamptz IS NULL
    OR (f.created_at, f.id) < (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
ORDER BY f.created_at DESC, f.id DESC
LIMIT @row_limit;

-- name: ListFindingsBy :many
SELECT sqlc.embed(f), o.folder_id AS observation_folder_id, COALESCE(run_answer_kept_with_admins(r.id, '{}'), false)::boolean AS kept_with_admins
FROM findings f
JOIN observations o ON o.id = f.observation_id
LEFT JOIN run_rows r ON r.id = f.agent_request_id
WHERE f.created_by_kind = @created_by_kind AND f.created_by_id = @created_by_id
  AND o.folder_id = ANY(@folders::uuid[])
  AND (sqlc.narg('cursor_created_at')::timestamptz IS NULL
    OR (f.created_at, f.id) < (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
ORDER BY f.created_at DESC, f.id DESC
LIMIT @row_limit;

-- name: ListFindingsInFolder :many
SELECT sqlc.embed(f), o.folder_id AS observation_folder_id, COALESCE(run_answer_kept_with_admins(r.id, '{}'), false)::boolean AS kept_with_admins
FROM findings f
JOIN observations o ON o.id = f.observation_id
LEFT JOIN run_rows r ON r.id = f.agent_request_id
WHERE o.folder_id = @folder_id AND f.dashboard_id IS NULL
  AND o.folder_id = ANY(@folders::uuid[])
  AND (sqlc.narg('cursor_created_at')::timestamptz IS NULL
    OR (f.created_at, f.id) < (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
ORDER BY f.created_at DESC, f.id DESC
LIMIT @row_limit;

-- name: LockFinding :one
SELECT observation_id, kept_at FROM findings WHERE id = @id FOR UPDATE;

-- name: UnsetFindingObservation :exec
UPDATE findings SET observation_id = NULL
WHERE agent_request_id = @agent_request_id AND observation_id = @observation_id AND kept_at IS NULL;

-- name: KeepFindingInObservation :exec
UPDATE findings SET observation_id = @observation_id, kept_at = clock_timestamp()
WHERE id = @id AND (observation_id IS NULL OR observation_id = @observation_id) AND kept_at IS NULL;

-- name: SetFindingObservation :execrows
UPDATE findings SET observation_id = @observation_id WHERE id = @id AND observation_id IS NULL;

-- name: ListObservationFindingFields :many
SELECT f.* FROM findings f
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

-- name: InsertFindingSystemRun :exec
INSERT INTO runs (id, kind, intent, title, agent_id, requested_by_kind, requested_by_id, requested_by_name, origin, state,
    dashboard_id, input, created_at, started_at, finished_at)
SELECT f.id, 'ask', 'ask', left(f.title, 120), (SELECT a.id FROM agents a WHERE a.builtin AND a.owner_id IS NULL),
    f.created_by_kind, f.created_by_id, f.created_by_name, 'system', 'succeeded', f.dashboard_id,
    jsonb_strip_nulls(jsonb_build_object(
        'anchor', CASE WHEN f.annotation_id IS NOT NULL THEN jsonb_build_object('annotation_id', f.annotation_id) END,
        'ask_dashboard_id', f.ask_dashboard_id,
        'subject_observation_id', f.observation_id,
        'origin', f.origin,
        'origin_client', f.origin_client)),
    f.created_at, f.created_at, f.created_at
FROM findings f
WHERE f.id = @finding_id AND f.agent_request_id IS NULL;
