-- +goose NO TRANSACTION
-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS messages_top_level_created_idx;
CREATE INDEX CONCURRENTLY messages_top_level_created_idx ON messages USING btree (conversation_id, created_at) WHERE thread_id IS NULL AND kind IN ('message', 'run');

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS messages_top_level_created_idx;
