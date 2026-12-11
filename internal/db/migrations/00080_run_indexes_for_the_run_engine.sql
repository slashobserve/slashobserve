-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE runs ADD COLUMN IF NOT EXISTS last_output_seq integer NOT NULL DEFAULT 0;
ALTER TABLE findings ADD COLUMN IF NOT EXISTS answer_id uuid;
DROP INDEX CONCURRENTLY IF EXISTS runs_running_change_key;
CREATE UNIQUE INDEX CONCURRENTLY runs_running_change_key ON runs USING btree (workspace_id, dashboard_id)
    WHERE state IN ('running', 'canceling') AND kind IN ('revise', 'build') AND intent <> 'suggest';
DROP INDEX CONCURRENTLY IF EXISTS runs_successor_key;
CREATE UNIQUE INDEX CONCURRENTLY runs_successor_key ON runs USING btree ((COALESCE(continues_id, rerun_of)))
    WHERE continues_id IS NOT NULL OR (rerun_of IS NOT NULL AND input ? 'retry');
DROP INDEX CONCURRENTLY IF EXISTS runs_requester_idx;
CREATE INDEX CONCURRENTLY runs_requester_idx ON runs USING btree (workspace_id, requested_by_id, created_at DESC, id DESC);
DROP INDEX CONCURRENTLY IF EXISTS runs_listed_idx;
CREATE INDEX CONCURRENTLY runs_listed_idx ON runs USING btree (workspace_id, created_at DESC, id DESC) WHERE intent <> 'suggest';
DROP INDEX CONCURRENTLY IF EXISTS runs_active_idx;
CREATE INDEX CONCURRENTLY runs_active_idx ON runs USING btree (workspace_id, created_at, id) WHERE state IN ('queued', 'running', 'canceling');
DROP INDEX CONCURRENTLY IF EXISTS runs_finished_idx;
CREATE INDEX CONCURRENTLY runs_finished_idx ON runs USING btree (workspace_id, finished_at DESC, id) WHERE finished_at IS NOT NULL;
DROP INDEX CONCURRENTLY IF EXISTS runs_started_idx;
CREATE INDEX CONCURRENTLY runs_started_idx ON runs USING btree (workspace_id, started_at) WHERE started_at IS NOT NULL;
DROP INDEX CONCURRENTLY IF EXISTS runs_subject_observation_idx;
CREATE INDEX CONCURRENTLY runs_subject_observation_idx ON runs USING btree ((input ->> 'subject_observation_id')) WHERE input ? 'subject_observation_id';
DROP INDEX CONCURRENTLY IF EXISTS runs_thread_message_idx;
CREATE INDEX CONCURRENTLY runs_thread_message_idx ON runs USING btree ((input ->> 'thread_message_id')) WHERE input ? 'thread_message_id';
DROP INDEX CONCURRENTLY IF EXISTS runs_comment_idx;
CREATE INDEX CONCURRENTLY runs_comment_idx ON runs USING btree ((input ->> 'comment_id'), created_at DESC) WHERE input ? 'comment_id';
DROP INDEX CONCURRENTLY IF EXISTS dashboard_versions_run_id_key;
CREATE UNIQUE INDEX CONCURRENTLY dashboard_versions_run_id_key ON dashboard_versions USING btree (run_id);
DROP INDEX CONCURRENTLY IF EXISTS findings_answer_id_key;
CREATE UNIQUE INDEX CONCURRENTLY findings_answer_id_key ON findings USING btree (answer_id);

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS findings_answer_id_key;
ALTER TABLE findings DROP COLUMN IF EXISTS answer_id;
DROP INDEX CONCURRENTLY IF EXISTS dashboard_versions_run_id_key;
DROP INDEX CONCURRENTLY IF EXISTS runs_comment_idx;
DROP INDEX CONCURRENTLY IF EXISTS runs_thread_message_idx;
DROP INDEX CONCURRENTLY IF EXISTS runs_subject_observation_idx;
DROP INDEX CONCURRENTLY IF EXISTS runs_started_idx;
DROP INDEX CONCURRENTLY IF EXISTS runs_finished_idx;
DROP INDEX CONCURRENTLY IF EXISTS runs_active_idx;
DROP INDEX CONCURRENTLY IF EXISTS runs_listed_idx;
DROP INDEX CONCURRENTLY IF EXISTS runs_requester_idx;
DROP INDEX CONCURRENTLY IF EXISTS runs_successor_key;
DROP INDEX CONCURRENTLY IF EXISTS runs_running_change_key;
ALTER TABLE runs DROP COLUMN IF EXISTS last_output_seq;
