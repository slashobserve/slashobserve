-- +goose Up
INSERT INTO workspace_settings (workspace_id, key, value, source)
SELECT workspace_id, 'model_list.environment',
    jsonb_build_object('models', models, 'listed_at', fetched_at, 'failure', failure, 'hidden', to_jsonb(hidden))::text,
    'workspace'
FROM model_provider_lists
WHERE provider = 'environment'
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM workspace_settings WHERE key = 'model_list.environment';
