-- name: InsertAgentRequestBuild :one
INSERT INTO agent_request_builds (
  agent_request_id, dashboard_id, base_version, folder_id, spec, unverified, planned_panels, summary, panels
)
SELECT @agent_request_id::uuid, sqlc.narg('dashboard_id')::uuid, sqlc.narg('base_version')::integer, sqlc.narg('folder_id')::uuid, @spec::jsonb,
  sqlc.narg('unverified')::jsonb, @planned_panels::integer, @summary::text, @panels::integer
WHERE EXISTS (
  SELECT 1 FROM runs r
  WHERE r.id = @agent_request_id::uuid AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer
    AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND ((o.kind = 'version' AND NOT coalesce((o.body ->> 'partial')::boolean, false)) OR (o.kind = 'proposal' AND o.ref_kind = 'proposal')))
)
ON CONFLICT (agent_request_id) DO NOTHING
RETURNING *;

-- name: UpdateAgentRequestBuild :one
UPDATE agent_request_builds b
SET spec = @spec::jsonb,
  unverified = sqlc.narg('unverified')::jsonb,
  planned_panels = @planned_panels::integer,
  summary = @summary::text,
  panels = @panels::integer,
  saves = b.saves + 1,
  updated_at = clock_timestamp()
FROM runs r
WHERE b.agent_request_id = @agent_request_id::uuid
  AND b.saves = @expected_saves::integer AND b.base_version IS NOT DISTINCT FROM sqlc.narg('expected_base_version')::integer
  AND r.id = b.agent_request_id AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer
  AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND ((o.kind = 'version' AND NOT coalesce((o.body ->> 'partial')::boolean, false)) OR (o.kind = 'proposal' AND o.ref_kind = 'proposal')))
RETURNING b.saves, b.folder_id, b.updated_at;

-- name: AgentRequestBuildHeld :one
SELECT EXISTS (
  SELECT 1 FROM runs r
  WHERE r.id = @agent_request_id::uuid AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer
    AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND ((o.kind = 'version' AND NOT coalesce((o.body ->> 'partial')::boolean, false)) OR (o.kind = 'proposal' AND o.ref_kind = 'proposal')))
)::boolean;

-- name: RebaseAgentRequestBuild :execrows
UPDATE agent_request_builds b
SET base_version = @base_version::integer,
  spec = @spec::jsonb,
  unverified = sqlc.narg('unverified')::jsonb,
  panels = @panels::integer,
  updated_at = clock_timestamp()
FROM runs r
WHERE b.agent_request_id = @agent_request_id::uuid
  AND b.saves = @expected_saves::integer AND b.base_version = @expected_base_version::integer
  AND r.id = b.agent_request_id AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer;

-- name: GetAgentRequestBuild :one
SELECT * FROM agent_request_builds WHERE agent_request_id = @agent_request_id;

-- name: GetAgentRequestBuildView :one
SELECT b.agent_request_id, b.dashboard_id, b.base_version, b.spec, b.unverified, b.planned_panels, b.summary, b.saves,
  b.panels, b.created_at, b.updated_at,
  r.requested_by_kind, r.requested_by_id, coalesce(r.input ->> 'origin', '')::text AS origin, coalesce(r.input ->> 'origin_client', '')::text AS origin_client
FROM agent_request_builds b
JOIN runs r ON r.id = b.agent_request_id
WHERE b.agent_request_id = @agent_request_id;

-- name: ListAgentRequestBuildState :many
SELECT q.id::uuid AS id, b.saves, b.panels, b.planned_panels, coalesce(b.spec ->> 'title', '')::text AS title, b.updated_at,
  (SELECT c.id FROM runs c WHERE c.continues_id = q.id) AS continued_by,
  (SELECT t.id FROM runs t WHERE t.rerun_of = q.id AND t.input ? 'retry') AS retried_by,
  rp.id AS proposal_id, coalesce(rp.state, '')::text AS proposal_state, coalesce(rp.merged_version, 0)::integer AS proposal_merged_version,
  coalesce(rp.withdrawn, false)::boolean AS proposal_withdrawn,
  b.base_version,
  coalesce((SELECT d.latest_version FROM dashboards d WHERE d.id = b.dashboard_id), 0)::integer AS latest_version,
  r.state AS run_state, r.result_kind, r.committed_kind, r.committed_version, r.build_saved_at, r.finished_at,
  EXISTS (SELECT 1 FROM run_events e WHERE e.run_id = q.id AND e.kind = 'step' AND coalesce(e.tool, '') <> '')::boolean AS made_calls
FROM unnest(@ids::uuid[]) AS q(id)
JOIN run_rows r ON r.id = q.id
LEFT JOIN agent_request_builds b ON b.agent_request_id = q.id
LEFT JOIN LATERAL (
  SELECT p.id, p.state,
    (SELECT v.version FROM dashboard_versions v WHERE v.merged_proposal_id = p.id) AS merged_version,
    (p.state = 'discarded' AND p.closed_by_kind = p.author_kind AND p.closed_by_id = p.author_id) AS withdrawn
  FROM proposals p WHERE p.run_id = q.id ORDER BY p.created_at DESC, p.id DESC LIMIT 1
) rp ON true;

-- name: DeleteAgentRequestBuild :execrows
DELETE FROM agent_request_builds b
USING runs r
WHERE b.agent_request_id = @agent_request_id::uuid
  AND r.id = b.agent_request_id AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer;

-- name: DeleteCommittedAgentRequestBuild :execrows
DELETE FROM agent_request_builds b
USING runs r
WHERE b.agent_request_id = @agent_request_id::uuid
  AND b.saves = @expected_saves::integer AND b.base_version IS NOT DISTINCT FROM sqlc.narg('expected_base_version')::integer
  AND r.id = b.agent_request_id AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer;

-- name: DeleteExpiredAgentRequestBuilds :execrows
DELETE FROM agent_request_builds b
USING runs r
WHERE r.id = b.agent_request_id
  AND r.finished_at < clock_timestamp() - make_interval(days => @days::integer);

-- name: MarkRunBuildSaved :one
WITH saved AS (
  UPDATE runs r
  SET dashboard_id = @dashboard_id::uuid, intent = 'apply'
  WHERE r.id = @id AND r.state = ANY(@from_states::text[]) AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'version' AND coalesce((o.body ->> 'partial')::boolean, false))
  RETURNING r.id
), output AS (
  INSERT INTO run_outputs (run_id, seq, kind, ref_kind, ref_id, ref_version, body)
  SELECT s.id, (SELECT coalesce(max(o.seq), 0) + 1 FROM run_outputs o WHERE o.run_id = s.id), 'version', 'dashboard', @dashboard_id::uuid, @result_version::integer,
    jsonb_build_object('partial', true, 'saved_at', clock_timestamp())
  FROM saved s
)
SELECT id FROM saved;

-- name: DeleteStoppedAgentRequestBuild :execrows
DELETE FROM agent_request_builds b
USING runs r
WHERE b.agent_request_id = @agent_request_id::uuid
  AND r.id = b.agent_request_id AND EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'version' AND coalesce((o.body ->> 'partial')::boolean, false));

-- name: MoveAgentRequestBuild :execrows
UPDATE agent_request_builds b
SET agent_request_id = @to_id::uuid
FROM runs r
WHERE b.agent_request_id = @from_id::uuid
  AND r.id = b.agent_request_id AND r.state = ANY(@from_states::text[]) AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'version' AND coalesce((o.body ->> 'partial')::boolean, false));

-- name: MarkRunCommitted :execrows
WITH fenced AS (
  SELECT r.id FROM runs r
  WHERE r.id = @id AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch
  FOR NO KEY UPDATE
), target AS (
  SELECT f.id,
    CASE WHEN @kind::text = 'version' THEN 'dashboard' ELSE 'proposal' END AS ref_kind,
    CASE WHEN @kind::text = 'version' THEN sqlc.narg('dashboard_id')::uuid
      ELSE (SELECT p.id FROM proposals p WHERE p.run_id = f.id ORDER BY p.created_at DESC, p.id DESC LIMIT 1) END AS ref_id,
    CASE WHEN @kind::text = 'version' THEN sqlc.narg('version')::integer END AS ref_version
  FROM fenced f
  WHERE @kind::text IN ('version', 'proposal')
), output AS (
  INSERT INTO run_outputs (run_id, seq, kind, ref_kind, ref_id, ref_version, body)
  SELECT t.id, (SELECT coalesce(max(o.seq), 0) + 1 FROM run_outputs o WHERE o.run_id = t.id), @kind::text, t.ref_kind, t.ref_id, t.ref_version, '{}'::jsonb
  FROM target t
  WHERE NOT EXISTS (SELECT 1 FROM run_outputs x WHERE x.run_id = t.id AND x.kind = @kind::text AND x.ref_id IS NOT DISTINCT FROM t.ref_id
    AND x.ref_version IS NOT DISTINCT FROM t.ref_version)
)
SELECT id FROM fenced;
