-- +goose Up
UPDATE messages m
SET kind = 'message', run_id = NULL,
    refs = CASE WHEN EXISTS (SELECT 1 FROM run_outputs o WHERE o.workspace_id = m.workspace_id AND o.run_id = m.run_id AND o.kind = 'answer')
        THEN jsonb_set(m.refs, '{objects}', COALESCE(m.refs->'objects', '[]'::jsonb) || jsonb_build_array(jsonb_build_object('kind', 'answer', 'id', m.run_id)))
        ELSE m.refs END
FROM runs n JOIN messages own ON own.workspace_id = n.workspace_id AND own.id = n.message_id
WHERE m.kind = 'run' AND n.workspace_id = m.workspace_id AND n.id = m.run_id AND m.conversation_id <> own.conversation_id;

-- +goose Down
UPDATE messages m
SET kind = 'run', run_id = tm.run_id,
    refs = CASE WHEN m.refs->'objects'->-1 = jsonb_build_object('kind', 'answer', 'id', tm.run_id)
        THEN CASE WHEN jsonb_array_length(m.refs->'objects') = 1 THEN m.refs - 'objects' ELSE jsonb_set(m.refs, '{objects}', (m.refs->'objects') - -1) END
        ELSE m.refs END
FROM thread_messages tm, runs n JOIN messages own ON own.workspace_id = n.workspace_id AND own.id = n.message_id
WHERE tm.workspace_id = m.workspace_id AND tm.id = m.id AND tm.run_id IS NOT NULL AND m.kind = 'message' AND m.run_id IS NULL
    AND n.workspace_id = tm.workspace_id AND n.id = tm.run_id AND m.conversation_id <> own.conversation_id;
