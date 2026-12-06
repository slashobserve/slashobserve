-- name: LockActiveUser :one
SELECT name FROM users WHERE id = @id AND deactivated_at IS NULL FOR UPDATE;

-- name: DeleteExpiredCLILoginRequests :exec
DELETE FROM cli_login_requests WHERE expires_at <= now();

-- name: CreateCLILoginRequest :one
INSERT INTO cli_login_requests (user_id, redirect_uri, state, code_challenge, label, browser_hash, expires_at)
SELECT @user_id, @redirect_uri, @state, @code_challenge, @label, @browser_hash, now() + make_interval(secs => @ttl_seconds::double precision)
WHERE (SELECT count(*) FROM cli_login_requests WHERE user_id = @user_id AND code_hash IS NULL AND expires_at > now()) < @max_pending::bigint
RETURNING id;

-- name: GetCLILoginRequest :one
SELECT id, user_id, redirect_uri, label, browser_hash, expires_at FROM cli_login_requests
WHERE id = @id AND code_hash IS NULL AND expires_at > now();

-- name: ApproveCLILoginRequest :one
UPDATE cli_login_requests SET code_hash = @code_hash, expires_at = now() + make_interval(secs => @ttl_seconds::double precision)
WHERE id = @id AND user_id = @user_id AND browser_hash = @browser_hash AND code_hash IS NULL AND expires_at > now()
RETURNING redirect_uri, state;

-- name: DenyCLILoginRequest :one
DELETE FROM cli_login_requests
WHERE id = @id AND user_id = @user_id AND browser_hash = @browser_hash AND code_hash IS NULL AND expires_at > now()
RETURNING redirect_uri, state;

-- name: ConsumeCLILoginCode :one
DELETE FROM cli_login_requests WHERE code_hash = @code_hash
RETURNING user_id, redirect_uri, code_challenge, label, expires_at > now() AS live;

-- name: EndOldestCLISessions :exec
DELETE FROM sessions WHERE id IN (
    SELECT s.id FROM sessions s WHERE s.user_id = @user_id AND s.kind = 'cli' AND s.expires_at > now()
    ORDER BY s.created_at DESC, s.id DESC OFFSET @keep::integer
);

-- name: CreateCLISession :one
INSERT INTO sessions (token_hash, user_id, expires_at, kind, label) VALUES (@token_hash, @user_id, @expires_at, 'cli', @label)
RETURNING id, expires_at;

-- name: ListCLISessions :many
SELECT id, label, created_at, expires_at FROM sessions
WHERE user_id = @user_id AND kind = 'cli' AND expires_at > now()
ORDER BY created_at DESC, id DESC;

-- name: EndCLISession :one
DELETE FROM sessions WHERE id = @id AND user_id = @user_id AND kind = 'cli'
RETURNING label;
