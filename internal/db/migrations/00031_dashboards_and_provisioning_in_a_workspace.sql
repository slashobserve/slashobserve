-- +goose Up
ALTER TABLE dashboards ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE dashboards ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE dashboards ADD CONSTRAINT dashboards_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE dashboards ADD CONSTRAINT dashboards_workspace_id_id_key UNIQUE (workspace_id, id);
ALTER TABLE dashboards DROP CONSTRAINT dashboards_folder_id_fkey,
    ADD CONSTRAINT dashboards_folder_id_fkey FOREIGN KEY (workspace_id, folder_id) REFERENCES folders (workspace_id, id) ON DELETE RESTRICT;
DROP INDEX dashboards_updated_at_id_idx;
CREATE INDEX dashboards_updated_at_id_idx ON dashboards USING btree (workspace_id, updated_at DESC, id DESC);
DROP INDEX dashboards_created_by_idx;
CREATE INDEX dashboards_created_by_idx ON dashboards USING btree (workspace_id, created_by_id);
ALTER TABLE dashboards ENABLE ROW LEVEL SECURITY;
CREATE POLICY dashboards_workspace ON dashboards
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE dashboard_versions ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE dashboard_versions ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE dashboard_versions ADD CONSTRAINT dashboard_versions_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE dashboard_versions DROP CONSTRAINT dashboard_versions_dashboard_id_fkey,
    ADD CONSTRAINT dashboard_versions_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE dashboard_versions ENABLE ROW LEVEL SECURITY;
CREATE POLICY dashboard_versions_workspace ON dashboard_versions
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE imports ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE imports ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE imports ADD CONSTRAINT imports_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE imports ADD CONSTRAINT imports_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;
DROP INDEX imports_grafana_uid_key;
CREATE UNIQUE INDEX imports_grafana_uid_key ON imports USING btree (workspace_id, grafana_uid) WHERE (grafana_uid <> ''::text);
DROP INDEX imports_created_at_id_idx;
CREATE INDEX imports_created_at_id_idx ON imports USING btree (workspace_id, created_at DESC, id DESC);
ALTER TABLE imports ENABLE ROW LEVEL SECURITY;
CREATE POLICY imports_workspace ON imports
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE annotations ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE annotations ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE annotations ADD CONSTRAINT annotations_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE annotations DROP CONSTRAINT annotations_dashboard_id_fkey,
    ADD CONSTRAINT annotations_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE NOT VALID;
DROP INDEX annotations_dashboard_time_idx;
CREATE INDEX annotations_dashboard_time_idx ON annotations USING btree (workspace_id, dashboard_id, time_from);
ALTER TABLE annotations ENABLE ROW LEVEL SECURITY;
CREATE POLICY annotations_workspace ON annotations
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE applied_dashboards ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE applied_dashboards ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE applied_dashboards ADD CONSTRAINT applied_dashboards_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE applied_dashboards DROP CONSTRAINT applied_dashboards_dashboard_id_fkey,
    ADD CONSTRAINT applied_dashboards_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE applied_dashboards DROP CONSTRAINT applied_dashboards_pkey,
    ADD CONSTRAINT applied_dashboards_pkey PRIMARY KEY (workspace_id, path);
ALTER TABLE applied_dashboards ENABLE ROW LEVEL SECURITY;
CREATE POLICY applied_dashboards_workspace ON applied_dashboards
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE provisioned_dashboards ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE provisioned_dashboards ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE provisioned_dashboards ADD CONSTRAINT provisioned_dashboards_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE provisioned_dashboards DROP CONSTRAINT provisioned_dashboards_dashboard_id_fkey,
    ADD CONSTRAINT provisioned_dashboards_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE provisioned_dashboards DROP CONSTRAINT provisioned_dashboards_pkey,
    ADD CONSTRAINT provisioned_dashboards_pkey PRIMARY KEY (workspace_id, path);
ALTER TABLE provisioned_dashboards ENABLE ROW LEVEL SECURITY;
CREATE POLICY provisioned_dashboards_workspace ON provisioned_dashboards
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE provision_errors ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE provision_errors ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE provision_errors ADD CONSTRAINT provision_errors_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE provision_errors DROP CONSTRAINT provision_errors_pkey,
    ADD CONSTRAINT provision_errors_pkey PRIMARY KEY (workspace_id, path);
ALTER TABLE provision_errors ENABLE ROW LEVEL SECURITY;
CREATE POLICY provision_errors_workspace ON provision_errors
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE starter_content ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE starter_content ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE starter_content ADD CONSTRAINT starter_content_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE starter_content DROP CONSTRAINT starter_content_pkey,
    ADD CONSTRAINT starter_content_pkey PRIMARY KEY (workspace_id, key);
ALTER TABLE starter_content ENABLE ROW LEVEL SECURITY;
CREATE POLICY starter_content_workspace ON starter_content
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE dashboard_stars DROP CONSTRAINT dashboard_stars_dashboard_id_fkey,
    ADD CONSTRAINT dashboard_stars_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;

ALTER TABLE dashboard_versions VALIDATE CONSTRAINT dashboard_versions_workspace_id_fkey;
ALTER TABLE dashboard_versions VALIDATE CONSTRAINT dashboard_versions_dashboard_id_fkey;
ALTER TABLE annotations VALIDATE CONSTRAINT annotations_workspace_id_fkey;
ALTER TABLE annotations VALIDATE CONSTRAINT annotations_dashboard_id_fkey;

CREATE OR REPLACE VIEW dashboard_health_status AS
SELECT d.id, d.title, d.created_at, d.folder_id,
  f.title AS folder_title, f.general AS folder_general, f.personal AS folder_personal,
  h.version AS checked_version, h.checked_at, coalesce(h.skipped, '')::text AS skipped,
  coalesce(h.issues, '[]'::jsonb)::jsonb AS issues,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"query_failed"}]'::jsonb)::boolean AS query_failed,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"no_data"}]'::jsonb)::boolean AS no_data,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"variable_failed"}]'::jsonb)::boolean AS variable_failed,
  (SELECT max(dv.viewed_at) FROM dashboard_views dv WHERE dv.dashboard_id = d.id)::timestamptz AS last_viewed_at,
  EXISTS (
    SELECT 1 FROM dashboards o
    WHERE o.workspace_id = current_setting('slashobserve.workspace_id')::uuid AND o.folder_id = d.folder_id AND o.id <> d.id AND lower(o.title) = lower(d.title)
  ) AS duplicate_title,
  coalesce(h.version < d.latest_version, false) AS outdated,
  (coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"query_failed"}]'::jsonb
    OR coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"no_data"}]'::jsonb
    OR coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"variable_failed"}]'::jsonb)::boolean AS old_check_problems
FROM dashboards d
JOIN folders f ON f.id = d.folder_id AND f.workspace_id = current_setting('slashobserve.workspace_id')::uuid
LEFT JOIN dashboard_health h ON h.dashboard_id = d.id
WHERE d.workspace_id = current_setting('slashobserve.workspace_id')::uuid;

-- +goose Down
CREATE OR REPLACE VIEW dashboard_health_status AS
SELECT d.id, d.title, d.created_at, d.folder_id,
  f.title AS folder_title, f.general AS folder_general, f.personal AS folder_personal,
  h.version AS checked_version, h.checked_at, coalesce(h.skipped, '')::text AS skipped,
  coalesce(h.issues, '[]'::jsonb)::jsonb AS issues,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"query_failed"}]'::jsonb)::boolean AS query_failed,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"no_data"}]'::jsonb)::boolean AS no_data,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"variable_failed"}]'::jsonb)::boolean AS variable_failed,
  (SELECT max(dv.viewed_at) FROM dashboard_views dv WHERE dv.dashboard_id = d.id)::timestamptz AS last_viewed_at,
  EXISTS (
    SELECT 1 FROM dashboards o
    WHERE o.folder_id = d.folder_id AND o.id <> d.id AND lower(o.title) = lower(d.title)
  ) AS duplicate_title,
  coalesce(h.version < d.latest_version, false) AS outdated,
  (coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"query_failed"}]'::jsonb
    OR coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"no_data"}]'::jsonb
    OR coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"variable_failed"}]'::jsonb)::boolean AS old_check_problems
FROM dashboards d
JOIN folders f ON f.id = d.folder_id AND f.workspace_id = current_setting('slashobserve.workspace_id')::uuid
LEFT JOIN dashboard_health h ON h.dashboard_id = d.id;

ALTER TABLE dashboard_stars DROP CONSTRAINT dashboard_stars_dashboard_id_fkey,
    ADD CONSTRAINT dashboard_stars_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;

DROP POLICY starter_content_workspace ON starter_content;
ALTER TABLE starter_content DISABLE ROW LEVEL SECURITY;
DELETE FROM starter_content WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE starter_content DROP CONSTRAINT starter_content_pkey,
    ADD CONSTRAINT starter_content_pkey PRIMARY KEY (key);
ALTER TABLE starter_content DROP COLUMN workspace_id;

DROP POLICY provision_errors_workspace ON provision_errors;
ALTER TABLE provision_errors DISABLE ROW LEVEL SECURITY;
DELETE FROM provision_errors WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE provision_errors DROP CONSTRAINT provision_errors_pkey,
    ADD CONSTRAINT provision_errors_pkey PRIMARY KEY (path);
ALTER TABLE provision_errors DROP COLUMN workspace_id;

DROP POLICY provisioned_dashboards_workspace ON provisioned_dashboards;
ALTER TABLE provisioned_dashboards DISABLE ROW LEVEL SECURITY;
DELETE FROM provisioned_dashboards WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE provisioned_dashboards DROP CONSTRAINT provisioned_dashboards_pkey,
    ADD CONSTRAINT provisioned_dashboards_pkey PRIMARY KEY (path);
ALTER TABLE provisioned_dashboards DROP CONSTRAINT provisioned_dashboards_dashboard_id_fkey,
    ADD CONSTRAINT provisioned_dashboards_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE provisioned_dashboards DROP COLUMN workspace_id;

DROP POLICY applied_dashboards_workspace ON applied_dashboards;
ALTER TABLE applied_dashboards DISABLE ROW LEVEL SECURITY;
DELETE FROM applied_dashboards WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE applied_dashboards DROP CONSTRAINT applied_dashboards_pkey,
    ADD CONSTRAINT applied_dashboards_pkey PRIMARY KEY (path);
ALTER TABLE applied_dashboards DROP CONSTRAINT applied_dashboards_dashboard_id_fkey,
    ADD CONSTRAINT applied_dashboards_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE applied_dashboards DROP COLUMN workspace_id;

DROP POLICY annotations_workspace ON annotations;
ALTER TABLE annotations DISABLE ROW LEVEL SECURITY;
DELETE FROM annotations WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DROP INDEX annotations_dashboard_time_idx;
CREATE INDEX annotations_dashboard_time_idx ON annotations USING btree (dashboard_id, time_from);
ALTER TABLE annotations DROP CONSTRAINT annotations_dashboard_id_fkey,
    ADD CONSTRAINT annotations_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE annotations DROP COLUMN workspace_id;

DROP POLICY imports_workspace ON imports;
ALTER TABLE imports DISABLE ROW LEVEL SECURITY;
DELETE FROM imports WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DROP INDEX imports_created_at_id_idx;
CREATE INDEX imports_created_at_id_idx ON imports USING btree (created_at DESC, id DESC);
DROP INDEX imports_grafana_uid_key;
CREATE UNIQUE INDEX imports_grafana_uid_key ON imports USING btree (grafana_uid) WHERE (grafana_uid <> ''::text);
ALTER TABLE imports DROP CONSTRAINT imports_dashboard_id_fkey;
ALTER TABLE imports DROP COLUMN workspace_id;

DROP POLICY dashboard_versions_workspace ON dashboard_versions;
ALTER TABLE dashboard_versions DISABLE ROW LEVEL SECURITY;
DELETE FROM dashboard_versions WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE dashboard_versions DROP CONSTRAINT dashboard_versions_dashboard_id_fkey,
    ADD CONSTRAINT dashboard_versions_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE dashboard_versions DROP COLUMN workspace_id;

DROP POLICY dashboards_workspace ON dashboards;
ALTER TABLE dashboards DISABLE ROW LEVEL SECURITY;
DELETE FROM dashboards WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DROP INDEX dashboards_updated_at_id_idx;
CREATE INDEX dashboards_updated_at_id_idx ON dashboards USING btree (updated_at DESC, id DESC);
DROP INDEX dashboards_created_by_idx;
CREATE INDEX dashboards_created_by_idx ON dashboards USING btree (created_by_id);
ALTER TABLE dashboards DROP CONSTRAINT dashboards_folder_id_fkey,
    ADD CONSTRAINT dashboards_folder_id_fkey FOREIGN KEY (folder_id) REFERENCES folders(id) ON DELETE RESTRICT;
ALTER TABLE dashboards DROP CONSTRAINT dashboards_workspace_id_id_key;
ALTER TABLE dashboards DROP COLUMN workspace_id;
