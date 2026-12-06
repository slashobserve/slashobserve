-- +goose Up
ALTER TABLE oauth_requests ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE oauth_requests ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE oauth_requests ADD CONSTRAINT oauth_requests_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE oauth_codes ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE oauth_codes ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE oauth_codes ADD CONSTRAINT oauth_codes_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE oauth_grants ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE oauth_grants ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE oauth_grants ADD CONSTRAINT oauth_grants_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE oauth_tokens ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE oauth_tokens ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE oauth_tokens ADD CONSTRAINT oauth_tokens_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);

ALTER TABLE oauth_grants ADD CONSTRAINT oauth_grants_workspace_id_id_key UNIQUE (workspace_id, id);

ALTER TABLE oauth_codes DROP CONSTRAINT oauth_codes_grant_id_fkey,
    ADD CONSTRAINT oauth_codes_grant_id_fkey FOREIGN KEY (workspace_id, grant_id) REFERENCES oauth_grants (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE oauth_tokens DROP CONSTRAINT oauth_tokens_grant_id_fkey,
    ADD CONSTRAINT oauth_tokens_grant_id_fkey FOREIGN KEY (workspace_id, grant_id) REFERENCES oauth_grants (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE thread_mentions DROP CONSTRAINT thread_mentions_agent_grant_id_fkey,
    ADD CONSTRAINT thread_mentions_agent_grant_id_fkey FOREIGN KEY (workspace_id, agent_grant_id) REFERENCES oauth_grants (workspace_id, id) ON DELETE CASCADE;

DROP INDEX oauth_grants_live_idx;
CREATE UNIQUE INDEX oauth_grants_live_idx ON oauth_grants USING btree (workspace_id, client_id, user_id) WHERE revoked_at IS NULL;
DROP INDEX oauth_grants_created_idx;
CREATE INDEX oauth_grants_created_idx ON oauth_grants USING btree (workspace_id, created_at DESC, id DESC);
DROP INDEX oauth_codes_expires_idx;
CREATE INDEX oauth_codes_expires_idx ON oauth_codes USING btree (workspace_id, expires_at);
DROP INDEX oauth_requests_expires_idx;
CREATE INDEX oauth_requests_expires_idx ON oauth_requests USING btree (workspace_id, expires_at);
DROP INDEX oauth_tokens_expires_idx;
CREATE INDEX oauth_tokens_expires_idx ON oauth_tokens USING btree (workspace_id, expires_at);

ALTER TABLE oauth_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY oauth_requests_workspace ON oauth_requests
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE oauth_codes ENABLE ROW LEVEL SECURITY;
CREATE POLICY oauth_codes_workspace ON oauth_codes
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE oauth_grants ENABLE ROW LEVEL SECURITY;
CREATE POLICY oauth_grants_workspace ON oauth_grants
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE oauth_tokens ENABLE ROW LEVEL SECURITY;
CREATE POLICY oauth_tokens_workspace ON oauth_tokens
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose Down
DELETE FROM oauth_tokens WHERE workspace_id <> '00000000-0000-0000-0000-000000000001'::uuid;
DELETE FROM oauth_codes WHERE workspace_id <> '00000000-0000-0000-0000-000000000001'::uuid;
DELETE FROM oauth_requests WHERE workspace_id <> '00000000-0000-0000-0000-000000000001'::uuid;
DELETE FROM oauth_grants WHERE workspace_id <> '00000000-0000-0000-0000-000000000001'::uuid;

DROP POLICY oauth_tokens_workspace ON oauth_tokens;
ALTER TABLE oauth_tokens DISABLE ROW LEVEL SECURITY;
DROP POLICY oauth_grants_workspace ON oauth_grants;
ALTER TABLE oauth_grants DISABLE ROW LEVEL SECURITY;
DROP POLICY oauth_codes_workspace ON oauth_codes;
ALTER TABLE oauth_codes DISABLE ROW LEVEL SECURITY;
DROP POLICY oauth_requests_workspace ON oauth_requests;
ALTER TABLE oauth_requests DISABLE ROW LEVEL SECURITY;

DROP INDEX oauth_tokens_expires_idx;
CREATE INDEX oauth_tokens_expires_idx ON oauth_tokens USING btree (expires_at);
DROP INDEX oauth_requests_expires_idx;
CREATE INDEX oauth_requests_expires_idx ON oauth_requests USING btree (expires_at);
DROP INDEX oauth_codes_expires_idx;
CREATE INDEX oauth_codes_expires_idx ON oauth_codes USING btree (expires_at);
DROP INDEX oauth_grants_created_idx;
CREATE INDEX oauth_grants_created_idx ON oauth_grants USING btree (created_at DESC, id DESC);
DROP INDEX oauth_grants_live_idx;
CREATE UNIQUE INDEX oauth_grants_live_idx ON oauth_grants USING btree (client_id, user_id) WHERE revoked_at IS NULL;

ALTER TABLE thread_mentions DROP CONSTRAINT thread_mentions_agent_grant_id_fkey,
    ADD CONSTRAINT thread_mentions_agent_grant_id_fkey FOREIGN KEY (agent_grant_id) REFERENCES oauth_grants(id) ON DELETE CASCADE;
ALTER TABLE oauth_tokens DROP CONSTRAINT oauth_tokens_grant_id_fkey,
    ADD CONSTRAINT oauth_tokens_grant_id_fkey FOREIGN KEY (grant_id) REFERENCES oauth_grants(id) ON DELETE CASCADE;
ALTER TABLE oauth_codes DROP CONSTRAINT oauth_codes_grant_id_fkey,
    ADD CONSTRAINT oauth_codes_grant_id_fkey FOREIGN KEY (grant_id) REFERENCES oauth_grants(id) ON DELETE CASCADE;

ALTER TABLE oauth_grants DROP CONSTRAINT oauth_grants_workspace_id_id_key;

ALTER TABLE oauth_tokens DROP CONSTRAINT oauth_tokens_workspace_id_fkey;
ALTER TABLE oauth_tokens DROP COLUMN workspace_id;
ALTER TABLE oauth_grants DROP CONSTRAINT oauth_grants_workspace_id_fkey;
ALTER TABLE oauth_grants DROP COLUMN workspace_id;
ALTER TABLE oauth_codes DROP CONSTRAINT oauth_codes_workspace_id_fkey;
ALTER TABLE oauth_codes DROP COLUMN workspace_id;
ALTER TABLE oauth_requests DROP CONSTRAINT oauth_requests_workspace_id_fkey;
ALTER TABLE oauth_requests DROP COLUMN workspace_id;
