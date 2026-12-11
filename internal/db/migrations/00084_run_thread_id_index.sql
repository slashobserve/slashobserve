-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE runs ADD COLUMN IF NOT EXISTS thread_id uuid;
DROP INDEX CONCURRENTLY IF EXISTS runs_thread_idx;
CREATE INDEX CONCURRENTLY runs_thread_idx ON runs USING btree (thread_id, created_at, id) WHERE thread_id IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS runs_thread_idx;
ALTER TABLE runs DROP COLUMN IF EXISTS thread_id;
