-- +goose Up
INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id, created_at, updated_at)
SELECT workspace_id, user_id, 'star', 'dashboard', dashboard_id, starred_at, starred_at FROM dashboard_stars
ON CONFLICT DO NOTHING;

INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id, created_at, updated_at)
SELECT workspace_id, user_id, 'home', 'dashboard', dashboard_id, set_at, set_at FROM home_dashboards
ON CONFLICT DO NOTHING;

INSERT INTO person_state (workspace_id, user_id, kind, seq, unread, done, created_at, updated_at)
SELECT workspace_id, user_id, 'inbox_item', seq, unread, done, updated_at, updated_at FROM inbox_item_states
ON CONFLICT DO NOTHING;

INSERT INTO person_state (workspace_id, user_id, kind, read_xid, read_seq, created_at, updated_at)
SELECT workspace_id, user_id, 'inbox_cursor', read_xid, read_seq, updated_at, updated_at FROM inbox_cursors
ON CONFLICT DO NOTHING;

INSERT INTO observation_links (workspace_id, observation_id, kind, dashboard_id, annotation_id, created_at)
SELECT workspace_id, observation_id, 'pin', dashboard_id, annotation_id, created_at FROM observation_pins
ON CONFLICT DO NOTHING;

INSERT INTO observation_links (workspace_id, observation_id, kind, dashboard_id, block_id, created_by_kind, created_by_id, created_at)
SELECT workspace_id, observation_id, 'link', dashboard_id, block_id, created_by_kind, created_by_id, created_at FROM observation_dashboards
ON CONFLICT DO NOTHING;

WITH latest AS (
    SELECT v.workspace_id, v.user_id, v.dashboard_id,
        greatest(v.viewed_at, coalesce((SELECT w.seen_at FROM dashboard_viewers w WHERE w.workspace_id = v.workspace_id AND w.dashboard_id = v.dashboard_id AND w.user_id = v.user_id), v.viewed_at)) AS at
    FROM dashboard_views v
    WHERE v.last_viewed_at IS NULL
)
UPDATE dashboard_views v SET
    day = (l.at AT TIME ZONE 'utc')::date,
    views = 1,
    last_viewed_at = l.at
FROM latest l
WHERE v.workspace_id = l.workspace_id AND v.user_id = l.user_id AND v.dashboard_id = l.dashboard_id;

UPDATE access_requests SET
    target_kind = CASE WHEN dashboard_id IS NOT NULL THEN 'dashboard' ELSE 'observation' END,
    target_id = coalesce(dashboard_id, observation_id),
    decision = CASE WHEN granted_at IS NOT NULL THEN 'granted' WHEN NOT access_request_open(access_requests) THEN 'expired' END,
    decided_at = CASE WHEN granted_at IS NOT NULL THEN granted_at WHEN NOT access_request_open(access_requests) THEN least(created_at + interval '30 days', clock_timestamp()) END,
    decided_by_kind = granted_by_kind,
    decided_by_id = granted_by_id
WHERE target_kind IS NULL AND (dashboard_id IS NOT NULL OR observation_id IS NOT NULL);

INSERT INTO access_requests (id, workspace_id, target_kind, target_id, requester_kind, requester_id, requester_name, note, granters, activity_seq, created_at, decision, decided_at, decided_by_kind, decided_by_id, decided_by_name)
SELECT r.id, r.workspace_id, 'datasource', r.datasource_id, 'user', r.requester_id, r.requester_name, r.reason, '{}',
    (SELECT a.seq FROM activity a WHERE a.workspace_id = r.workspace_id AND a.seq = r.activity_seq),
    r.created_at, r.decision, r.decided_at, r.decided_by_kind, r.decided_by_id, r.decided_by_name
FROM datasource_access_requests r
ON CONFLICT DO NOTHING;

-- +goose Down
UPDATE dashboard_views SET day = NULL, views = NULL, last_viewed_at = NULL;
DELETE FROM access_requests WHERE target_kind = 'datasource';
UPDATE access_requests SET target_kind = NULL, target_id = NULL, decision = NULL, decided_at = NULL, decided_by_kind = NULL, decided_by_id = NULL
WHERE target_kind IN ('dashboard', 'observation');
DELETE FROM observation_links;
DELETE FROM person_state WHERE kind IN ('star', 'home', 'inbox_item', 'inbox_cursor');
