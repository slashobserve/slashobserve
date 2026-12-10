-- +goose Up
UPDATE dashboard_views v SET
    day = (v.viewed_at AT TIME ZONE 'utc')::date,
    views = coalesce(v.views, 1),
    last_viewed_at = greatest(v.viewed_at, v.last_viewed_at, (
        SELECT w.seen_at FROM dashboard_viewers w
        WHERE w.workspace_id = v.workspace_id AND w.dashboard_id = v.dashboard_id AND w.user_id = v.user_id
    ));

ALTER TABLE dashboard_views DROP CONSTRAINT dashboard_views_pkey;

INSERT INTO dashboard_views (workspace_id, user_id, dashboard_id, day, views, last_viewed_at, viewed_at)
SELECT d.workspace_id, d.user_id, d.dashboard_id, d.day, 1, at.value, at.value
FROM dashboard_view_days d
CROSS JOIN LATERAL (
    SELECT least((d.day::timestamp AT TIME ZONE 'utc'), coalesce((
        SELECT max(v.last_viewed_at) FROM dashboard_views v
        WHERE v.workspace_id = d.workspace_id AND v.user_id = d.user_id AND v.dashboard_id = d.dashboard_id
    ), 'infinity'::timestamptz)) AS value
) at
WHERE NOT EXISTS (
    SELECT 1 FROM dashboard_views v
    WHERE v.workspace_id = d.workspace_id AND v.user_id = d.user_id AND v.dashboard_id = d.dashboard_id AND v.day = d.day
);

ALTER TABLE dashboard_views
    ALTER COLUMN day SET DEFAULT ((now() AT TIME ZONE 'utc')::date),
    ALTER COLUMN day SET NOT NULL,
    ALTER COLUMN views SET DEFAULT 1,
    ALTER COLUMN views SET NOT NULL,
    ALTER COLUMN last_viewed_at SET DEFAULT now(),
    ALTER COLUMN last_viewed_at SET NOT NULL,
    ADD CONSTRAINT dashboard_views_pkey PRIMARY KEY (dashboard_id, user_id, day);

CREATE OR REPLACE VIEW dashboard_health_status AS
SELECT d.id, d.title, d.created_at, d.folder_id,
  f.title AS folder_title, f.general AS folder_general, f.personal AS folder_personal,
  h.version AS checked_version, h.checked_at, coalesce(h.skipped, '')::text AS skipped,
  coalesce(h.issues, '[]'::jsonb)::jsonb AS issues,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"query_failed"}]'::jsonb)::boolean AS query_failed,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"no_data"}]'::jsonb)::boolean AS no_data,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"variable_failed"}]'::jsonb)::boolean AS variable_failed,
  (SELECT max(dv.last_viewed_at) FROM dashboard_views dv WHERE dv.workspace_id = current_setting('slashobserve.workspace_id')::uuid AND dv.dashboard_id = d.id)::timestamptz AS last_viewed_at,
  EXISTS (
    SELECT 1 FROM dashboards o
    WHERE o.workspace_id = current_setting('slashobserve.workspace_id')::uuid AND o.folder_id = d.folder_id AND o.id <> d.id AND lower(o.title) = lower(d.title)
  ) AS duplicate_title,
  coalesce(h.version < d.latest_version, false) AS outdated,
  (coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"query_failed"}]'::jsonb
    OR coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"no_data"}]'::jsonb
    OR coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"variable_failed"}]'::jsonb)::boolean AS old_check_problems
FROM dashboards d
JOIN folders f ON f.id = d.folder_id AND f.workspace_id = current_setting('slashobserve.workspace_id')::uuid
LEFT JOIN dashboard_health h ON h.dashboard_id = d.id AND h.workspace_id = current_setting('slashobserve.workspace_id')::uuid
WHERE d.workspace_id = current_setting('slashobserve.workspace_id')::uuid;

-- +goose Down
CREATE OR REPLACE VIEW dashboard_health_status AS
SELECT d.id, d.title, d.created_at, d.folder_id,
  f.title AS folder_title, f.general AS folder_general, f.personal AS folder_personal,
  h.version AS checked_version, h.checked_at, coalesce(h.skipped, '')::text AS skipped,
  coalesce(h.issues, '[]'::jsonb)::jsonb AS issues,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"query_failed"}]'::jsonb)::boolean AS query_failed,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"no_data"}]'::jsonb)::boolean AS no_data,
  (h.version >= d.latest_version AND coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"variable_failed"}]'::jsonb)::boolean AS variable_failed,
  (SELECT max(dv.viewed_at) FROM dashboard_views dv WHERE dv.workspace_id = current_setting('slashobserve.workspace_id')::uuid AND dv.dashboard_id = d.id)::timestamptz AS last_viewed_at,
  EXISTS (
    SELECT 1 FROM dashboards o
    WHERE o.workspace_id = current_setting('slashobserve.workspace_id')::uuid AND o.folder_id = d.folder_id AND o.id <> d.id AND lower(o.title) = lower(d.title)
  ) AS duplicate_title,
  coalesce(h.version < d.latest_version, false) AS outdated,
  (coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"query_failed"}]'::jsonb
    OR coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"no_data"}]'::jsonb
    OR coalesce(h.issues, '[]'::jsonb) @> '[{"kind":"variable_failed"}]'::jsonb)::boolean AS old_check_problems
FROM dashboards d
JOIN folders f ON f.id = d.folder_id AND f.workspace_id = current_setting('slashobserve.workspace_id')::uuid
LEFT JOIN dashboard_health h ON h.dashboard_id = d.id AND h.workspace_id = current_setting('slashobserve.workspace_id')::uuid
WHERE d.workspace_id = current_setting('slashobserve.workspace_id')::uuid;

INSERT INTO dashboard_view_days (workspace_id, dashboard_id, user_id, day)
SELECT workspace_id, dashboard_id, user_id, day FROM dashboard_views
ON CONFLICT DO NOTHING;

INSERT INTO dashboard_viewers (workspace_id, dashboard_id, user_id, seen_at)
SELECT workspace_id, dashboard_id, user_id, max(last_viewed_at) FROM dashboard_views
GROUP BY workspace_id, dashboard_id, user_id
ON CONFLICT (dashboard_id, user_id) DO UPDATE SET seen_at = greatest(dashboard_viewers.seen_at, EXCLUDED.seen_at);

UPDATE dashboard_views v SET viewed_at = a.at
FROM (
    SELECT workspace_id, user_id, dashboard_id, max(day) AS day, max(last_viewed_at) AS at
    FROM dashboard_views GROUP BY workspace_id, user_id, dashboard_id
) a
WHERE v.workspace_id = a.workspace_id AND v.user_id = a.user_id AND v.dashboard_id = a.dashboard_id AND v.day = a.day;

ALTER TABLE dashboard_views DROP CONSTRAINT dashboard_views_pkey;
DELETE FROM dashboard_views v
WHERE EXISTS (
    SELECT 1 FROM dashboard_views n
    WHERE n.workspace_id = v.workspace_id AND n.user_id = v.user_id AND n.dashboard_id = v.dashboard_id AND n.day > v.day
);
ALTER TABLE dashboard_views
    ALTER COLUMN day DROP NOT NULL,
    ALTER COLUMN day DROP DEFAULT,
    ALTER COLUMN views DROP NOT NULL,
    ALTER COLUMN views DROP DEFAULT,
    ALTER COLUMN last_viewed_at DROP NOT NULL,
    ALTER COLUMN last_viewed_at DROP DEFAULT,
    ADD CONSTRAINT dashboard_views_pkey PRIMARY KEY (user_id, dashboard_id);
