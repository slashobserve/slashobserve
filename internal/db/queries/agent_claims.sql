-- name: InsertRunToken :exec
INSERT INTO run_tokens (token_hash, run_id, attempt, claim_epoch, expires_at, time_limited)
VALUES (@token_hash, @run_id::uuid, @attempt, @claim_epoch::integer, @expires_at, @time_limited);

-- name: GetRunTokenRun :one
SELECT sqlc.embed(r), t.expires_at AS token_expires_at, coalesce(g.mode, x.write_mode, 'direct')::text AS grant_mode,
  coalesce(c.name, s.name, x.name, '')::text AS assignee_name, coalesce(x.role, '')::text AS agent_role
FROM run_tokens t
JOIN run_rows r ON r.id = t.run_id
LEFT JOIN oauth_grants g ON r.assigned_kind = 'grant' AND g.id = r.assigned_id
LEFT JOIN oauth_clients c ON c.id = g.client_id
LEFT JOIN service_accounts s ON r.assigned_kind = 'service_account' AND s.id = r.assigned_id
LEFT JOIN agents x ON r.assigned_kind = 'a2a' AND x.id = r.assigned_id
WHERE t.token_hash = @token_hash
  AND (r.assigned_kind <> 'grant' OR (g.id IS NOT NULL AND oauth_grant_live(g)))
  AND t.attempt = r.attempts
  AND t.claim_epoch = r.claim_epoch
  AND r.state = 'running'
  AND r.lease_until > clock_timestamp()
  AND t.expires_at > clock_timestamp();

-- name: GetRunTokenDeadline :one
SELECT max(expires_at)::timestamptz AS deadline, COALESCE(bool_or(time_limited), false)::boolean AS time_limited FROM run_tokens
WHERE run_id = @run_id::uuid AND attempt = @attempt AND claim_epoch = @claim_epoch::integer;

-- name: RenewRunTokens :exec
UPDATE run_tokens SET expires_at = @expires_at
WHERE run_id = @run_id::uuid AND attempt = @attempt AND claim_epoch = @claim_epoch::integer;

-- name: DeleteRunTokens :exec
DELETE FROM run_tokens WHERE run_id = @run_id::uuid;

-- name: PruneRunTokens :execrows
DELETE FROM run_tokens WHERE expires_at < clock_timestamp();

-- name: GetClaimedRun :one
SELECT r.* FROM run_rows r
WHERE r.id = @id AND r.attempts = @attempts AND r.state <> 'queued'
  AND (@claim_epoch::integer = 0 OR r.claim_epoch = @claim_epoch::integer)
  AND EXISTS (SELECT 1 FROM run_events e WHERE e.run_id = r.id AND e.kind = 'state' AND e.data ->> 'claimed_by' = @claimed_by::text AND (e.data ->> 'claim_epoch')::integer = r.claim_epoch);

-- name: TouchAgentWorker :exec
INSERT INTO agent_workers (id, principal_kind, principal_id, client, seen_at)
VALUES (@id, @principal_kind, sqlc.narg('principal_id'), @client, clock_timestamp())
ON CONFLICT (id) DO UPDATE SET client = EXCLUDED.client, seen_at = EXCLUDED.seen_at;

-- name: PruneAgentWorkers :execrows
DELETE FROM agent_workers w
WHERE (w.principal_kind = 'grant' AND NOT EXISTS (SELECT 1 FROM oauth_grants g WHERE g.id = w.principal_id AND oauth_grant_live(g)))
   OR (w.principal_kind = 'service_account' AND NOT EXISTS (SELECT 1 FROM service_accounts s WHERE s.id = w.principal_id));

-- name: ListHeldRuns :many
SELECT r.* FROM run_rows r
WHERE r.state IN ('running', 'canceling') AND EXISTS (SELECT 1 FROM run_events e WHERE e.run_id = r.id AND e.kind = 'state' AND e.data ->> 'claimed_by' = @claimed_by::text AND (e.data ->> 'claim_epoch')::integer = r.claim_epoch);

-- name: A2AAgentTakesRuns :one
SELECT EXISTS (SELECT 1 FROM agents WHERE id = @id AND protocol = 'a2a' AND state <> 'unreachable')::boolean AS takes;
