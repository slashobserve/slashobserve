-- +goose Up
ALTER TABLE conversations ADD COLUMN pinned_at timestamptz, ADD COLUMN archived_at timestamptz;

UPDATE conversations v SET pinned_at = c.pinned_at, archived_at = c.archived_at
FROM chats c
WHERE c.workspace_id = v.workspace_id AND c.id = v.id AND v.visibility = 'private' AND v.owner_kind = 'agent'
  AND (c.pinned_at IS NOT NULL OR c.archived_at IS NOT NULL);

CREATE OR REPLACE VIEW chat_rows WITH (security_invoker = true) AS
SELECT v.id, 'user'::text AS owner_kind, v.owner_id, v.title, v.dashboard_id, v.observation_id,
    pin.pinned_at::timestamptz AS pinned_at, archive.archived_at::timestamptz AS archived_at,
    v.created_at, v.last_message_at AS last_turn_at, v.scope, v.workspace_id
FROM conversations v
LEFT JOIN person_state pin ON pin.workspace_id = v.workspace_id AND pin.user_id = v.owner_id AND pin.kind = 'pin' AND pin.target_kind = 'conversation' AND pin.target_id = v.id
LEFT JOIN person_state archive ON archive.workspace_id = v.workspace_id AND archive.user_id = v.owner_id AND archive.kind = 'archive' AND archive.target_kind = 'conversation' AND archive.target_id = v.id
WHERE v.visibility = 'private' AND v.owner_kind = 'person'
UNION ALL
SELECT v.id, 'service_account'::text, a.service_account_id, v.title, v.dashboard_id, v.observation_id,
    v.pinned_at, v.archived_at,
    v.created_at, v.last_message_at, v.scope, v.workspace_id
FROM conversations v
JOIN agents a ON a.workspace_id = v.workspace_id AND a.id = v.owner_id
WHERE v.visibility = 'private' AND v.owner_kind = 'agent' AND NOT a.builtin AND a.service_account_id IS NOT NULL;

-- +goose Down
CREATE OR REPLACE VIEW chat_rows WITH (security_invoker = true) AS
SELECT v.id, 'user'::text AS owner_kind, v.owner_id, v.title, v.dashboard_id, v.observation_id,
    pin.pinned_at::timestamptz AS pinned_at, archive.archived_at::timestamptz AS archived_at,
    v.created_at, v.last_message_at AS last_turn_at, v.scope, v.workspace_id
FROM conversations v
LEFT JOIN person_state pin ON pin.workspace_id = v.workspace_id AND pin.user_id = v.owner_id AND pin.kind = 'pin' AND pin.target_kind = 'conversation' AND pin.target_id = v.id
LEFT JOIN person_state archive ON archive.workspace_id = v.workspace_id AND archive.user_id = v.owner_id AND archive.kind = 'archive' AND archive.target_kind = 'conversation' AND archive.target_id = v.id
WHERE v.visibility = 'private' AND v.owner_kind = 'person'
UNION ALL
SELECT v.id, 'service_account'::text, a.service_account_id, v.title, v.dashboard_id, v.observation_id,
    c.pinned_at, c.archived_at,
    v.created_at, v.last_message_at, v.scope, v.workspace_id
FROM conversations v
JOIN agents a ON a.workspace_id = v.workspace_id AND a.id = v.owner_id
LEFT JOIN chats c ON c.workspace_id = v.workspace_id AND c.id = v.id
WHERE v.visibility = 'private' AND v.owner_kind = 'agent' AND NOT a.builtin AND a.service_account_id IS NOT NULL;

ALTER TABLE conversations DROP COLUMN archived_at, DROP COLUMN pinned_at;
