-- name: LockModelProviders :exec
SELECT pg_advisory_xact_lock(hashtextextended(@key::text, 0));

-- name: InsertModelProvider :one
INSERT INTO model_providers (id, uid, kind, label, base_url, key_ciphertext, models, default_effort, provisioned)
VALUES (@id, @uid, @kind, @label, sqlc.narg('base_url'), sqlc.narg('key_ciphertext'), @models, sqlc.narg('default_effort'), @provisioned)
RETURNING *;

-- name: ListModelProviders :many
SELECT * FROM model_providers ORDER BY created_at, id;

-- name: GetModelProvider :one
SELECT * FROM model_providers WHERE id = @id;

-- name: GetModelProviderByUID :one
SELECT * FROM model_providers WHERE uid = @uid;

-- name: GetModelProviderForUpdate :one
SELECT * FROM model_providers WHERE id = @id FOR UPDATE;

-- name: UpdateModelProvider :one
UPDATE model_providers
SET label = @label,
  base_url = sqlc.narg('base_url'),
  models = @models,
  default_effort = sqlc.narg('default_effort'),
  key_ciphertext = CASE WHEN @replaces_key::boolean THEN sqlc.narg('key_ciphertext') ELSE key_ciphertext END,
  updated_at = now()
WHERE id = @id
RETURNING *;

-- name: UpdateProvisionedModelProvider :one
UPDATE model_providers
SET kind = @kind,
  label = @label,
  base_url = sqlc.narg('base_url'),
  models = @models,
  default_effort = sqlc.narg('default_effort'),
  key_ciphertext = sqlc.narg('key_ciphertext'),
  updated_at = now()
WHERE id = @id AND provisioned
RETURNING *;

-- name: DeleteModelProvider :execrows
DELETE FROM model_providers WHERE id = @id;

-- name: ModelProviderInUse :one
SELECT (
  EXISTS (SELECT 1 FROM agent_requests WHERE starts_with(model, @prefix::text) AND state IN ('queued', 'running', 'canceling'))
  OR EXISTS (SELECT 1 FROM chat_queued_turns WHERE starts_with(model, @prefix::text))
  OR EXISTS (SELECT 1 FROM agents WHERE starts_with(model, @prefix::text))
)::boolean AS in_use;

-- name: StoredModelInUse :one
SELECT (
  EXISTS (SELECT 1 FROM agent_requests WHERE model = @model::text AND state IN ('queued', 'running', 'canceling'))
  OR EXISTS (SELECT 1 FROM chat_queued_turns WHERE model = @model::text)
  OR EXISTS (SELECT 1 FROM agents WHERE model = @model::text)
)::boolean AS in_use;

-- name: CountStoredModelNames :one
SELECT
  (SELECT count(*) FROM agents WHERE model = @model::text)::bigint AS agents,
  (SELECT count(*) FROM agent_triggers WHERE agent_id IN (SELECT id FROM agents WHERE model = @model::text))::bigint AS triggers;

-- name: ListSealedModelProviderKeys :many
SELECT id, key_ciphertext FROM model_providers WHERE key_ciphertext IS NOT NULL ORDER BY id FOR UPDATE;

-- name: ResealModelProviderKey :exec
UPDATE model_providers SET key_ciphertext = @key_ciphertext WHERE id = @id;

-- name: ListModelProviderLists :many
SELECT * FROM model_provider_lists;

-- name: SaveFetchedModels :exec
INSERT INTO model_provider_lists (provider, models, fetched_at, failure)
VALUES (@provider, @models, @fetched_at, NULL)
ON CONFLICT (workspace_id, provider) DO UPDATE
SET models = EXCLUDED.models, fetched_at = EXCLUDED.fetched_at, failure = NULL, updated_at = now();

-- name: SaveModelListFailure :exec
INSERT INTO model_provider_lists (provider, failure)
VALUES (@provider, @failure)
ON CONFLICT (workspace_id, provider) DO UPDATE
SET failure = EXCLUDED.failure, updated_at = now();

-- name: SaveHiddenModels :exec
INSERT INTO model_provider_lists (provider, hidden)
VALUES (@provider, @hidden)
ON CONFLICT (workspace_id, provider) DO UPDATE
SET hidden = EXCLUDED.hidden, updated_at = now();

-- name: DeleteModelProviderList :exec
DELETE FROM model_provider_lists WHERE provider = @provider;

-- name: LockModelProviderForList :one
SELECT base_url, key_ciphertext FROM model_providers WHERE uid = @uid FOR SHARE;

-- name: GetModelProviderListForUpdate :one
SELECT * FROM model_provider_lists WHERE provider = @provider FOR UPDATE;

-- name: ClearModelList :exec
UPDATE model_provider_lists SET models = '[]'::jsonb, fetched_at = NULL, failure = NULL, updated_at = now() WHERE provider = @provider;
