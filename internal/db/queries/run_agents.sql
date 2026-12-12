-- name: RunAgents :many
SELECT run_id, kind, name, coalesce(owner_kind, '')::text AS owner_kind, owner_id, folder_id
FROM run_agents
WHERE run_id = ANY(@run_ids::uuid[]);
