-- +goose Up
ALTER TABLE folders ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE folders ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE folders ADD CONSTRAINT folders_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE folders ADD CONSTRAINT folders_workspace_id_id_key UNIQUE (workspace_id, id);
DROP INDEX folders_general_idx;
CREATE UNIQUE INDEX folders_general_idx ON folders USING btree (workspace_id) WHERE general;
DROP INDEX folders_owner_idx;
CREATE UNIQUE INDEX folders_owner_idx ON folders USING btree (workspace_id, owner_id) WHERE (owner_id IS NOT NULL);
DROP INDEX folders_title_idx;
CREATE UNIQUE INDEX folders_title_idx ON folders USING btree (workspace_id, lower(title)) WHERE (NOT personal);
ALTER TABLE folders ENABLE ROW LEVEL SECURITY;
CREATE POLICY folders_workspace ON folders
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE folder_permissions ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE folder_permissions ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE folder_permissions ADD CONSTRAINT folder_permissions_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE folder_permissions DROP CONSTRAINT folder_permissions_folder_id_fkey,
    ADD CONSTRAINT folder_permissions_folder_id_fkey FOREIGN KEY (workspace_id, folder_id) REFERENCES folders (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE folder_permissions ENABLE ROW LEVEL SECURITY;
CREATE POLICY folder_permissions_workspace ON folder_permissions
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE saved_searches ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE saved_searches ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE saved_searches ADD CONSTRAINT saved_searches_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE saved_searches DROP CONSTRAINT saved_searches_folder_id_fkey,
    ADD CONSTRAINT saved_searches_folder_id_fkey FOREIGN KEY (workspace_id, folder_id) REFERENCES folders (workspace_id, id) ON DELETE RESTRICT;
ALTER TABLE saved_searches ENABLE ROW LEVEL SECURITY;
CREATE POLICY saved_searches_workspace ON saved_searches
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION create_personal_folder() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  INSERT INTO folders (workspace_id, title, personal, owner_id, created_by_kind, created_by_id, created_by_name)
  VALUES (coalesce(nullif(current_setting('slashobserve.workspace_id', true), '')::uuid, '00000000-0000-0000-0000-000000000001'::uuid), 'My Dashboards', true, NEW.id, 'user', NEW.id, coalesce(nullif(NEW.name, ''), NEW.email))
  ON CONFLICT (workspace_id, owner_id) WHERE owner_id IS NOT NULL DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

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

CREATE OR REPLACE FUNCTION general_folder_id() RETURNS uuid
    LANGUAGE sql STABLE
    AS $$ SELECT id FROM folders WHERE general AND workspace_id = coalesce(nullif(current_setting('slashobserve.workspace_id', true), '')::uuid, '00000000-0000-0000-0000-000000000001') $$;

-- +goose Down
CREATE OR REPLACE FUNCTION general_folder_id() RETURNS uuid
    LANGUAGE sql STABLE
    AS $$ SELECT id FROM folders WHERE general $$;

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
JOIN folders f ON f.id = d.folder_id
LEFT JOIN dashboard_health h ON h.dashboard_id = d.id;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION create_personal_folder() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  INSERT INTO folders (title, personal, owner_id, created_by_kind, created_by_id, created_by_name)
  VALUES ('My Dashboards', true, NEW.id, 'user', NEW.id, coalesce(nullif(NEW.name, ''), NEW.email))
  ON CONFLICT (owner_id) WHERE owner_id IS NOT NULL DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd

DROP POLICY saved_searches_workspace ON saved_searches;
ALTER TABLE saved_searches DISABLE ROW LEVEL SECURITY;
DELETE FROM saved_searches WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE saved_searches DROP CONSTRAINT saved_searches_folder_id_fkey,
    ADD CONSTRAINT saved_searches_folder_id_fkey FOREIGN KEY (folder_id) REFERENCES folders(id) ON DELETE RESTRICT;
ALTER TABLE saved_searches DROP COLUMN workspace_id;

DROP POLICY folder_permissions_workspace ON folder_permissions;
ALTER TABLE folder_permissions DISABLE ROW LEVEL SECURITY;
DELETE FROM folder_permissions WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE folder_permissions DROP CONSTRAINT folder_permissions_folder_id_fkey,
    ADD CONSTRAINT folder_permissions_folder_id_fkey FOREIGN KEY (folder_id) REFERENCES folders(id) ON DELETE CASCADE;
ALTER TABLE folder_permissions DROP COLUMN workspace_id;

DROP POLICY folders_workspace ON folders;
ALTER TABLE folders DISABLE ROW LEVEL SECURITY;
DELETE FROM findings WHERE folder_id IN (SELECT id FROM folders WHERE workspace_id <> '00000000-0000-0000-0000-000000000001');
DELETE FROM observations WHERE folder_id IN (SELECT id FROM folders WHERE workspace_id <> '00000000-0000-0000-0000-000000000001');
DELETE FROM dashboards WHERE folder_id IN (SELECT id FROM folders WHERE workspace_id <> '00000000-0000-0000-0000-000000000001');
DELETE FROM folders WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DROP INDEX folders_title_idx;
CREATE UNIQUE INDEX folders_title_idx ON folders USING btree (lower(title)) WHERE (NOT personal);
DROP INDEX folders_owner_idx;
CREATE UNIQUE INDEX folders_owner_idx ON folders USING btree (owner_id) WHERE (owner_id IS NOT NULL);
DROP INDEX folders_general_idx;
CREATE UNIQUE INDEX folders_general_idx ON folders USING btree (general) WHERE general;
ALTER TABLE folders DROP CONSTRAINT folders_workspace_id_id_key;
ALTER TABLE folders DROP COLUMN workspace_id;
