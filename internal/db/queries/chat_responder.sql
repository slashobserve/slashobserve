-- name: GetResponderAgent :one
SELECT a.id, a.name, a.kind
FROM (SELECT x.*, CASE
        WHEN x.protocol = 'a2a' THEN 'a2a'
        WHEN x.grant_id IS NOT NULL THEN 'mcp'
        WHEN x.service_account_id IS NOT NULL THEN 'service_account'
        WHEN x.builtin AND x.owner_id IS NULL THEN 'builtin'
        WHEN x.owner_id IS NOT NULL THEN 'saved'
        ELSE 'mcp' END::text AS kind FROM agents x WHERE x.id = @id) a;

-- name: SetChatResponder :exec
UPDATE conversations SET responder_id = sqlc.narg('responder_id')::uuid, responder_ref = sqlc.narg('responder_ref')::jsonb
WHERE id = @id;
