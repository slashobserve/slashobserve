-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE agent_requests ADD COLUMN IF NOT EXISTS workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE agent_requests ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
DROP INDEX CONCURRENTLY IF EXISTS agent_requests_workspace_id_id_idx;
CREATE UNIQUE INDEX CONCURRENTLY agent_requests_workspace_id_id_idx ON agent_requests USING btree (workspace_id, id);
DROP INDEX CONCURRENTLY IF EXISTS agent_requests_client_ws_idx;
CREATE UNIQUE INDEX CONCURRENTLY agent_requests_client_ws_idx ON agent_requests USING btree (workspace_id, requested_by_kind, requested_by_id, client_id) WHERE client_id IS NOT NULL;
DROP INDEX CONCURRENTLY IF EXISTS agent_requests_listed_intent_ws_idx;
CREATE INDEX CONCURRENTLY agent_requests_listed_intent_ws_idx ON agent_requests USING btree (workspace_id, created_at DESC, id DESC) WHERE intent <> 'suggest' AND archived_at IS NULL;
DROP INDEX CONCURRENTLY IF EXISTS agent_requests_builtin_spend_ws_idx;
CREATE INDEX CONCURRENTLY agent_requests_builtin_spend_ws_idx ON agent_requests USING btree (workspace_id, finished_at) WHERE assigned_kind = 'builtin' AND run_usage IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS agent_requests_builtin_spend_ws_idx;
DROP INDEX CONCURRENTLY IF EXISTS agent_requests_listed_intent_ws_idx;
DROP INDEX CONCURRENTLY IF EXISTS agent_requests_client_ws_idx;
DROP INDEX CONCURRENTLY IF EXISTS agent_requests_workspace_id_id_idx;
ALTER TABLE agent_requests DROP COLUMN IF EXISTS workspace_id;
