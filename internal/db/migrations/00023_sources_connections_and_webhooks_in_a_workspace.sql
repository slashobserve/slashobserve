-- +goose Up
ALTER TABLE mcp_sources ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE mcp_sources ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE mcp_sources ADD CONSTRAINT mcp_sources_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE mcp_sources DROP CONSTRAINT mcp_sources_uid_key,
    ADD CONSTRAINT mcp_sources_uid_key UNIQUE (workspace_id, uid);
ALTER TABLE mcp_sources ADD CONSTRAINT mcp_sources_workspace_id_id_key UNIQUE (workspace_id, id);
ALTER TABLE mcp_sources ENABLE ROW LEVEL SECURITY;
CREATE POLICY mcp_sources_workspace ON mcp_sources
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE mcp_source_tools ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE mcp_source_tools ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE mcp_source_tools ADD CONSTRAINT mcp_source_tools_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE mcp_source_tools DROP CONSTRAINT mcp_source_tools_source_id_fkey,
    ADD CONSTRAINT mcp_source_tools_source_id_fkey FOREIGN KEY (workspace_id, source_id) REFERENCES mcp_sources (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE mcp_source_tools ENABLE ROW LEVEL SECURITY;
CREATE POLICY mcp_source_tools_workspace ON mcp_source_tools
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE grafana_connections ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE grafana_connections ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE grafana_connections ADD CONSTRAINT grafana_connections_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE grafana_connections ADD CONSTRAINT grafana_connections_workspace_id_id_key UNIQUE (workspace_id, id);
DROP INDEX grafana_connections_created_at_id_idx;
CREATE INDEX grafana_connections_created_at_id_idx ON grafana_connections USING btree (workspace_id, created_at, id);
ALTER TABLE grafana_connections ENABLE ROW LEVEL SECURITY;
CREATE POLICY grafana_connections_workspace ON grafana_connections
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE grafana_syncs ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE grafana_syncs ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE grafana_syncs ADD CONSTRAINT grafana_syncs_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE grafana_syncs ADD CONSTRAINT grafana_syncs_workspace_id_id_key UNIQUE (workspace_id, id);
ALTER TABLE grafana_syncs DROP CONSTRAINT grafana_syncs_connection_id_fkey,
    ADD CONSTRAINT grafana_syncs_connection_id_fkey FOREIGN KEY (workspace_id, connection_id) REFERENCES grafana_connections (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE grafana_syncs ENABLE ROW LEVEL SECURITY;
CREATE POLICY grafana_syncs_workspace ON grafana_syncs
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE grafana_sync_items ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE grafana_sync_items ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE grafana_sync_items ADD CONSTRAINT grafana_sync_items_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE grafana_sync_items DROP CONSTRAINT grafana_sync_items_sync_id_fkey,
    ADD CONSTRAINT grafana_sync_items_sync_id_fkey FOREIGN KEY (workspace_id, sync_id) REFERENCES grafana_syncs (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE grafana_sync_items ENABLE ROW LEVEL SECURITY;
CREATE POLICY grafana_sync_items_workspace ON grafana_sync_items
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE webhooks ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE webhooks ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE webhooks ADD CONSTRAINT webhooks_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE webhooks ADD CONSTRAINT webhooks_workspace_id_id_key UNIQUE (workspace_id, id);
DROP INDEX webhooks_due_idx;
CREATE INDEX webhooks_due_idx ON webhooks USING btree (workspace_id, next_attempt_at) WHERE (disabled_at IS NULL);
ALTER TABLE webhooks ENABLE ROW LEVEL SECURITY;
CREATE POLICY webhooks_workspace ON webhooks
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE webhook_deliveries ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE webhook_deliveries ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE webhook_deliveries ADD CONSTRAINT webhook_deliveries_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE webhook_deliveries DROP CONSTRAINT webhook_deliveries_webhook_id_fkey,
    ADD CONSTRAINT webhook_deliveries_webhook_id_fkey FOREIGN KEY (workspace_id, webhook_id) REFERENCES webhooks (workspace_id, id) ON DELETE CASCADE NOT VALID;
DROP INDEX webhook_deliveries_attempted_idx;
CREATE INDEX webhook_deliveries_attempted_idx ON webhook_deliveries USING btree (workspace_id, attempted_at);
ALTER TABLE webhook_deliveries ENABLE ROW LEVEL SECURITY;
CREATE POLICY webhook_deliveries_workspace ON webhook_deliveries
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE grafana_sync_items VALIDATE CONSTRAINT grafana_sync_items_workspace_id_fkey;
ALTER TABLE grafana_sync_items VALIDATE CONSTRAINT grafana_sync_items_sync_id_fkey;
ALTER TABLE webhook_deliveries VALIDATE CONSTRAINT webhook_deliveries_workspace_id_fkey;
ALTER TABLE webhook_deliveries VALIDATE CONSTRAINT webhook_deliveries_webhook_id_fkey;

-- +goose Down
DROP POLICY webhook_deliveries_workspace ON webhook_deliveries;
ALTER TABLE webhook_deliveries DISABLE ROW LEVEL SECURITY;
DELETE FROM webhook_deliveries WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE webhook_deliveries DROP CONSTRAINT webhook_deliveries_webhook_id_fkey,
    ADD CONSTRAINT webhook_deliveries_webhook_id_fkey FOREIGN KEY (webhook_id) REFERENCES webhooks(id) ON DELETE CASCADE;
DROP INDEX webhook_deliveries_attempted_idx;
ALTER TABLE webhook_deliveries DROP COLUMN workspace_id;
CREATE INDEX webhook_deliveries_attempted_idx ON webhook_deliveries USING btree (attempted_at);

DROP POLICY webhooks_workspace ON webhooks;
ALTER TABLE webhooks DISABLE ROW LEVEL SECURITY;
DELETE FROM webhooks WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DROP INDEX webhooks_due_idx;
ALTER TABLE webhooks DROP CONSTRAINT webhooks_workspace_id_id_key;
ALTER TABLE webhooks DROP COLUMN workspace_id;
CREATE INDEX webhooks_due_idx ON webhooks USING btree (next_attempt_at) WHERE (disabled_at IS NULL);

DROP POLICY grafana_sync_items_workspace ON grafana_sync_items;
ALTER TABLE grafana_sync_items DISABLE ROW LEVEL SECURITY;
DELETE FROM grafana_sync_items WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE grafana_sync_items DROP CONSTRAINT grafana_sync_items_sync_id_fkey,
    ADD CONSTRAINT grafana_sync_items_sync_id_fkey FOREIGN KEY (sync_id) REFERENCES grafana_syncs(id) ON DELETE CASCADE;
ALTER TABLE grafana_sync_items DROP COLUMN workspace_id;

DROP POLICY grafana_syncs_workspace ON grafana_syncs;
ALTER TABLE grafana_syncs DISABLE ROW LEVEL SECURITY;
DELETE FROM grafana_syncs WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE grafana_syncs DROP CONSTRAINT grafana_syncs_connection_id_fkey,
    ADD CONSTRAINT grafana_syncs_connection_id_fkey FOREIGN KEY (connection_id) REFERENCES grafana_connections(id) ON DELETE CASCADE;
ALTER TABLE grafana_syncs DROP CONSTRAINT grafana_syncs_workspace_id_id_key;
ALTER TABLE grafana_syncs DROP COLUMN workspace_id;

DROP POLICY grafana_connections_workspace ON grafana_connections;
ALTER TABLE grafana_connections DISABLE ROW LEVEL SECURITY;
DELETE FROM grafana_connections WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DROP INDEX grafana_connections_created_at_id_idx;
ALTER TABLE grafana_connections DROP CONSTRAINT grafana_connections_workspace_id_id_key;
ALTER TABLE grafana_connections DROP COLUMN workspace_id;
CREATE INDEX grafana_connections_created_at_id_idx ON grafana_connections USING btree (created_at, id);

DROP POLICY mcp_source_tools_workspace ON mcp_source_tools;
ALTER TABLE mcp_source_tools DISABLE ROW LEVEL SECURITY;
DELETE FROM mcp_source_tools WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE mcp_source_tools DROP CONSTRAINT mcp_source_tools_source_id_fkey,
    ADD CONSTRAINT mcp_source_tools_source_id_fkey FOREIGN KEY (source_id) REFERENCES mcp_sources(id) ON DELETE CASCADE;
ALTER TABLE mcp_source_tools DROP COLUMN workspace_id;

DROP POLICY mcp_sources_workspace ON mcp_sources;
ALTER TABLE mcp_sources DISABLE ROW LEVEL SECURITY;
DELETE FROM mcp_sources WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE mcp_sources DROP CONSTRAINT mcp_sources_workspace_id_id_key;
ALTER TABLE mcp_sources DROP CONSTRAINT mcp_sources_uid_key;
ALTER TABLE mcp_sources DROP COLUMN workspace_id;
ALTER TABLE mcp_sources ADD CONSTRAINT mcp_sources_uid_key UNIQUE (uid);
