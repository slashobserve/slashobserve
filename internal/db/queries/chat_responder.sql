-- name: GetResponderAgent :one
SELECT a.id, a.name, a.kind,
  (CASE a.kind
    WHEN 'builtin' THEN true
    WHEN 'service_account' THEN coalesce(sa.takes_runs, false)
    WHEN 'mcp' THEN coalesce(g.user_id = @caller_id::uuid AND oauth_grant_live(g), false)
    WHEN 'a2a' THEN true
    ELSE @sees_all::boolean OR (a.owner_kind = @caller_kind::text AND a.owner_id = @caller_id::uuid) OR coalesce(o.folder_id = ANY(sqlc.arg('folders')::uuid[]), false)
  END)::boolean AS choosable
FROM (SELECT x.*, CASE
        WHEN x.protocol = 'a2a' THEN 'a2a'
        WHEN x.grant_id IS NOT NULL THEN 'mcp'
        WHEN x.service_account_id IS NOT NULL THEN 'service_account'
        WHEN x.builtin AND x.owner_id IS NULL THEN 'builtin'
        WHEN x.owner_id IS NOT NULL THEN 'saved'
        ELSE 'mcp' END::text AS kind FROM agents x WHERE x.id = @id) a
LEFT JOIN observations o ON o.id = a.observation_id
LEFT JOIN oauth_grants g ON g.id = a.grant_id
LEFT JOIN service_accounts sa ON sa.id = a.service_account_id;

-- name: SetChatResponder :exec
UPDATE conversations SET responder_id = sqlc.narg('responder_id')::uuid, responder_ref = sqlc.narg('responder_ref')::jsonb
WHERE id = @id;
