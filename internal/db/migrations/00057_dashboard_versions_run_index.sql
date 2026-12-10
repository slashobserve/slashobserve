-- +goose NO TRANSACTION
-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS dashboard_versions_run_id_key;
CREATE UNIQUE INDEX CONCURRENTLY dashboard_versions_run_id_key ON dashboard_versions USING btree (run_id) WHERE run_id IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS dashboard_versions_run_id_key;
