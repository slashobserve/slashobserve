-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE
    clash text;
BEGIN
    SELECT string_agg(DISTINCT c.uid, ', ' ORDER BY c.uid) INTO clash
    FROM (
        SELECT workspace_id, id, uid FROM mcp_sources
        UNION ALL
        SELECT workspace_id, id, 'grafana-' || replace(id::text, '-', '') FROM grafana_connections
    ) c
    WHERE EXISTS (
        SELECT 1 FROM datasources d
        WHERE d.workspace_id = c.workspace_id AND ((d.uid = c.uid AND d.id <> c.id) OR (d.id = c.id AND d.uid <> c.uid))
    ) OR EXISTS (
        SELECT 1 FROM (
            SELECT workspace_id, id, uid FROM mcp_sources
            UNION ALL
            SELECT workspace_id, id, 'grafana-' || replace(id::text, '-', '') FROM grafana_connections
        ) o
        WHERE o.workspace_id = c.workspace_id AND ((o.uid = c.uid AND o.id <> c.id) OR (o.id = c.id AND o.uid <> c.uid))
    );
    IF clash IS NOT NULL THEN
        RAISE EXCEPTION 'cannot merge connections and sources into datasources: these uids are used by more than one of datasources, mcp_sources and grafana_connections: %', clash;
    END IF;
END
$$;
-- +goose StatementEnd

INSERT INTO datasources (id, workspace_id, uid, kind, type, name, description, config, secrets, secret_names, audience, provisioned, checked_at, check_ok, check_message, check_failure_kind, created_by, created_at, updated_at)
SELECT id, workspace_id, uid, 'tools', 'mcp', name, description,
    jsonb_strip_nulls(jsonb_build_object('url', url, 'secret_header', secret_header, 'allow_private', allow_private, 'discoveries', discoveries)),
    secret,
    CASE WHEN secret IS NULL THEN '{}'::text[] ELSE ARRAY[secret_header] END,
    audience, provisioned, checked_at,
    CASE WHEN checked_at IS NULL THEN NULL ELSE failure IS NULL END,
    failure, NULL, created_by, created_at, updated_at
FROM mcp_sources
ON CONFLICT DO NOTHING;

INSERT INTO datasources (id, workspace_id, uid, kind, type, name, config, secrets, secret_names, audience, provisioned, checked_at, check_ok, check_message, check_failure_kind, created_by, created_at, updated_at)
SELECT id, workspace_id, 'grafana-' || replace(id::text, '-', ''), 'import', 'grafana', name,
    jsonb_build_object('url', url),
    token_ciphertext, ARRAY['token'], 'admins', false, last_test_at,
    CASE WHEN last_test_at IS NULL THEN NULL ELSE last_test_ok END,
    CASE WHEN last_test_at IS NULL THEN NULL ELSE nullif(last_test_message, '') END,
    CASE WHEN last_test_at IS NULL THEN NULL ELSE last_test_failure_kind END,
    created_by, created_at, updated_at
FROM grafana_connections
ON CONFLICT DO NOTHING;

UPDATE mcp_source_tools SET datasource_id = source_id WHERE datasource_id IS NULL;

UPDATE grafana_syncs SET datasource_id = connection_id WHERE datasource_id IS NULL;

UPDATE grafana_syncs s SET items = i.items
FROM (
    SELECT workspace_id, sync_id, jsonb_agg(jsonb_strip_nulls(jsonb_build_object(
        'uid', uid, 'title', title, 'outcome', outcome, 'dashboard_id', dashboard_id,
        'unverified_panels', unverified_panels, 'placeholder_panels', placeholder_panels, 'error', error
    )) ORDER BY id) AS items
    FROM grafana_sync_items
    GROUP BY workspace_id, sync_id
) i
WHERE s.workspace_id = i.workspace_id AND s.id = i.sync_id AND s.items = '[]'::jsonb;

UPDATE model_providers p SET listed_models = l.models, listed_at = l.fetched_at, list_failure = l.failure, hidden_models = l.hidden
FROM model_provider_lists l
WHERE p.workspace_id = l.workspace_id AND p.uid = l.provider
    AND p.listed_models = '[]'::jsonb AND p.listed_at IS NULL AND p.list_failure IS NULL AND p.hidden_models = '{}'::text[];

INSERT INTO provisioned_files (workspace_id, path, kind, dashboard_id, content_sha256, folder_title, last_error, updated_at)
SELECT workspace_id, path, 'provisioned', dashboard_id, content_sha256, folder_title, last_error, updated_at FROM provisioned_dashboards
ON CONFLICT DO NOTHING;

INSERT INTO provisioned_files (workspace_id, path, kind, dashboard_id, content_sha256, applied_by_id, updated_at)
SELECT workspace_id, path, 'applied', dashboard_id, content_sha256, applied_by_id, updated_at FROM applied_dashboards
ON CONFLICT DO NOTHING;

INSERT INTO provisioned_files (workspace_id, path, kind, last_error, updated_at)
SELECT workspace_id, path, 'error', message, seen_at FROM provision_errors
ON CONFLICT DO NOTHING;

-- +goose Down
DELETE FROM provisioned_files;

UPDATE model_providers SET listed_models = '[]'::jsonb, listed_at = NULL, list_failure = NULL, hidden_models = '{}'::text[];

UPDATE grafana_syncs SET items = '[]'::jsonb, datasource_id = NULL;

UPDATE mcp_source_tools SET datasource_id = NULL;

DELETE FROM datasources WHERE kind <> 'query';
