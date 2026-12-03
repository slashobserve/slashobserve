-- name: InsertAgentRequestBuild :one
INSERT INTO agent_request_builds (
  agent_request_id, dashboard_id, base_version, folder_id, spec, unverified, planned_panels, summary, panels
)
SELECT @agent_request_id::uuid, sqlc.narg('dashboard_id')::uuid, sqlc.narg('base_version')::integer, sqlc.narg('folder_id')::uuid, @spec::jsonb,
  sqlc.narg('unverified')::jsonb, @planned_panels::integer, @summary::text, @panels::integer
WHERE EXISTS (
  SELECT 1 FROM agent_requests r
  WHERE r.id = @agent_request_id::uuid AND r.status = 'running' AND r.claim_epoch = @claim_epoch::integer
    AND r.committed_version IS NULL AND coalesce(r.committed_kind, 'finding') = 'finding'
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
FROM agent_requests r
WHERE b.agent_request_id = @agent_request_id::uuid
  AND b.saves = @expected_saves::integer AND b.base_version IS NOT DISTINCT FROM sqlc.narg('expected_base_version')::integer
  AND r.id = b.agent_request_id AND r.status = 'running' AND r.claim_epoch = @claim_epoch::integer
  AND r.committed_version IS NULL AND coalesce(r.committed_kind, 'finding') = 'finding'
RETURNING b.saves, b.folder_id, b.updated_at;

-- name: AgentRequestBuildHeld :one
SELECT EXISTS (
  SELECT 1 FROM agent_requests r
  WHERE r.id = @agent_request_id::uuid AND r.status = 'running' AND r.claim_epoch = @claim_epoch::integer
    AND r.committed_version IS NULL AND coalesce(r.committed_kind, 'finding') = 'finding'
)::boolean;

-- name: RebaseAgentRequestBuild :execrows
UPDATE agent_request_builds b
SET base_version = @base_version::integer,
  spec = @spec::jsonb,
  unverified = sqlc.narg('unverified')::jsonb,
  panels = @panels::integer,
  updated_at = clock_timestamp()
FROM agent_requests r
WHERE b.agent_request_id = @agent_request_id::uuid
  AND b.saves = @expected_saves::integer AND b.base_version = @expected_base_version::integer
  AND r.id = b.agent_request_id AND r.status = 'running' AND r.claim_epoch = @claim_epoch::integer;

-- name: GetAgentRequestBuild :one
SELECT * FROM agent_request_builds WHERE agent_request_id = @agent_request_id;

-- name: GetAgentRequestBuildView :one
SELECT b.agent_request_id, b.dashboard_id, b.base_version, b.spec, b.unverified, b.planned_panels, b.summary, b.saves,
  b.panels, b.created_at, b.updated_at,
  r.requested_by_kind, r.requested_by_id, r.origin, r.origin_client
FROM agent_request_builds b
JOIN agent_requests r ON r.id = b.agent_request_id
WHERE b.agent_request_id = @agent_request_id;

-- name: ListAgentRequestBuildState :many
SELECT q.id::uuid AS id, b.saves, b.panels, b.planned_panels, coalesce(b.spec ->> 'title', '')::text AS title, b.updated_at,
  (SELECT c.id FROM agent_requests c WHERE c.continues_id = q.id) AS continued_by,
  (SELECT t.id FROM agent_requests t WHERE t.retries_id = q.id) AS retried_by,
  rp.id AS proposal_id, coalesce(rp.state, '')::text AS proposal_state, coalesce(rp.merged_version, 0)::integer AS proposal_merged_version,
  coalesce(rp.withdrawn, false)::boolean AS proposal_withdrawn,
  b.base_version,
  coalesce((SELECT d.latest_version FROM dashboards d WHERE d.id = b.dashboard_id), 0)::integer AS latest_version,
  r.state AS run_state, r.result_kind, r.committed_kind, r.committed_version, r.build_saved_at, r.finished_at,
  EXISTS (SELECT 1 FROM jsonb_array_elements(r.steps) e WHERE coalesce(e ->> 'tool', '') <> '')::boolean AS made_calls
FROM unnest(@ids::uuid[]) AS q(id)
JOIN agent_requests r ON r.id = q.id
LEFT JOIN agent_request_builds b ON b.agent_request_id = q.id
LEFT JOIN LATERAL (
  SELECT p.id, p.state,
    (SELECT v.version FROM dashboard_versions v WHERE v.merged_proposal_id = p.id) AS merged_version,
    (p.state = 'discarded' AND p.closed_by_kind = p.author_kind AND p.closed_by_id = p.author_id) AS withdrawn
  FROM proposals p WHERE p.run_id = q.id ORDER BY p.created_at DESC, p.id DESC LIMIT 1
) rp ON true;

-- name: DeleteAgentRequestBuild :execrows
DELETE FROM agent_request_builds b
USING agent_requests r
WHERE b.agent_request_id = @agent_request_id::uuid
  AND r.id = b.agent_request_id AND r.status = 'running' AND r.claim_epoch = @claim_epoch::integer;

-- name: DeleteCommittedAgentRequestBuild :execrows
DELETE FROM agent_request_builds b
USING agent_requests r
WHERE b.agent_request_id = @agent_request_id::uuid
  AND b.saves = @expected_saves::integer AND b.base_version IS NOT DISTINCT FROM sqlc.narg('expected_base_version')::integer
  AND r.id = b.agent_request_id AND r.status = 'running' AND r.claim_epoch = @claim_epoch::integer;

-- name: DeleteExpiredAgentRequestBuilds :execrows
DELETE FROM agent_request_builds b
USING agent_requests r
WHERE r.id = b.agent_request_id
  AND r.finished_at < clock_timestamp() - make_interval(days => @days::integer);

-- name: MarkAgentRequestBuildSaved :one
UPDATE agent_requests
SET result_version = @result_version::integer,
  dashboard_id = @dashboard_id::uuid,
  build_saved_at = clock_timestamp(),
  intent = 'apply',
  result_kind = 'partial_version'
WHERE id = @id AND state = ANY(@from_states::text[]) AND build_saved_at IS NULL
RETURNING *;

-- name: DeleteStoppedAgentRequestBuild :execrows
DELETE FROM agent_request_builds b
USING agent_requests r
WHERE b.agent_request_id = @agent_request_id::uuid
  AND r.id = b.agent_request_id AND r.build_saved_at IS NOT NULL;

-- name: MoveAgentRequestBuild :execrows
UPDATE agent_request_builds b
SET agent_request_id = @to_id::uuid
FROM agent_requests r
WHERE b.agent_request_id = @from_id::uuid
  AND r.id = b.agent_request_id AND r.state = ANY(@from_states::text[]) AND r.build_saved_at IS NULL;

-- name: MarkAgentRequestCommitted :execrows
UPDATE agent_requests
SET committed_kind = CASE WHEN committed_kind = 'finding' THEN committed_kind ELSE @kind::text END,
  committed_version = sqlc.narg('version')::integer,
  committed_dashboard_id = sqlc.narg('dashboard_id')::uuid
WHERE id = @id AND status = 'running' AND claim_epoch = @claim_epoch;
