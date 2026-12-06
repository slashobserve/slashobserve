-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE activity ADD COLUMN IF NOT EXISTS workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE activity ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE audit_events ADD COLUMN IF NOT EXISTS workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE audit_events ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
DROP INDEX CONCURRENTLY IF EXISTS activity_workspace_id_seq_key;
CREATE UNIQUE INDEX CONCURRENTLY activity_workspace_id_seq_key ON activity USING btree (workspace_id, seq);
DROP INDEX CONCURRENTLY IF EXISTS activity_position_ws_idx;
CREATE INDEX CONCURRENTLY activity_position_ws_idx ON activity USING btree (workspace_id, xid, seq);
DROP INDEX CONCURRENTLY IF EXISTS activity_inbox_ws_idx;
CREATE INDEX CONCURRENTLY activity_inbox_ws_idx ON activity USING btree (workspace_id, xid, seq) WHERE (type = ANY (ARRAY['proposal.opened'::text, 'observation.block_added'::text, 'thread.mentioned'::text, 'thread.replied'::text, 'run.failed'::text, 'run.succeeded'::text, 'proposal.merged'::text, 'proposal.discarded'::text, 'access_request.opened'::text, 'datasource_access.requested'::text, 'saved_agent.woke'::text, 'saved_agent.wake_refused'::text]));
DROP INDEX CONCURRENTLY IF EXISTS activity_created_ws_idx;
CREATE INDEX CONCURRENTLY activity_created_ws_idx ON activity USING btree (workspace_id, created_at);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS activity_created_ws_idx;
DROP INDEX CONCURRENTLY IF EXISTS activity_inbox_ws_idx;
DROP INDEX CONCURRENTLY IF EXISTS activity_position_ws_idx;
DROP INDEX CONCURRENTLY IF EXISTS activity_workspace_id_seq_key;
ALTER TABLE audit_events DROP COLUMN IF EXISTS workspace_id;
ALTER TABLE activity DROP COLUMN IF EXISTS workspace_id;
