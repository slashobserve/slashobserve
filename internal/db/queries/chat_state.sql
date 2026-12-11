-- name: ChatForState :one
SELECT v.id, v.visibility, v.dashboard_id, v.observation_id, coalesce(r.owner_kind, '')::text AS owner_kind
FROM conversations v
LEFT JOIN chat_rows r ON r.id = v.id
WHERE v.id = @id AND (
  (v.visibility = 'private' AND r.owner_kind = @reader_kind::text AND r.owner_id = @reader_id::uuid)
  OR (v.visibility = 'shared'
    AND CASE v.subject_kind
      WHEN 'dashboard' THEN EXISTS (SELECT 1 FROM dashboards d WHERE d.id = v.dashboard_id AND d.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      WHEN 'observation' THEN EXISTS (SELECT 1 FROM observations o WHERE o.id = v.observation_id AND o.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      WHEN 'proposal' THEN EXISTS (SELECT 1 FROM proposals p JOIN dashboards d ON d.id = p.dashboard_id WHERE p.id = v.proposal_id AND d.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      WHEN 'agent' THEN EXISTS (SELECT 1 FROM agents a WHERE a.id = v.agent_id AND a.owner_id IS NOT NULL AND (@reader_admin::boolean OR (a.owner_kind = @reader_kind::text AND a.owner_id = @reader_id::uuid) OR EXISTS (SELECT 1 FROM observations ao WHERE ao.id = a.observation_id AND ao.folder_id = ANY(sqlc.arg('folders')::uuid[]))))
      ELSE false
    END
    AND (
      EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = v.id AND m.state = 'sent' AND m.author_kind = @reader_kind::text AND m.author_id = @reader_id::uuid)
      OR (@reader_kind::text = 'user' AND EXISTS (
        SELECT 1 FROM messages m CROSS JOIN LATERAL jsonb_array_elements(COALESCE(m.refs -> 'mentions', '[]'::jsonb)) AS e(mention)
        WHERE m.conversation_id = v.id AND m.state = 'sent' AND e.mention ->> 'kind' = 'user' AND e.mention ->> 'id' = @reader_id::text))
      OR EXISTS (SELECT 1 FROM runs t WHERE t.conversation_id = v.id AND t.requested_by_kind = @reader_kind::text AND t.requested_by_id = @reader_id::uuid))));

-- name: ChatStateOf :one
SELECT v.id,
  CASE WHEN v.visibility = 'private' THEN r.pinned_at ELSE pin.pinned_at END::timestamptz AS pinned_at,
  CASE WHEN v.visibility = 'private' THEN r.archived_at ELSE archive.archived_at END::timestamptz AS archived_at,
  seen.read_at::timestamptz AS read_at,
  coalesce(mute.muted, false)::boolean AS muted
FROM conversations v
LEFT JOIN chat_rows r ON r.id = v.id
LEFT JOIN person_state pin ON pin.user_id = @reader_id::uuid AND pin.kind = 'pin' AND pin.target_kind = 'conversation' AND pin.target_id = v.id
LEFT JOIN person_state archive ON archive.user_id = @reader_id::uuid AND archive.kind = 'archive' AND archive.target_kind = 'conversation' AND archive.target_id = v.id
LEFT JOIN person_state seen ON seen.user_id = @reader_id::uuid AND seen.kind = 'read' AND seen.target_kind = 'conversation' AND seen.target_id = v.id
LEFT JOIN person_state mute ON mute.user_id = @reader_id::uuid AND mute.kind = 'mute' AND mute.target_kind = 'conversation' AND mute.target_id = v.id
WHERE v.id = @id;

-- name: SetChatPinForPerson :exec
WITH pinned AS (
  INSERT INTO person_state (user_id, kind, target_kind, target_id, pinned_at)
  SELECT @user_id::uuid, 'pin', 'conversation', @id::uuid, clock_timestamp() WHERE @pinned::boolean
  ON CONFLICT (workspace_id, user_id, kind, target_kind, target_id) DO NOTHING
)
DELETE FROM person_state
WHERE NOT @pinned::boolean AND user_id = @user_id::uuid AND kind = 'pin' AND target_kind = 'conversation' AND target_id = @id::uuid;

-- name: SetChatPinForAgent :exec
UPDATE conversations
SET pinned_at = CASE WHEN @pinned::boolean THEN coalesce(pinned_at, clock_timestamp()) ELSE NULL END
WHERE id = @id;

-- name: SetChatReadForPerson :exec
WITH seen AS (
  INSERT INTO person_state (user_id, kind, target_kind, target_id, read_at)
  SELECT @user_id::uuid, 'read', 'conversation', @id::uuid, clock_timestamp() WHERE @read::boolean
  ON CONFLICT (workspace_id, user_id, kind, target_kind, target_id) DO UPDATE SET read_at = EXCLUDED.read_at, updated_at = clock_timestamp()
)
DELETE FROM person_state
WHERE NOT @read::boolean AND user_id = @user_id::uuid AND kind = 'read' AND target_kind = 'conversation' AND target_id = @id::uuid;

-- name: SetChatMuteForPerson :exec
WITH muted AS (
  INSERT INTO person_state (user_id, kind, target_kind, target_id, muted)
  SELECT @user_id::uuid, 'mute', 'conversation', @id::uuid, true WHERE @muted::boolean
  ON CONFLICT (workspace_id, user_id, kind, target_kind, target_id) DO NOTHING
)
DELETE FROM person_state
WHERE NOT @muted::boolean AND user_id = @user_id::uuid AND kind = 'mute' AND target_kind = 'conversation' AND target_id = @id::uuid;

-- name: SetSharedChatArchiveForPerson :exec
WITH archived AS (
  INSERT INTO person_state (user_id, kind, target_kind, target_id, archived_at)
  SELECT @user_id::uuid, 'archive', 'conversation', @id::uuid, clock_timestamp() WHERE @archived::boolean
  ON CONFLICT (workspace_id, user_id, kind, target_kind, target_id) DO NOTHING
)
DELETE FROM person_state
WHERE NOT @archived::boolean AND user_id = @user_id::uuid AND kind = 'archive' AND target_kind = 'conversation' AND target_id = @id::uuid;

-- name: UnarchiveChat :one
WITH chat AS (
  SELECT x.id, x.owner_kind, x.owner_id FROM chat_rows x WHERE x.id = @id AND x.owner_kind = @owner_kind AND x.owner_id = @owner_id
), restored AS (
  UPDATE chats SET archived_at = NULL
  FROM chat c WHERE chats.id = c.id
  RETURNING chats.id
), restored_for_agent AS (
  UPDATE conversations v SET archived_at = NULL
  FROM chat c JOIN restored a ON a.id = c.id
  WHERE v.id = c.id AND c.owner_kind = 'service_account'
), restored_for_owner AS (
  DELETE FROM person_state p
  USING chat c, restored a
  WHERE a.id = c.id AND c.owner_kind = 'user' AND p.user_id = c.owner_id AND p.kind = 'archive' AND p.target_kind = 'conversation' AND p.target_id = c.id
), turns AS (
  DELETE FROM person_state p
  USING runs r, restored a
  WHERE r.conversation_id = a.id AND r.requested_by_kind = 'user' AND p.user_id = r.requested_by_id AND p.kind = 'archive' AND p.target_kind = 'run' AND p.target_id = r.id
)
SELECT c.id FROM chat c JOIN restored a ON a.id = c.id;
