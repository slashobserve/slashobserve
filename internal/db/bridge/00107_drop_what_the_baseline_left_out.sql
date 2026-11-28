-- Not a 0.1.x release migration: it removes what the baseline left out of the schema at 00106, so a bridged
-- database ends with the baseline's schema.
-- +goose Up
DROP TRIGGER agent_requests_old_server_claim_epoch ON agent_requests;
DROP FUNCTION agent_requests_old_server_claim_epoch();
DROP FUNCTION audit_events_catch_up(timestamptz, text, text, boolean);
DROP TABLE audit_backfill;
DROP TABLE audit_activity_actions;
DROP INDEX findings_search_idx;
DROP FUNCTION finding_search_vector(text, text, jsonb);
DROP TABLE dashboard_comments;
ALTER TABLE grafana_connections DROP COLUMN last_sync;

UPDATE run_tokens t SET claim_epoch = r.claim_epoch
FROM agent_requests r
WHERE t.claim_epoch IS NULL AND r.id = t.agent_request_id;
DELETE FROM run_tokens WHERE claim_epoch IS NULL;
ALTER TABLE run_tokens ALTER COLUMN claim_epoch SET NOT NULL;
