-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION schema_notes() RETURNS SETOF text
    LANGUAGE sql STABLE
    AS $$
    SELECT format('%s runs were copied as failed with interrupted_by_upgrade because a newer run was changing the same dashboard', count(*))
    FROM runs
    WHERE failure_code = 'interrupted_by_upgrade'
    HAVING count(*) > 0
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    deleted integer;
BEGIN
    LOOP
        WITH orphaned AS (
            SELECT m.id FROM messages m
            WHERE m.refs #>> '{anchor,kind}' = 'answer'
              AND m.refs #>> '{anchor,finding_id}' ~* '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
              AND NOT EXISTS (
                SELECT 1 FROM run_outputs o
                WHERE o.workspace_id = m.workspace_id AND o.kind = 'answer' AND o.body ->> 'finding_id' = m.refs #>> '{anchor,finding_id}')
            LIMIT 1000
        )
        DELETE FROM messages m USING orphaned o WHERE m.id = o.id;
        GET DIAGNOSTICS deleted = ROW_COUNT;
        EXIT WHEN deleted = 0;
    END LOOP;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    old_tables regclass[] := ARRAY['thread_reads', 'thread_mentions', 'thread_messages', 'thread_id_map', 'chat_queued_turns', 'evidence_pins', 'agent_request_builds', 'agent_requests', 'threads', 'chats']::regclass[];
    kept record;
BEGIN
    FOR kept IN
        SELECT con.conrelid::regclass AS table_name, con.conname, con.confrelid::regclass AS references_table
        FROM pg_constraint con
        WHERE con.contype = 'f' AND con.confrelid = ANY (old_tables) AND NOT con.conrelid = ANY (old_tables)
    LOOP
        RAISE EXCEPTION 'cannot drop %: the foreign key % of % still references it', kept.references_table, kept.conname, kept.table_name;
    END LOOP;
END
$$;
-- +goose StatementEnd

DROP FUNCTION IF EXISTS conversation_mirror_problems();
DROP TABLE thread_reads, thread_mentions, thread_messages, thread_id_map, chat_queued_turns, evidence_pins, agent_request_builds, agent_requests, threads, chats;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    RAISE EXCEPTION 'cannot roll back 00116: the old conversation tables and their rows are dropped, restore the database from a backup taken before the upgrade';
END
$$;
-- +goose StatementEnd
