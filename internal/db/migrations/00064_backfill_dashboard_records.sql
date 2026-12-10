-- +goose Up
UPDATE dashboards d
SET health = jsonb_build_object(
    'version', h.version,
    'checked_at', to_char(h.checked_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'),
    'skipped', h.skipped,
    'issues', h.issues)
FROM dashboard_health h
WHERE h.workspace_id = d.workspace_id AND h.dashboard_id = d.id AND d.health IS NULL;

UPDATE dashboards d
SET import = jsonb_build_object(
    'id', i.id,
    'version', i.version,
    'source', i.source,
    'importer_version', i.importer_version,
    'mapping', i.mapping,
    'summary', i.summary,
    'datasources', i.datasources,
    'report', i.report,
    'title', i.title,
    'created_by_kind', i.created_by_kind,
    'created_by_id', i.created_by_id,
    'created_by_name', i.created_by_name,
    'created_by_email', i.created_by_email,
    'created_at', to_char(i.created_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"'))
    || CASE WHEN i.grafana_uid <> '' THEN jsonb_build_object('grafana_uid', i.grafana_uid) ELSE '{}'::jsonb END
FROM imports i
WHERE i.workspace_id = d.workspace_id AND i.dashboard_id = d.id AND d.import IS NULL;

UPDATE dashboards d
SET created_via = 'starter'
WHERE d.created_via <> 'starter'
  AND (d.id IN (SELECT s.ref FROM starter_content s WHERE s.workspace_id = d.workspace_id AND s.key LIKE 'audit/dashboards/%')
    OR (d.created_by_kind = 'service_account' AND d.created_by_id = '6f1e0c52-7072-4f76-8973-696f6e696e67'
        AND EXISTS (SELECT 1 FROM folders f
            WHERE f.workspace_id = d.workspace_id AND f.id = d.folder_id AND f.admins_only
              AND f.created_by_kind = 'service_account' AND f.created_by_id = '6f1e0c52-7072-4f76-8973-696f6e696e67')));

-- +goose Down
UPDATE dashboards SET created_via = 'direct' WHERE created_via = 'starter';
