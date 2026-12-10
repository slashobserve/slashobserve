-- +goose Up
ALTER TABLE grafana_syncs DROP CONSTRAINT grafana_syncs_connection_id_fkey;
ALTER TABLE mcp_source_tools DROP CONSTRAINT mcp_source_tools_source_id_fkey;
ALTER TABLE mcp_source_tools DROP CONSTRAINT mcp_source_tools_pkey;
DROP INDEX mcp_source_tools_datasource_name_key;
ALTER TABLE mcp_source_tools
    ALTER COLUMN datasource_id SET NOT NULL,
    ALTER COLUMN source_id DROP NOT NULL;
ALTER TABLE mcp_source_tools ADD CONSTRAINT mcp_source_tools_pkey PRIMARY KEY (datasource_id, name);

-- +goose Down
UPDATE mcp_source_tools SET source_id = datasource_id WHERE source_id IS NULL;
DELETE FROM mcp_source_tools t WHERE NOT EXISTS (SELECT 1 FROM mcp_sources s WHERE s.workspace_id = t.workspace_id AND s.id = t.source_id);
ALTER TABLE mcp_source_tools DROP CONSTRAINT mcp_source_tools_pkey;
ALTER TABLE mcp_source_tools
    ALTER COLUMN source_id SET NOT NULL,
    ALTER COLUMN datasource_id DROP NOT NULL;
ALTER TABLE mcp_source_tools ADD CONSTRAINT mcp_source_tools_pkey PRIMARY KEY (source_id, name);
ALTER TABLE mcp_source_tools ADD CONSTRAINT mcp_source_tools_source_id_fkey FOREIGN KEY (workspace_id, source_id) REFERENCES mcp_sources (workspace_id, id) ON DELETE CASCADE;
CREATE UNIQUE INDEX mcp_source_tools_datasource_name_key ON mcp_source_tools USING btree (datasource_id, name) WHERE (datasource_id IS NOT NULL);
DELETE FROM grafana_syncs s WHERE NOT EXISTS (SELECT 1 FROM grafana_connections c WHERE c.workspace_id = s.workspace_id AND c.id = s.connection_id);
ALTER TABLE grafana_syncs ADD CONSTRAINT grafana_syncs_connection_id_fkey FOREIGN KEY (workspace_id, connection_id) REFERENCES grafana_connections (workspace_id, id) ON DELETE CASCADE;
