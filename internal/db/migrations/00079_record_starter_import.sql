-- +goose Up
INSERT INTO workspace_settings (workspace_id, key, value, source)
SELECT workspace_id, 'starter_import',
    jsonb_build_object('folder_id', ref, 'imported_at', to_char(seeded_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'))::text,
    'workspace'
FROM starter_content
WHERE key = 'audit/folder'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM workspace_settings WHERE key = 'starter_import';
