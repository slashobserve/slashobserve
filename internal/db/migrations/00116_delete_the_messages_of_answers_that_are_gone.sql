-- +goose NO TRANSACTION
-- +goose Up
-- +goose StatementBegin
CREATE PROCEDURE delete_the_messages_of_answers_that_are_gone() LANGUAGE plpgsql AS $$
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
        COMMIT;
        EXIT WHEN deleted = 0;
    END LOOP;
END
$$;
-- +goose StatementEnd
CALL delete_the_messages_of_answers_that_are_gone();
DROP PROCEDURE delete_the_messages_of_answers_that_are_gone();

-- +goose Down
SELECT 1;
