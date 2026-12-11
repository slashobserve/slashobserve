-- name: InsertAgentDraft :one
WITH made AS (
  INSERT INTO runs (kind, intent, agent_id, requested_by_kind, requested_by_id, requested_by_name, origin, state, started_at, finished_at, usage, last_output_seq)
  VALUES ('draft', 'ask', (SELECT a.id FROM agents a WHERE a.builtin AND a.owner_id IS NULL), @requested_by_kind::text, @requested_by_id::uuid, @requested_by_name::text,
    'system', 'succeeded', clock_timestamp(), clock_timestamp(), sqlc.narg('usage')::jsonb, 1)
  RETURNING id
)
INSERT INTO run_outputs (run_id, seq, kind, ref_kind, ref_id, ref_version, body)
SELECT made.id, 1, 'draft', CASE WHEN sqlc.narg('agent_id')::uuid IS NOT NULL THEN 'saved_agent' END, sqlc.narg('agent_id')::uuid, sqlc.narg('base_version')::integer, @body::jsonb
FROM made
RETURNING run_id;

-- name: GetAgentDraft :one
SELECT o.run_id, o.ref_id AS agent_id, o.ref_version AS base_version, o.body, o.created_at, o.updated_at
FROM run_outputs o
JOIN runs r ON r.id = o.run_id
WHERE o.run_id = @run_id AND o.kind = 'draft' AND o.body ? 'agent' AND r.kind = 'draft'
  AND r.requested_by_kind = @requested_by_kind::text AND r.requested_by_id = @requested_by_id::uuid;

-- name: UpdateAgentDraft :execrows
UPDATE run_outputs
SET body = @body::jsonb, updated_at = clock_timestamp()
WHERE run_id = @run_id AND kind = 'draft' AND body ? 'agent' AND updated_at = @expected_updated_at::timestamptz;

-- name: DeleteAgentDrafts :execrows
DELETE FROM runs r
WHERE r.kind = 'draft'
  AND EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'draft' AND o.ref_kind = 'saved_agent' AND o.ref_id = @agent_id::uuid);
