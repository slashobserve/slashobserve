-- +goose Up
ALTER TABLE datasources
    ADD COLUMN kind text NOT NULL DEFAULT 'query',
    ADD COLUMN description text,
    ADD COLUMN provisioned boolean NOT NULL DEFAULT false,
    ADD COLUMN checked_at timestamp with time zone,
    ADD COLUMN check_ok boolean,
    ADD COLUMN check_message text,
    ADD COLUMN check_failure_kind text;
ALTER TABLE datasources
    ADD CONSTRAINT datasources_kind_check CHECK (kind = ANY (ARRAY['query'::text, 'import'::text, 'tools'::text])),
    ADD CONSTRAINT datasources_description_check CHECK (description IS NULL OR (length(description) >= 1 AND length(description) <= 300)),
    ADD CONSTRAINT datasources_check_check CHECK ((checked_at IS NULL) = (check_ok IS NULL) AND (checked_at IS NOT NULL OR (check_message IS NULL AND check_failure_kind IS NULL))),
    ADD CONSTRAINT datasources_check_failure_kind_check CHECK (check_failure_kind IS NULL OR (check_ok = false AND check_failure_kind = ANY (ARRAY['transient'::text, 'credentials'::text, 'configuration'::text, 'unsupported'::text, 'unknown'::text]))),
    ADD CONSTRAINT datasources_workspace_id_id_kind_key UNIQUE (workspace_id, id, kind);
ALTER TABLE datasources DROP CONSTRAINT datasources_type_check,
    ADD CONSTRAINT datasources_type_check CHECK (
        (kind = 'query' AND type = ANY (ARRAY['prometheus'::text, 'clickhouse'::text, 'loki'::text, 'tempo'::text, 'elasticsearch'::text, 'opensearch'::text]))
        OR (kind = 'import' AND type = 'grafana')
        OR (kind = 'tools' AND type = 'mcp')
    );

ALTER TABLE mcp_source_tools
    ADD COLUMN datasource_id uuid,
    ADD COLUMN datasource_kind text NOT NULL DEFAULT 'tools',
    ADD CONSTRAINT mcp_source_tools_datasource_kind_check CHECK (datasource_kind = 'tools');
ALTER TABLE mcp_source_tools ADD CONSTRAINT mcp_source_tools_datasource_id_fkey FOREIGN KEY (workspace_id, datasource_id, datasource_kind) REFERENCES datasources (workspace_id, id, kind) ON DELETE CASCADE;
CREATE UNIQUE INDEX mcp_source_tools_datasource_name_key ON mcp_source_tools USING btree (datasource_id, name) WHERE (datasource_id IS NOT NULL);

ALTER TABLE grafana_syncs
    ADD COLUMN items jsonb NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN datasource_id uuid,
    ADD COLUMN datasource_kind text NOT NULL DEFAULT 'import',
    ADD CONSTRAINT grafana_syncs_datasource_kind_check CHECK (datasource_kind = 'import');
ALTER TABLE grafana_syncs
    ADD CONSTRAINT grafana_syncs_items_check CHECK (jsonb_typeof(items) = 'array'),
    ADD CONSTRAINT grafana_syncs_datasource_id_fkey FOREIGN KEY (workspace_id, datasource_id, datasource_kind) REFERENCES datasources (workspace_id, id, kind) ON DELETE CASCADE;
CREATE INDEX grafana_syncs_datasource_idx ON grafana_syncs USING btree (datasource_id, started_at DESC, id DESC) WHERE (datasource_id IS NOT NULL);
CREATE UNIQUE INDEX grafana_syncs_datasource_running_idx ON grafana_syncs USING btree (datasource_id) WHERE (datasource_id IS NOT NULL AND state = 'running'::text);

ALTER TABLE model_providers
    ADD COLUMN listed_models jsonb NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN listed_at timestamp with time zone,
    ADD COLUMN list_failure text,
    ADD COLUMN hidden_models text[] NOT NULL DEFAULT '{}'::text[];
ALTER TABLE model_providers ADD CONSTRAINT model_providers_listed_models_check CHECK (jsonb_typeof(listed_models) = 'array');

CREATE TABLE provisioned_files (
    workspace_id uuid NOT NULL REFERENCES workspaces(id) DEFAULT current_setting('slashobserve.workspace_id')::uuid,
    path text NOT NULL,
    kind text NOT NULL,
    dashboard_id uuid,
    content_sha256 text,
    folder_title text,
    applied_by_id uuid,
    last_error text NOT NULL DEFAULT '',
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT provisioned_files_pkey PRIMARY KEY (workspace_id, path, kind),
    CONSTRAINT provisioned_files_kind_check CHECK (kind = ANY (ARRAY['provisioned'::text, 'applied'::text, 'error'::text])),
    CONSTRAINT provisioned_files_dashboard_check CHECK (kind = 'error' OR (dashboard_id IS NOT NULL AND content_sha256 IS NOT NULL)),
    CONSTRAINT provisioned_files_folder_title_check CHECK (kind <> 'provisioned' OR folder_title IS NOT NULL),
    CONSTRAINT provisioned_files_applied_by_check CHECK (kind <> 'applied' OR applied_by_id IS NOT NULL),
    CONSTRAINT provisioned_files_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE
);
CREATE UNIQUE INDEX provisioned_files_dashboard_key ON provisioned_files USING btree (workspace_id, dashboard_id, kind) WHERE (dashboard_id IS NOT NULL);
ALTER TABLE provisioned_files ENABLE ROW LEVEL SECURITY;
CREATE POLICY provisioned_files_workspace ON provisioned_files
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose Down
DROP POLICY provisioned_files_workspace ON provisioned_files;
DROP TABLE provisioned_files;

ALTER TABLE model_providers DROP CONSTRAINT model_providers_listed_models_check;
ALTER TABLE model_providers
    DROP COLUMN hidden_models,
    DROP COLUMN list_failure,
    DROP COLUMN listed_at,
    DROP COLUMN listed_models;

DROP INDEX grafana_syncs_datasource_running_idx;
DROP INDEX grafana_syncs_datasource_idx;
ALTER TABLE grafana_syncs
    DROP CONSTRAINT grafana_syncs_datasource_id_fkey,
    DROP CONSTRAINT grafana_syncs_items_check;
ALTER TABLE grafana_syncs
    DROP COLUMN datasource_kind,
    DROP COLUMN datasource_id,
    DROP COLUMN items;

DROP INDEX mcp_source_tools_datasource_name_key;
ALTER TABLE mcp_source_tools DROP CONSTRAINT mcp_source_tools_datasource_id_fkey;
ALTER TABLE mcp_source_tools
    DROP COLUMN datasource_kind,
    DROP COLUMN datasource_id;

DELETE FROM datasources WHERE kind <> 'query';
ALTER TABLE datasources DROP CONSTRAINT datasources_type_check,
    ADD CONSTRAINT datasources_type_check CHECK ((type = ANY (ARRAY['prometheus'::text, 'clickhouse'::text, 'loki'::text, 'tempo'::text, 'elasticsearch'::text, 'opensearch'::text])));
ALTER TABLE datasources
    DROP CONSTRAINT datasources_workspace_id_id_kind_key,
    DROP CONSTRAINT datasources_check_failure_kind_check,
    DROP CONSTRAINT datasources_check_check,
    DROP CONSTRAINT datasources_description_check,
    DROP CONSTRAINT datasources_kind_check;
ALTER TABLE datasources
    DROP COLUMN check_failure_kind,
    DROP COLUMN check_message,
    DROP COLUMN check_ok,
    DROP COLUMN checked_at,
    DROP COLUMN provisioned,
    DROP COLUMN description,
    DROP COLUMN kind;
