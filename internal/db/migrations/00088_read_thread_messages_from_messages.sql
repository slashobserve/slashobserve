-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION message_thread_id(message uuid, conversation uuid, root uuid) RETURNS uuid
    LANGUAGE sql STABLE
    AS $$
    SELECT CASE WHEN root IS NOT NULL THEN root ELSE (
        SELECT mp.thread_id FROM thread_id_map mp
        WHERE mp.conversation_id = conversation
          AND (mp.message_id = message OR (mp.message_id IS NULL AND NOT EXISTS (SELECT 1 FROM thread_id_map r WHERE r.message_id = message)))
        ORDER BY mp.message_id IS NULL
        LIMIT 1
    ) END
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION message_thread_id(uuid, uuid, uuid);
