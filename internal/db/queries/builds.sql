-- name: InsertAgentRequestBuild :one
INSERT INTO run_outputs (run_id, seq, kind, ref_kind, ref_id, ref_version, body)
SELECT r.id, (SELECT coalesce(max(x.seq), 0) + 1 FROM run_outputs x WHERE x.run_id = r.id), 'draft',
  CASE WHEN sqlc.narg('dashboard_id')::uuid IS NOT NULL THEN 'dashboard' END, sqlc.narg('dashboard_id')::uuid, sqlc.narg('base_version')::integer,
  jsonb_build_object('spec', @spec::jsonb, 'planned_panels', @planned_panels::integer, 'summary', @summary::text, 'panels', @panels::integer, 'saves', 1)
    || CASE WHEN sqlc.narg('unverified')::jsonb IS NOT NULL THEN jsonb_build_object('unverified', sqlc.narg('unverified')::jsonb) ELSE '{}'::jsonb END
    || CASE WHEN sqlc.narg('folder_id')::uuid IS NOT NULL THEN jsonb_build_object('folder_id', sqlc.narg('folder_id')::uuid) ELSE '{}'::jsonb END
FROM runs r
WHERE r.id = @agent_request_id::uuid AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer
  AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND ((o.kind = 'version' AND NOT coalesce((o.body ->> 'partial')::boolean, false)) OR (o.kind = 'proposal' AND o.ref_kind = 'proposal')))
ON CONFLICT DO NOTHING
RETURNING (body ->> 'saves')::integer AS saves, (body ->> 'folder_id')::uuid AS folder_id, updated_at;

-- name: UpdateAgentRequestBuild :one
UPDATE run_outputs b
SET body = (b.body - 'base_version' - 'unverified')
    || jsonb_build_object('spec', @spec::jsonb, 'planned_panels', @planned_panels::integer, 'summary', @summary::text, 'panels', @panels::integer,
      'saves', (b.body ->> 'saves')::integer + 1)
    || CASE WHEN sqlc.narg('unverified')::jsonb IS NOT NULL THEN jsonb_build_object('unverified', sqlc.narg('unverified')::jsonb) ELSE '{}'::jsonb END,
  updated_at = clock_timestamp()
FROM runs r
WHERE b.run_id = @agent_request_id::uuid AND b.kind = 'draft' AND b.body ? 'spec'
  AND (b.body ->> 'saves')::integer = @expected_saves::integer AND b.ref_version IS NOT DISTINCT FROM sqlc.narg('expected_base_version')::integer
  AND r.id = b.run_id AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer
  AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND ((o.kind = 'version' AND NOT coalesce((o.body ->> 'partial')::boolean, false)) OR (o.kind = 'proposal' AND o.ref_kind = 'proposal')))
RETURNING (b.body ->> 'saves')::integer AS saves, (b.body ->> 'folder_id')::uuid AS folder_id, b.updated_at;

-- name: AgentRequestBuildHeld :one
SELECT EXISTS (
  SELECT 1 FROM runs r
  WHERE r.id = @agent_request_id::uuid AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer
    AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND ((o.kind = 'version' AND NOT coalesce((o.body ->> 'partial')::boolean, false)) OR (o.kind = 'proposal' AND o.ref_kind = 'proposal')))
)::boolean;

-- name: RebaseAgentRequestBuild :execrows
UPDATE run_outputs b
SET ref_version = @base_version::integer,
  body = (b.body - 'base_version' - 'unverified')
    || jsonb_build_object('spec', @spec::jsonb, 'panels', @panels::integer)
    || CASE WHEN sqlc.narg('unverified')::jsonb IS NOT NULL THEN jsonb_build_object('unverified', sqlc.narg('unverified')::jsonb) ELSE '{}'::jsonb END,
  updated_at = clock_timestamp()
FROM runs r
WHERE b.run_id = @agent_request_id::uuid AND b.kind = 'draft' AND b.body ? 'spec'
  AND (b.body ->> 'saves')::integer = @expected_saves::integer AND b.ref_version = @expected_base_version::integer
  AND r.id = b.run_id AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer;

-- name: GetAgentRequestBuild :one
SELECT b.run_id AS agent_request_id, b.ref_id AS dashboard_id, b.ref_version AS base_version, (b.body -> 'spec')::jsonb AS spec, (b.body -> 'unverified')::jsonb AS unverified,
  coalesce((b.body ->> 'planned_panels')::integer, 0)::integer AS planned_panels, coalesce(b.body ->> 'summary', '')::text AS summary,
  coalesce((b.body ->> 'saves')::integer, 1)::integer AS saves, coalesce((b.body ->> 'panels')::integer, 0)::integer AS panels,
  (b.body ->> 'folder_id')::uuid AS folder_id, b.created_at, b.updated_at
FROM run_outputs b
WHERE b.run_id = @agent_request_id AND b.kind = 'draft' AND b.body ? 'spec';

-- name: GetAgentRequestBuildView :one
SELECT b.run_id AS agent_request_id, b.ref_id AS dashboard_id, b.ref_version AS base_version, (b.body -> 'spec')::jsonb AS spec, (b.body -> 'unverified')::jsonb AS unverified,
  coalesce((b.body ->> 'planned_panels')::integer, 0)::integer AS planned_panels, coalesce(b.body ->> 'summary', '')::text AS summary,
  coalesce((b.body ->> 'saves')::integer, 1)::integer AS saves, coalesce((b.body ->> 'panels')::integer, 0)::integer AS panels,
  b.created_at, b.updated_at,
  r.requested_by_kind, r.requested_by_id, coalesce(r.input ->> 'origin', '')::text AS origin, coalesce(r.input ->> 'origin_client', '')::text AS origin_client
FROM run_outputs b
JOIN runs r ON r.id = b.run_id
WHERE b.run_id = @agent_request_id AND b.kind = 'draft' AND b.body ? 'spec';

-- name: ListAgentRequestBuildState :many
SELECT q.id::uuid AS id, (b.saves IS NOT NULL)::boolean AS held, coalesce(b.saves, 0)::integer AS saves, coalesce(b.panels, 0)::integer AS panels,
  coalesce(b.planned_panels, 0)::integer AS planned_panels, coalesce(b.title, '')::text AS title, b.updated_at,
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
LEFT JOIN LATERAL (
  SELECT (o.body ->> 'saves')::integer AS saves, (o.body ->> 'panels')::integer AS panels, (o.body ->> 'planned_panels')::integer AS planned_panels,
    o.body #>> '{spec,title}' AS title, o.updated_at, o.ref_version AS base_version, o.ref_id AS dashboard_id
  FROM run_outputs o WHERE o.run_id = q.id AND o.kind = 'draft' AND o.body ? 'spec'
) b ON true
LEFT JOIN LATERAL (
  SELECT p.id, p.state,
    (SELECT v.version FROM dashboard_versions v WHERE v.merged_proposal_id = p.id) AS merged_version,
    (p.state = 'discarded' AND p.closed_by_kind = p.author_kind AND p.closed_by_id = p.author_id) AS withdrawn
  FROM proposals p WHERE p.run_id = q.id ORDER BY p.created_at DESC, p.id DESC LIMIT 1
) rp ON true;

-- name: DeleteAgentRequestBuild :execrows
DELETE FROM run_outputs b
USING runs r
WHERE b.run_id = @agent_request_id::uuid AND b.kind = 'draft' AND b.body ? 'spec'
  AND r.id = b.run_id AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer;

-- name: DeleteCommittedAgentRequestBuild :execrows
DELETE FROM run_outputs b
USING runs r
WHERE b.run_id = @agent_request_id::uuid AND b.kind = 'draft' AND b.body ? 'spec'
  AND (b.body ->> 'saves')::integer = @expected_saves::integer AND b.ref_version IS NOT DISTINCT FROM sqlc.narg('expected_base_version')::integer
  AND r.id = b.run_id AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer;

-- name: DeleteExpiredAgentRequestBuilds :execrows
DELETE FROM run_outputs b
USING runs r
WHERE b.kind = 'draft' AND b.body ? 'spec' AND r.id = b.run_id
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
DELETE FROM run_outputs b
USING runs r
WHERE b.run_id = @agent_request_id::uuid AND b.kind = 'draft' AND b.body ? 'spec'
  AND r.id = b.run_id AND EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'version' AND coalesce((o.body ->> 'partial')::boolean, false));

-- name: MoveAgentRequestBuild :execrows
UPDATE run_outputs b
SET run_id = @to_id::uuid, seq = (SELECT coalesce(max(x.seq), 0) + 1 FROM run_outputs x WHERE x.run_id = @to_id::uuid)
FROM runs r
WHERE b.run_id = @from_id::uuid AND b.kind = 'draft' AND b.body ? 'spec'
  AND r.id = b.run_id AND r.state = ANY(@from_states::text[]) AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'version' AND coalesce((o.body ->> 'partial')::boolean, false));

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
