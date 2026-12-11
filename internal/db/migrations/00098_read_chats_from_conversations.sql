-- +goose Up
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

UPDATE conversations v SET last_message_at = c.last_turn_at
FROM chats c
WHERE c.workspace_id = v.workspace_id AND c.id = v.id AND v.visibility = 'private' AND v.last_message_at < c.last_turn_at;

-- +goose Down
CREATE OR REPLACE VIEW chat_rows WITH (security_invoker = true) AS
SELECT c.id, c.owner_kind, c.owner_id, c.title, c.dashboard_id, c.observation_id,
    (CASE WHEN c.owner_kind = 'user' THEN pin.pinned_at ELSE c.pinned_at END)::timestamptz AS pinned_at,
    (CASE WHEN c.owner_kind = 'user' THEN archive.archived_at ELSE c.archived_at END)::timestamptz AS archived_at,
    c.created_at, c.last_turn_at, c.scope, c.workspace_id
FROM chats c
LEFT JOIN person_state pin ON pin.user_id = c.owner_id AND pin.kind = 'pin' AND pin.target_kind = 'conversation' AND pin.target_id = c.id
LEFT JOIN person_state archive ON archive.user_id = c.owner_id AND archive.kind = 'archive' AND archive.target_kind = 'conversation' AND archive.target_id = c.id;
