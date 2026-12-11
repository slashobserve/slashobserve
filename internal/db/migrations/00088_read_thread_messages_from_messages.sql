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

-- +goose StatementBegin
CREATE FUNCTION thread_message_ids(thread uuid) RETURNS SETOF uuid
    LANGUAGE sql STABLE
    AS $$
    SELECT m.id FROM messages m WHERE m.thread_id = thread
    UNION ALL
    SELECT m.id FROM thread_id_map mp
    JOIN messages m ON m.id = mp.message_id AND m.conversation_id = mp.conversation_id AND m.thread_id IS NULL
    WHERE mp.thread_id = thread
    UNION ALL
    SELECT m.id FROM thread_id_map mp
    JOIN messages m ON m.workspace_id = mp.workspace_id AND m.conversation_id = mp.conversation_id AND m.thread_id IS NULL
    WHERE mp.thread_id = thread AND mp.message_id IS NULL
      AND NOT EXISTS (SELECT 1 FROM thread_id_map r WHERE r.message_id = m.id)
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION thread_message_ids(uuid);
DROP FUNCTION message_thread_id(uuid, uuid, uuid);
