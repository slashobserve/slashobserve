-- name: SetRunEventsLockTimeout :exec
SELECT set_config('lock_timeout', @timeout::text, true);

-- name: AddRunEventsPartition :one
SELECT run_events_add_partition(@month::date);

-- name: ListRunEventsPartitions :many
SELECT c.relname::text AS name
FROM pg_catalog.pg_inherits i JOIN pg_catalog.pg_class c ON c.oid = i.inhrelid
WHERE i.inhparent = 'run_events'::regclass
ORDER BY c.relname;
