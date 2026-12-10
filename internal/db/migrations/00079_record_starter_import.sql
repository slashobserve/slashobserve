-- +goose Up
UPDATE dashboards d
SET created_via = 'direct'
WHERE d.created_via = 'starter'
  AND NOT EXISTS (SELECT 1 FROM starter_content s WHERE s.workspace_id = d.workspace_id AND s.ref = d.id);

UPDATE dashboards d
SET created_via = 'starter'
FROM starter_content s
WHERE s.workspace_id = d.workspace_id AND s.ref = d.id AND s.key LIKE 'audit/dashboards/%'
  AND d.created_via <> 'starter';

INSERT INTO workspace_settings (workspace_id, key, value, source)
SELECT f.workspace_id, 'starter_import',
    jsonb_build_object(
        'folder_id', f.ref,
        'imported_at', to_char(f.seeded_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
        'keys', coalesce((
            SELECT jsonb_agg(jsonb_build_object('key', k.key, 'dashboard_id', k.ref) ORDER BY k.key)
            FROM starter_content k
            WHERE k.workspace_id = f.workspace_id AND k.key LIKE 'audit/dashboards/%'), '[]'::jsonb))::text,
    'workspace'
FROM starter_content f
WHERE f.key = 'audit/folder'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM workspace_settings WHERE key = 'starter_import';
