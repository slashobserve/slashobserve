-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE threads ADD COLUMN IF NOT EXISTS workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE threads ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE thread_messages ADD COLUMN IF NOT EXISTS workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE thread_messages ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
DROP INDEX CONCURRENTLY IF EXISTS threads_workspace_id_id_key;
CREATE UNIQUE INDEX CONCURRENTLY threads_workspace_id_id_key ON threads USING btree (workspace_id, id);
DROP INDEX CONCURRENTLY IF EXISTS thread_messages_workspace_id_id_key;
CREATE UNIQUE INDEX CONCURRENTLY thread_messages_workspace_id_id_key ON thread_messages USING btree (workspace_id, id);
DROP INDEX CONCURRENTLY IF EXISTS thread_messages_client_ws_idx;
CREATE UNIQUE INDEX CONCURRENTLY thread_messages_client_ws_idx ON thread_messages USING btree (workspace_id, author_kind, author_id, client_id) WHERE client_id IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS thread_messages_client_ws_idx;
DROP INDEX CONCURRENTLY IF EXISTS thread_messages_workspace_id_id_key;
DROP INDEX CONCURRENTLY IF EXISTS threads_workspace_id_id_key;
ALTER TABLE thread_messages DROP COLUMN IF EXISTS workspace_id;
ALTER TABLE threads DROP COLUMN IF EXISTS workspace_id;
