-- name: ChatReadableBy :one
SELECT EXISTS (
  SELECT 1 FROM chats c
  WHERE c.id = @chat_id AND c.archived_at IS NULL
    AND (@admin::bool OR (c.owner_kind = 'user' AND c.owner_id = @user_id))
)::bool;

-- name: PinnableEvidence :one
SELECT EXISTS (
  SELECT 1 FROM agent_requests r
  JOIN chats c ON c.id = r.chat_id
  JOIN findings f ON f.agent_request_id = r.id
  WHERE r.id = @agent_request_id AND c.id = @chat_id AND c.archived_at IS NULL
    AND c.owner_kind = 'user' AND c.owner_id = @user_id
    AND r.requested_by_kind = 'user' AND r.requested_by_id = @user_id
    AND EXISTS (SELECT 1 FROM jsonb_array_elements(f.evidence) e WHERE e->>'id' = @evidence_id::text)
)::bool;

-- name: PinnableDashboardVersion :one
SELECT d.title
FROM dashboard_versions v
JOIN dashboards d ON d.id = v.dashboard_id
WHERE v.dashboard_id = @dashboard_id AND v.version = @version
  AND v.author_kind = 'user' AND v.author_id = @user_id
  AND d.folder_id = ANY(@folders::uuid[]);

-- name: PinnableObservationBlock :one
SELECT o.title
FROM observation_blocks b
JOIN observations o ON o.id = b.observation_id
WHERE b.id = @block_id AND b.observation_id = @observation_id AND b.kind = 'panel'
  AND b.created_by_kind = 'user' AND b.created_by_id = @user_id
  AND o.folder_id = ANY(@folders::uuid[]);

-- name: InsertEvidencePin :one
INSERT INTO evidence_pins (chat_id, agent_request_id, evidence_id, dashboard_id, dashboard_version, observation_id, block_id, pinned_by_id)
VALUES (@chat_id, @agent_request_id, @evidence_id, sqlc.narg('dashboard_id'), sqlc.narg('dashboard_version'), sqlc.narg('observation_id'), sqlc.narg('block_id'), @pinned_by_id)
RETURNING id, pinned_at;

-- name: ListChatEvidencePins :many
SELECT p.id, p.agent_request_id, p.evidence_id, p.dashboard_id, p.dashboard_version, p.observation_id, p.block_id,
  p.pinned_by_id, u.name AS pinned_by_name, p.pinned_at,
  coalesce(d.title, o.title)::text AS target_title
FROM evidence_pins p
JOIN users u ON u.id = p.pinned_by_id
LEFT JOIN dashboards d ON d.id = p.dashboard_id AND d.folder_id = ANY(@folders::uuid[])
LEFT JOIN observations o ON o.id = p.observation_id AND o.folder_id = ANY(@folders::uuid[])
LEFT JOIN observation_blocks b ON b.id = p.block_id
WHERE p.chat_id = @chat_id
  AND (
    d.id IS NOT NULL
    OR (o.id IS NOT NULL AND (b.state = 'live' OR (b.created_by_kind = 'user' AND b.created_by_id = @user_id) OR o.folder_id = ANY(@editable::uuid[])))
  )
ORDER BY p.pinned_at, p.id
LIMIT @row_limit;
