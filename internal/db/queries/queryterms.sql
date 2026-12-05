-- name: UpsertQueryTerms :exec
INSERT INTO query_terms (
    subject_kind, dashboard_id, observation_id, version, extractor, datasource_uids, datasource_types, metrics,
    metric_prefixes, selectors, services, tables, data_panels, unparsed, truncated
) VALUES (
    @subject_kind, sqlc.narg('dashboard_id')::uuid, sqlc.narg('observation_id')::uuid, @version, @extractor, @datasource_uids, @datasource_types, @metrics,
    @metric_prefixes, @selectors, @services, @tables, @data_panels, @unparsed, @truncated
)
ON CONFLICT (workspace_id, subject_id) DO UPDATE SET
    version = EXCLUDED.version,
    extractor = EXCLUDED.extractor,
    datasource_uids = EXCLUDED.datasource_uids,
    datasource_types = EXCLUDED.datasource_types,
    metrics = EXCLUDED.metrics,
    metric_prefixes = EXCLUDED.metric_prefixes,
    selectors = EXCLUDED.selectors,
    services = EXCLUDED.services,
    tables = EXCLUDED.tables,
    data_panels = EXCLUDED.data_panels,
    unparsed = EXCLUDED.unparsed,
    truncated = EXCLUDED.truncated,
    indexed_at = now()
WHERE query_terms.subject_kind = 'observation'
   OR (query_terms.version, query_terms.extractor) < (EXCLUDED.version, EXCLUDED.extractor);
