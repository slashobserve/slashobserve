-- +goose Up
ALTER TABLE dashboard_health ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE dashboard_health ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE dashboard_health ADD CONSTRAINT dashboard_health_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE dashboard_health DROP CONSTRAINT dashboard_health_dashboard_id_fkey,
    ADD CONSTRAINT dashboard_health_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE dashboard_health ENABLE ROW LEVEL SECURITY;
CREATE POLICY dashboard_health_workspace ON dashboard_health
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE dashboard_viewers ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE dashboard_viewers ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE dashboard_viewers ADD CONSTRAINT dashboard_viewers_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE dashboard_viewers DROP CONSTRAINT dashboard_viewers_dashboard_id_fkey,
    ADD CONSTRAINT dashboard_viewers_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;
DROP INDEX dashboard_viewers_seen_idx;
CREATE INDEX dashboard_viewers_seen_idx ON dashboard_viewers USING btree (workspace_id, seen_at);
ALTER TABLE dashboard_viewers ENABLE ROW LEVEL SECURITY;
CREATE POLICY dashboard_viewers_workspace ON dashboard_viewers
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE dashboard_view_days ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE dashboard_view_days ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE dashboard_view_days ADD CONSTRAINT dashboard_view_days_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE dashboard_view_days DROP CONSTRAINT dashboard_view_days_dashboard_id_fkey,
    ADD CONSTRAINT dashboard_view_days_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE NOT VALID;
DROP INDEX dashboard_view_days_day_idx;
CREATE INDEX dashboard_view_days_day_idx ON dashboard_view_days USING btree (workspace_id, day);
ALTER TABLE dashboard_view_days ENABLE ROW LEVEL SECURITY;
CREATE POLICY dashboard_view_days_workspace ON dashboard_view_days
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE dashboard_views ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE dashboard_views ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE dashboard_views ADD CONSTRAINT dashboard_views_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE dashboard_views DROP CONSTRAINT dashboard_views_dashboard_id_fkey,
    ADD CONSTRAINT dashboard_views_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE dashboard_views ENABLE ROW LEVEL SECURITY;
CREATE POLICY dashboard_views_workspace ON dashboard_views
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE dashboard_view_days VALIDATE CONSTRAINT dashboard_view_days_workspace_id_fkey;
ALTER TABLE dashboard_view_days VALIDATE CONSTRAINT dashboard_view_days_dashboard_id_fkey;

CREATE OR REPLACE VIEW dashboard_health_status AS
SELECT d.id, d.title, d.created_at, d.folder_id,
  f.title AS folder_title, f.general AS folder_general, f.personal AS folder_personal,
  h.version AS checked_version, h.checked_at, coalesce(h.skipped, '')::text AS skipped,
  coalesce(h.issues, '[]'::jsonb)::jsonb AS issues,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"query_failed"}]'::jsonb)::boolean AS query_failed,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"no_data"}]'::jsonb)::boolean AS no_data,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"variable_failed"}]'::jsonb)::boolean AS variable_failed,
  (SELECT max(dv.viewed_at) FROM dashboard_views dv WHERE dv.workspace_id = current_setting('slashobserve.workspace_id')::uuid AND dv.dashboard_id = d.id)::timestamptz AS last_viewed_at,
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
LEFT JOIN dashboard_health h ON h.dashboard_id = d.id AND h.workspace_id = current_setting('slashobserve.workspace_id')::uuid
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

DROP POLICY dashboard_views_workspace ON dashboard_views;
ALTER TABLE dashboard_views DISABLE ROW LEVEL SECURITY;
DELETE FROM dashboard_views WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE dashboard_views DROP CONSTRAINT dashboard_views_dashboard_id_fkey,
    ADD CONSTRAINT dashboard_views_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE dashboard_views DROP COLUMN workspace_id;

DROP POLICY dashboard_view_days_workspace ON dashboard_view_days;
ALTER TABLE dashboard_view_days DISABLE ROW LEVEL SECURITY;
DELETE FROM dashboard_view_days WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DROP INDEX dashboard_view_days_day_idx;
CREATE INDEX dashboard_view_days_day_idx ON dashboard_view_days USING btree (day);
ALTER TABLE dashboard_view_days DROP CONSTRAINT dashboard_view_days_dashboard_id_fkey,
    ADD CONSTRAINT dashboard_view_days_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE dashboard_view_days DROP COLUMN workspace_id;

DROP POLICY dashboard_viewers_workspace ON dashboard_viewers;
ALTER TABLE dashboard_viewers DISABLE ROW LEVEL SECURITY;
DELETE FROM dashboard_viewers WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DROP INDEX dashboard_viewers_seen_idx;
CREATE INDEX dashboard_viewers_seen_idx ON dashboard_viewers USING btree (seen_at);
ALTER TABLE dashboard_viewers DROP CONSTRAINT dashboard_viewers_dashboard_id_fkey,
    ADD CONSTRAINT dashboard_viewers_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE dashboard_viewers DROP COLUMN workspace_id;

DROP POLICY dashboard_health_workspace ON dashboard_health;
ALTER TABLE dashboard_health DISABLE ROW LEVEL SECURITY;
DELETE FROM dashboard_health WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE dashboard_health DROP CONSTRAINT dashboard_health_dashboard_id_fkey,
    ADD CONSTRAINT dashboard_health_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE dashboard_health DROP COLUMN workspace_id;
