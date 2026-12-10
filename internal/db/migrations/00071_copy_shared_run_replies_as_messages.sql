-- +goose Up
UPDATE messages m
SET kind = 'message', run_id = NULL,
    refs = jsonb_set(m.refs, '{objects}', COALESCE(m.refs->'objects', '[]'::jsonb) || jsonb_build_array(jsonb_build_object('kind', 'run', 'id', m.run_id)))
FROM runs n JOIN messages own ON own.workspace_id = n.workspace_id AND own.id = n.message_id
WHERE m.kind = 'run' AND n.workspace_id = m.workspace_id AND n.id = m.run_id
    AND (m.conversation_id <> own.conversation_id OR COALESCE(m.thread_id, m.id) <> COALESCE(own.thread_id, own.id));

-- +goose Down
UPDATE messages m
SET kind = 'run', run_id = tm.run_id,
    refs = CASE WHEN jsonb_array_length(m.refs->'objects') = 1 THEN m.refs - 'objects'
        ELSE jsonb_set(m.refs, '{objects}', (m.refs->'objects') - (jsonb_array_length(m.refs->'objects') - 1)) END
FROM thread_messages tm
WHERE tm.workspace_id = m.workspace_id AND tm.id = m.id AND tm.run_id IS NOT NULL AND m.kind = 'message' AND m.run_id IS NULL
    AND m.refs->'objects'->-1 = jsonb_build_object('kind', 'run', 'id', tm.run_id);
