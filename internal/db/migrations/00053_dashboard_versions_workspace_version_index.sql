-- +goose NO TRANSACTION
-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS dashboard_versions_workspace_id_dashboard_id_version_key;
CREATE UNIQUE INDEX CONCURRENTLY dashboard_versions_workspace_id_dashboard_id_version_key ON dashboard_versions USING btree (workspace_id, dashboard_id, version);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS dashboard_versions_workspace_id_dashboard_id_version_key;
