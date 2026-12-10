-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION schema_problems() RETURNS SETOF text
    LANGUAGE sql STABLE
    AS $$
    SELECT 'the audit export job state is behind audit_export_cursor'
    FROM audit_export_cursor c
    WHERE NOT EXISTS (
        SELECT 1 FROM jobs j
        WHERE j.name = 'audit_export' AND j.state ? 'xid' AND j.state ? 'seq'
          AND ((j.state ->> 'xid')::xid8, (j.state ->> 'seq')::bigint) >= (c.xid, c.seq)
    )
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    problems text;
BEGIN
    SELECT string_agg(problem, '; ' ORDER BY problem) INTO problems FROM schema_problems() AS problem;
    IF problems IS NOT NULL THEN
        RAISE EXCEPTION 'the v0.1.8 backfill left rows behind, so the upgrade stops: %', problems;
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION schema_problems();
