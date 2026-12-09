-- name: InsertGrafanaConnection :one
INSERT INTO grafana_connections (id, name, url, token_ciphertext, created_by)
VALUES (@id, @name, @url, @token_ciphertext, @created_by)
RETURNING *;

-- name: GetGrafanaConnection :one
SELECT * FROM grafana_connections WHERE id = @id;

-- name: GetGrafanaConnectionForUpdate :one
SELECT * FROM grafana_connections WHERE id = @id FOR UPDATE;

-- name: ListGrafanaConnections :many
SELECT * FROM grafana_connections ORDER BY created_at, id LIMIT sqlc.narg('lim')::int OFFSET @row_offset::int;

-- name: CountGrafanaConnections :one
SELECT count(*) FROM grafana_connections;

-- name: UpdateGrafanaConnection :one
UPDATE grafana_connections
SET name = @name, url = @url, token_ciphertext = @token_ciphertext, updated_at = now(),
  last_test_at = CASE WHEN @reset_test::boolean THEN NULL ELSE last_test_at END,
  last_test_ok = CASE WHEN @reset_test::boolean THEN false ELSE last_test_ok END,
  last_test_message = CASE WHEN @reset_test::boolean THEN '' ELSE last_test_message END,
  last_test_failure_kind = CASE WHEN @reset_test::boolean THEN NULL ELSE last_test_failure_kind END
WHERE id = @id
RETURNING *;

-- name: DeleteGrafanaConnection :execrows
DELETE FROM grafana_connections WHERE id = @id;

-- name: SetGrafanaConnectionTest :one
UPDATE grafana_connections
SET last_test_at = now(), last_test_ok = @ok, last_test_message = @message, last_test_failure_kind = sqlc.narg('failure_kind')
WHERE id = @id
RETURNING *;
