-- +goose NO TRANSACTION
-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS messages_search_rebuilt_idx;
CREATE INDEX CONCURRENTLY messages_search_rebuilt_idx ON messages USING gin (message_search_vector(body));
DROP INDEX CONCURRENTLY IF EXISTS messages_search_old_idx;
ALTER INDEX IF EXISTS messages_search_idx RENAME TO messages_search_old_idx;
ALTER INDEX messages_search_rebuilt_idx RENAME TO messages_search_idx;
DROP INDEX CONCURRENTLY IF EXISTS messages_search_old_idx;

-- +goose Down
SELECT 1;
