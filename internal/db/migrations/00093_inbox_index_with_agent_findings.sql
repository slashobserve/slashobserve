-- +goose NO TRANSACTION
-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS activity_inbox_next_idx;
CREATE INDEX CONCURRENTLY activity_inbox_next_idx ON activity USING btree (workspace_id, xid, seq) WHERE (type = ANY (ARRAY['proposal.opened'::text, 'observation.block_added'::text, 'thread.mentioned'::text, 'thread.replied'::text, 'run.failed'::text, 'run.succeeded'::text, 'proposal.merged'::text, 'proposal.discarded'::text, 'access_request.opened'::text, 'datasource_access.requested'::text, 'saved_agent.woke'::text, 'saved_agent.wake_refused'::text, 'saved_agent.found'::text]));

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS activity_inbox_next_idx;
