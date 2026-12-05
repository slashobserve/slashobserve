-- +goose Up
ALTER TABLE datasources ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE datasources ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE datasources ADD CONSTRAINT datasources_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE datasources DROP CONSTRAINT datasources_uid_key,
    ADD CONSTRAINT datasources_uid_key UNIQUE (workspace_id, uid);
ALTER TABLE datasources ADD CONSTRAINT datasources_workspace_id_id_key UNIQUE (workspace_id, id);
ALTER TABLE datasources ENABLE ROW LEVEL SECURITY;
CREATE POLICY datasources_workspace ON datasources
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE datasource_access_requests ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE datasource_access_requests ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE datasource_access_requests ADD CONSTRAINT datasource_access_requests_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE datasource_access_requests DROP CONSTRAINT datasource_access_requests_datasource_id_fkey,
    ADD CONSTRAINT datasource_access_requests_datasource_id_fkey FOREIGN KEY (workspace_id, datasource_id) REFERENCES datasources (workspace_id, id) ON DELETE CASCADE;
DROP INDEX datasource_access_requests_requester_idx;
CREATE INDEX datasource_access_requests_requester_idx ON datasource_access_requests USING btree (workspace_id, requester_id);
ALTER TABLE datasource_access_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY datasource_access_requests_workspace ON datasource_access_requests
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE outbound_domains ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE outbound_domains ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE outbound_domains ADD CONSTRAINT outbound_domains_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE outbound_domains DROP CONSTRAINT outbound_domains_pkey,
    ADD CONSTRAINT outbound_domains_pkey PRIMARY KEY (workspace_id, domain);
ALTER TABLE outbound_domains ENABLE ROW LEVEL SECURITY;
CREATE POLICY outbound_domains_workspace ON outbound_domains
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

DELETE FROM draft_query_spend WHERE principal_key ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}:';
ALTER TABLE draft_query_spend ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE draft_query_spend ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE draft_query_spend ADD CONSTRAINT draft_query_spend_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE draft_query_spend DROP CONSTRAINT draft_query_spend_pkey,
    ADD CONSTRAINT draft_query_spend_pkey PRIMARY KEY (workspace_id, principal_key, window_start);
ALTER TABLE draft_query_spend ENABLE ROW LEVEL SECURITY;
CREATE POLICY draft_query_spend_workspace ON draft_query_spend
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose Down
DROP POLICY draft_query_spend_workspace ON draft_query_spend;
ALTER TABLE draft_query_spend DISABLE ROW LEVEL SECURITY;
DELETE FROM draft_query_spend WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE draft_query_spend DROP CONSTRAINT draft_query_spend_pkey;
ALTER TABLE draft_query_spend DROP COLUMN workspace_id;
ALTER TABLE draft_query_spend ADD CONSTRAINT draft_query_spend_pkey PRIMARY KEY (principal_key, window_start);

DROP POLICY outbound_domains_workspace ON outbound_domains;
ALTER TABLE outbound_domains DISABLE ROW LEVEL SECURITY;
DELETE FROM outbound_domains WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE outbound_domains DROP CONSTRAINT outbound_domains_pkey;
ALTER TABLE outbound_domains DROP COLUMN workspace_id;
ALTER TABLE outbound_domains ADD CONSTRAINT outbound_domains_pkey PRIMARY KEY (domain);

DROP POLICY datasource_access_requests_workspace ON datasource_access_requests;
ALTER TABLE datasource_access_requests DISABLE ROW LEVEL SECURITY;
DELETE FROM datasource_access_requests WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DROP INDEX datasource_access_requests_requester_idx;
CREATE INDEX datasource_access_requests_requester_idx ON datasource_access_requests USING btree (requester_id);
ALTER TABLE datasource_access_requests DROP CONSTRAINT datasource_access_requests_datasource_id_fkey,
    ADD CONSTRAINT datasource_access_requests_datasource_id_fkey FOREIGN KEY (datasource_id) REFERENCES datasources(id) ON DELETE CASCADE;
ALTER TABLE datasource_access_requests DROP COLUMN workspace_id;

DROP POLICY datasources_workspace ON datasources;
ALTER TABLE datasources DISABLE ROW LEVEL SECURITY;
DELETE FROM datasources WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE datasources DROP CONSTRAINT datasources_workspace_id_id_key;
ALTER TABLE datasources DROP CONSTRAINT datasources_uid_key;
ALTER TABLE datasources DROP COLUMN workspace_id;
ALTER TABLE datasources ADD CONSTRAINT datasources_uid_key UNIQUE (uid);
