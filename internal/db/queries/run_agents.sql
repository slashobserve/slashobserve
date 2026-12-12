-- name: RunAgents :many
SELECT run_id, kind, name FROM run_agents WHERE run_id = ANY(@run_ids::uuid[]);
