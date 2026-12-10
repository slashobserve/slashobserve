-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION schema_problems() RETURNS SETOF text
    LANGUAGE sql STABLE
    AS $$
    WITH tally (rule, side, workspace_id, n) AS (
        SELECT 'person_state star rows and dashboard_stars', 'new', workspace_id, count(*) FROM person_state WHERE kind = 'star' GROUP BY workspace_id
        UNION ALL SELECT 'person_state star rows and dashboard_stars', 'old', workspace_id, count(*) FROM dashboard_stars GROUP BY workspace_id
        UNION ALL SELECT 'person_state home rows and home_dashboards', 'new', workspace_id, count(*) FROM person_state WHERE kind = 'home' GROUP BY workspace_id
        UNION ALL SELECT 'person_state home rows and home_dashboards', 'old', workspace_id, count(*) FROM home_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'person_state inbox_item rows and inbox_item_states', 'new', workspace_id, count(*) FROM person_state WHERE kind = 'inbox_item' GROUP BY workspace_id
        UNION ALL SELECT 'person_state inbox_item rows and inbox_item_states', 'old', workspace_id, count(*) FROM inbox_item_states GROUP BY workspace_id
        UNION ALL SELECT 'person_state inbox_cursor rows and inbox_cursors', 'new', workspace_id, count(*) FROM person_state WHERE kind = 'inbox_cursor' GROUP BY workspace_id
        UNION ALL SELECT 'person_state inbox_cursor rows and inbox_cursors', 'old', workspace_id, count(*) FROM inbox_cursors GROUP BY workspace_id
        UNION ALL SELECT 'observation_links pin rows and observation_pins', 'new', workspace_id, count(*) FROM observation_links WHERE kind = 'pin' GROUP BY workspace_id
        UNION ALL SELECT 'observation_links pin rows and observation_pins', 'old', workspace_id, count(*) FROM observation_pins GROUP BY workspace_id
        UNION ALL SELECT 'observation_links link rows and observation_dashboards', 'new', workspace_id, count(*) FROM observation_links WHERE kind = 'link' GROUP BY workspace_id
        UNION ALL SELECT 'observation_links link rows and observation_dashboards', 'old', workspace_id, count(*) FROM observation_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'datasource access requests in access_requests and datasource_access_requests', 'new', workspace_id, count(*) FROM access_requests WHERE target_kind = 'datasource' GROUP BY workspace_id
        UNION ALL SELECT 'datasource access requests in access_requests and datasource_access_requests', 'old', workspace_id, count(*) FROM datasource_access_requests GROUP BY workspace_id
    )
    SELECT format('%s differ in workspace %s: %s in the new table, %s in the old one',
                  rule, workspace_id, COALESCE(sum(n) FILTER (WHERE side = 'new'), 0), COALESCE(sum(n) FILTER (WHERE side = 'old'), 0))
    FROM tally
    GROUP BY rule, workspace_id
    HAVING COALESCE(sum(n) FILTER (WHERE side = 'new'), 0) <> COALESCE(sum(n) FILTER (WHERE side = 'old'), 0)
    UNION ALL
    SELECT format('workspace %s holds %s access requests of a dashboard or observation without their target_kind and target_id', workspace_id, count(*))
    FROM access_requests
    WHERE (dashboard_id IS NOT NULL OR observation_id IS NOT NULL)
      AND (target_kind IS NULL OR target_id IS DISTINCT FROM COALESCE(dashboard_id, observation_id))
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s access requests with no decision that are no longer open', workspace_id, count(*))
    FROM access_requests r
    WHERE (dashboard_id IS NOT NULL OR observation_id IS NOT NULL) AND decision IS NULL AND NOT access_request_open(r)
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s dashboard_views rows without day, views or last_viewed_at', workspace_id, count(*))
    FROM dashboard_views
    WHERE day IS NULL OR views IS NULL OR last_viewed_at IS NULL
    GROUP BY workspace_id
    UNION ALL
    SELECT 'the audit export job state is behind audit_export_cursor'
    FROM audit_export_cursor c
    WHERE NOT EXISTS (
        SELECT 1 FROM jobs j
        WHERE j.name = 'audit_export' AND j.state ? 'xid' AND j.state ? 'seq'
          AND ((j.state ->> 'xid')::xid8, (j.state ->> 'seq')::bigint) >= (c.xid, c.seq)
    )
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    problems text;
BEGIN
    SELECT string_agg(problem, '; ' ORDER BY problem) INTO problems FROM schema_problems() AS problem;
    IF problems IS NOT NULL THEN
        RAISE EXCEPTION 'the v0.1.8 backfill left rows behind, so the upgrade stops: %', problems;
    END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION schema_problems();
