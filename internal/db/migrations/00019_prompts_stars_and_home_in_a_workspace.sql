-- +goose Up
ALTER TABLE saved_prompts ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE saved_prompts ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE saved_prompts ADD CONSTRAINT saved_prompts_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
DROP INDEX saved_prompts_owner_name_key;
CREATE UNIQUE INDEX saved_prompts_owner_name_key ON saved_prompts USING btree (workspace_id, owner_id, lower(name));
DROP INDEX saved_prompts_shared_name_key;
CREATE UNIQUE INDEX saved_prompts_shared_name_key ON saved_prompts USING btree (workspace_id, lower(name)) WHERE shared;
DROP INDEX saved_prompts_shared_idx;
CREATE INDEX saved_prompts_shared_idx ON saved_prompts USING btree (workspace_id) WHERE shared;
ALTER TABLE saved_prompts ENABLE ROW LEVEL SECURITY;
CREATE POLICY saved_prompts_workspace ON saved_prompts
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE dashboard_stars ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE dashboard_stars ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE dashboard_stars ADD CONSTRAINT dashboard_stars_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE dashboard_stars DROP CONSTRAINT dashboard_stars_pkey,
    ADD CONSTRAINT dashboard_stars_pkey PRIMARY KEY (workspace_id, user_id, dashboard_id);
ALTER TABLE dashboard_stars ENABLE ROW LEVEL SECURITY;
CREATE POLICY dashboard_stars_workspace ON dashboard_stars
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE home_dashboards ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE home_dashboards ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE home_dashboards ADD CONSTRAINT home_dashboards_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE home_dashboards DROP CONSTRAINT home_dashboards_pkey,
    ADD CONSTRAINT home_dashboards_pkey PRIMARY KEY (workspace_id, user_id);
ALTER TABLE home_dashboards ENABLE ROW LEVEL SECURITY;
CREATE POLICY home_dashboards_workspace ON home_dashboards
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose Down
DROP POLICY home_dashboards_workspace ON home_dashboards;
ALTER TABLE home_dashboards DISABLE ROW LEVEL SECURITY;
ALTER TABLE home_dashboards DROP CONSTRAINT home_dashboards_pkey,
    ADD CONSTRAINT home_dashboards_pkey PRIMARY KEY (user_id);
ALTER TABLE home_dashboards DROP COLUMN workspace_id;

DROP POLICY dashboard_stars_workspace ON dashboard_stars;
ALTER TABLE dashboard_stars DISABLE ROW LEVEL SECURITY;
ALTER TABLE dashboard_stars DROP CONSTRAINT dashboard_stars_pkey,
    ADD CONSTRAINT dashboard_stars_pkey PRIMARY KEY (user_id, dashboard_id);
ALTER TABLE dashboard_stars DROP COLUMN workspace_id;

DROP POLICY saved_prompts_workspace ON saved_prompts;
ALTER TABLE saved_prompts DISABLE ROW LEVEL SECURITY;
DROP INDEX saved_prompts_shared_idx;
DROP INDEX saved_prompts_shared_name_key;
DROP INDEX saved_prompts_owner_name_key;
ALTER TABLE saved_prompts DROP COLUMN workspace_id;
CREATE UNIQUE INDEX saved_prompts_owner_name_key ON saved_prompts USING btree (owner_id, lower(name));
CREATE UNIQUE INDEX saved_prompts_shared_name_key ON saved_prompts USING btree (lower(name)) WHERE shared;
CREATE INDEX saved_prompts_shared_idx ON saved_prompts USING btree (shared) WHERE shared;
