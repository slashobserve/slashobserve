-- +goose NO TRANSACTION
-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_answer_finding_key;
CREATE UNIQUE INDEX CONCURRENTLY run_outputs_answer_finding_key ON run_outputs USING btree (((body ->> 'finding_id')::uuid)) WHERE kind = 'answer';
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_answer_public_key;
CREATE UNIQUE INDEX CONCURRENTLY run_outputs_answer_public_key ON run_outputs USING btree (((body ->> 'answer_id')::uuid)) WHERE kind = 'answer';
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_answer_observation_idx;
CREATE INDEX CONCURRENTLY run_outputs_answer_observation_idx ON run_outputs USING btree (ref_id) WHERE kind = 'answer' AND ref_id IS NOT NULL;
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_answer_dashboard_idx;
CREATE INDEX CONCURRENTLY run_outputs_answer_dashboard_idx ON run_outputs USING btree (((body ->> 'dashboard_id')::uuid)) WHERE kind = 'answer';
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_answer_root_cause_search_idx;
CREATE INDEX CONCURRENTLY run_outputs_answer_root_cause_search_idx ON run_outputs USING gin (search_vector(body ->> 'root_cause_component', ''::text, ''::text, ''::text))
    WHERE kind = 'answer' AND (body ->> 'root_cause_component') IS NOT NULL;
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_root_cause_component_search_idx;
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_answer_text_search_idx;
CREATE INDEX CONCURRENTLY run_outputs_answer_text_search_idx ON run_outputs USING gin (search_vector(COALESCE(body ->> 'root_cause_component', ''::text), ''::text, (COALESCE(body ->> 'title', ''::text) || E'\n\n'::text) || COALESCE(body ->> 'markdown', ''::text), ''::text))
    WHERE kind = 'answer' AND ref_id IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_answer_text_search_idx;
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_root_cause_component_search_idx;
CREATE INDEX CONCURRENTLY run_outputs_root_cause_component_search_idx ON run_outputs USING gin (search_vector(body ->> 'root_cause_component', ''::text, ''::text, ''::text))
    WHERE kind = 'answer' AND body ? 'root_cause_component';
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_answer_root_cause_search_idx;
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_answer_dashboard_idx;
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_answer_observation_idx;
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_answer_public_key;
DROP INDEX CONCURRENTLY IF EXISTS run_outputs_answer_finding_key;
