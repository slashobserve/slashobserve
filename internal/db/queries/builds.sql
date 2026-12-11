-- name: InsertAgentRequestBuild :one
WITH next AS (
  UPDATE runs r SET last_output_seq = r.last_output_seq + 1
  WHERE r.id = @agent_request_id::uuid AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer
    AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND ((o.kind = 'version' AND NOT coalesce((o.body ->> 'partial')::boolean, false)) OR (o.kind = 'proposal' AND o.ref_kind = 'proposal')))
    AND NOT EXISTS (SELECT 1 FROM run_outputs x WHERE x.run_id = r.id AND x.kind = 'draft')
    AND (sqlc.narg('dashboard_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM dashboards d WHERE d.id = sqlc.narg('dashboard_id')::uuid))
    AND (sqlc.narg('folder_id')::uuid IS NULL OR EXISTS (SELECT 1 FROM folders f WHERE f.id = sqlc.narg('folder_id')::uuid))
  RETURNING r.id, r.last_output_seq
)
INSERT INTO run_outputs (run_id, seq, kind, ref_kind, ref_id, ref_version, body)
SELECT n.id, n.last_output_seq, 'draft',
  CASE WHEN sqlc.narg('dashboard_id')::uuid IS NOT NULL THEN 'dashboard' END, sqlc.narg('dashboard_id')::uuid, sqlc.narg('base_version')::integer,
  jsonb_build_object('spec', @spec::jsonb, 'planned_panels', @planned_panels::integer, 'summary', @summary::text, 'panels', @panels::integer, 'saves', 1)
    || CASE WHEN sqlc.narg('unverified')::jsonb IS NOT NULL THEN jsonb_build_object('unverified', sqlc.narg('unverified')::jsonb) ELSE '{}'::jsonb END
    || CASE WHEN sqlc.narg('folder_id')::uuid IS NOT NULL THEN jsonb_build_object('folder_id', sqlc.narg('folder_id')::uuid) ELSE '{}'::jsonb END
FROM next n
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
  (SELECT f.id FROM folders f WHERE f.id = (b.body ->> 'folder_id')::uuid) AS folder_id, b.created_at, b.updated_at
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

-- name: DeleteDashboardDrafts :exec
DELETE FROM run_outputs WHERE kind = 'draft' AND ref_kind = 'dashboard' AND ref_id = @id;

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
  UPDATE run_outputs o SET body = o.body || jsonb_build_object('partial', true, 'saved_at', clock_timestamp())
  FROM saved s
  WHERE o.run_id = s.id AND o.kind = 'version' AND o.ref_id = @dashboard_id::uuid AND o.ref_version = @result_version::integer
)
SELECT id FROM saved;

-- name: DeleteStoppedAgentRequestBuild :execrows
DELETE FROM run_outputs b
USING runs r
WHERE b.run_id = @agent_request_id::uuid AND b.kind = 'draft' AND b.body ? 'spec'
  AND r.id = b.run_id AND EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'version' AND coalesce((o.body ->> 'partial')::boolean, false));

-- name: MoveAgentRequestBuild :execrows
WITH moving AS (
  SELECT b.run_id, b.seq FROM run_outputs b
  JOIN runs r ON r.id = b.run_id
  WHERE b.run_id = @from_id::uuid AND b.kind = 'draft' AND b.body ? 'spec'
    AND r.state = ANY(@from_states::text[]) AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'version' AND coalesce((o.body ->> 'partial')::boolean, false))
), next AS (
  UPDATE runs SET last_output_seq = last_output_seq + 1
  WHERE id = @to_id::uuid AND EXISTS (SELECT 1 FROM moving)
  RETURNING id, last_output_seq
)
UPDATE run_outputs b SET run_id = n.id, seq = n.last_output_seq
FROM moving m, next n
WHERE b.run_id = m.run_id AND b.seq = m.seq;

-- name: MarkRunCommitted :execrows
SELECT r.id FROM runs r
WHERE r.id = @id AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch
FOR NO KEY UPDATE;
