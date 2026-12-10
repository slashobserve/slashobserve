-- +goose Up
INSERT INTO login_states (kind, state_hash, data, expires_at)
SELECT 'oidc', state_hash, jsonb_build_object('nonce', nonce, 'code_verifier', code_verifier, 'return_to', return_to), expires_at
FROM oidc_login_states
WHERE expires_at > now()
ON CONFLICT DO NOTHING;

INSERT INTO login_states (id, kind, client_id, redirect_uri, code_challenge, browser_hash, data, expires_at)
SELECT id, 'oauth', client_id, redirect_uri, code_challenge, browser_hash, jsonb_strip_nulls(jsonb_build_object('state', state, 'resource', resource)), expires_at
FROM oauth_requests
WHERE expires_at > now()
ON CONFLICT DO NOTHING;

INSERT INTO login_states (id, kind, user_id, redirect_uri, code_challenge, browser_hash, code_hash, data, expires_at)
SELECT id, 'cli', user_id, redirect_uri, code_challenge, browser_hash, code_hash, jsonb_strip_nulls(jsonb_build_object('state', state, 'label', label)), expires_at
FROM cli_login_requests
WHERE expires_at > now()
ON CONFLICT DO NOTHING;

INSERT INTO presence (id, kind, version, started_at, seen_at)
SELECT id, 'server', version, started_at, seen_at
FROM server_instances
ON CONFLICT DO NOTHING;

INSERT INTO presence (id, kind, principal_kind, principal_id, client, started_at, seen_at)
SELECT id, 'worker', principal_kind, principal_id, client, seen_at, seen_at
FROM agent_workers
ON CONFLICT DO NOTHING;

INSERT INTO jobs (name, every_seconds, next_run_at, state)
SELECT 'audit_export', 600, now(),
       jsonb_build_object('xid', xid::text, 'seq', seq, 'occurred_at', occurred_at, 'updated_at', updated_at)
FROM audit_export_cursor
ON CONFLICT (name) DO UPDATE SET state = EXCLUDED.state
WHERE jobs.state = '{}'::jsonb;

-- +goose Down
DELETE FROM login_states;
DELETE FROM presence;
UPDATE jobs SET state = '{}'::jsonb WHERE name = 'audit_export';
