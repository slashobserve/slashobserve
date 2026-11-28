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

-- Postgres 18 names each NOT NULL constraint after its table and column when it is made, and a table rename keeps
-- the old names (context_sources became mcp_sources), so they are renamed to the names a new database has.
-- +goose StatementBegin
DO $$
DECLARE
    c record;
BEGIN
    FOR c IN
        SELECT con.conrelid::regclass AS tbl, con.conname, rel.relname || '_' || att.attname || '_not_null' AS wanted
        FROM pg_constraint con
        JOIN pg_class rel ON rel.oid = con.conrelid
        JOIN pg_namespace ns ON ns.oid = rel.relnamespace AND ns.nspname = 'public'
        JOIN pg_attribute att ON att.attrelid = con.conrelid AND att.attnum = con.conkey[1]
        WHERE con.contype = 'n'
    LOOP
        CONTINUE WHEN c.conname = c.wanted OR octet_length(c.wanted) > 63;
        CONTINUE WHEN EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = c.tbl AND conname = c.wanted);
        EXECUTE format('ALTER TABLE %s RENAME CONSTRAINT %I TO %I', c.tbl, c.conname, c.wanted);
    END LOOP;
END
$$;
-- +goose StatementEnd
