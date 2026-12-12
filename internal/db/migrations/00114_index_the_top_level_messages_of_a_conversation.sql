-- +goose NO TRANSACTION
-- +goose Up
CREATE UNIQUE INDEX CONCURRENTLY IF NOT EXISTS messages_legacy_thread_key ON messages USING btree (workspace_id, legacy_thread_id) WHERE legacy_thread_id IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS messages_top_level_idx ON messages USING btree (workspace_id, conversation_id) WHERE thread_id IS NULL AND kind = 'message';

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS messages_top_level_idx;
DROP INDEX CONCURRENTLY IF EXISTS messages_legacy_thread_key;
