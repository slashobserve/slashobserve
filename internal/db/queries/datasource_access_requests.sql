-- name: LockDatasourceForAccessRequest :one
SELECT d.id, d.uid, d.name, d.audience FROM datasources d WHERE d.uid = @uid AND d.kind = 'query' FOR KEY SHARE;

-- name: LockDatasourceAccessSlot :exec
SELECT pg_advisory_xact_lock(hashtextextended('datasource_access:' || CAST(@datasource_id::uuid AS text) || ':' || CAST(@requester_id::uuid AS text), 0));

-- name: ExpireDatasourceAccessRequests :exec
UPDATE datasource_access_requests
SET decision = 'expired', decided_at = clock_timestamp()
WHERE datasource_id = @datasource_id AND requester_id = @requester_id AND decision IS NULL
  AND NOT datasource_access_request_open(datasource_access_requests);

-- name: OpenDatasourceAccessRequestFor :one
SELECT r.created_at FROM datasource_access_requests r
WHERE r.datasource_id = @datasource_id AND r.requester_id = @requester_id AND r.decision IS NULL;

-- name: InsertDatasourceAccessRequest :one
INSERT INTO datasource_access_requests (id, datasource_id, requester_id, requester_name, reason, activity_seq)
VALUES (@id, @datasource_id, @requester_id, @requester_name, @reason, @activity_seq)
RETURNING created_at;

-- name: GetDatasourceAccessRequest :one
SELECT r.id, d.uid, d.name AS datasource_name, d.audience, r.requester_id, r.requester_name, r.reason, r.created_at,
       datasource_access_request_open(r)::boolean AS open, r.decision
FROM datasource_access_requests r
JOIN datasources d ON d.id = r.datasource_id AND d.kind = 'query'
WHERE r.id = @id;

-- name: ListOpenDatasourceAccessRequests :many
SELECT r.id, d.uid, r.requester_id, r.requester_name, r.reason, r.created_at
FROM datasource_access_requests r
JOIN datasources d ON d.id = r.datasource_id AND d.kind = 'query'
WHERE d.uid = @uid AND datasource_access_request_open(r)
ORDER BY r.created_at DESC, r.id DESC
LIMIT @row_limit;

-- name: DecideDatasourceAccessRequest :one
UPDATE datasource_access_requests r
SET decision = @decision::text, decided_at = clock_timestamp(), decided_by_kind = @decided_by_kind::text, decided_by_id = @decided_by_id, decided_by_name = @decided_by_name
WHERE r.id = @id AND r.decision IS NULL
RETURNING r.id, r.requester_id, r.requester_name;

-- name: GrantDatasourceAccessRequests :many
UPDATE datasource_access_requests r
SET decision = 'granted', decided_at = clock_timestamp(), decided_by_kind = @decided_by_kind::text, decided_by_id = @decided_by_id, decided_by_name = @decided_by_name
WHERE r.datasource_id = @datasource_id AND r.decision IS NULL
RETURNING r.id, r.requester_id, r.requester_name;

-- name: InboxDatasourceAccessTexts :many
SELECT r.id, r.reason, d.name AS datasource_name
FROM datasource_access_requests r
JOIN datasources d ON d.id = r.datasource_id AND d.kind = 'query'
WHERE r.id = ANY(@ids::uuid[]);
