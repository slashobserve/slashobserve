-- +goose Up
DROP POLICY oauth_requests_workspace ON oauth_requests;
ALTER TABLE oauth_requests DISABLE ROW LEVEL SECURITY;
DROP INDEX oauth_requests_expires_idx;
ALTER TABLE oauth_requests DROP CONSTRAINT oauth_requests_workspace_id_fkey;
ALTER TABLE oauth_requests DROP COLUMN workspace_id;
CREATE INDEX oauth_requests_expires_idx ON oauth_requests USING btree (expires_at);

-- +goose Down
DROP INDEX oauth_requests_expires_idx;
ALTER TABLE oauth_requests ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE oauth_requests ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE oauth_requests ADD CONSTRAINT oauth_requests_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
CREATE INDEX oauth_requests_expires_idx ON oauth_requests USING btree (workspace_id, expires_at);
ALTER TABLE oauth_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY oauth_requests_workspace ON oauth_requests
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
