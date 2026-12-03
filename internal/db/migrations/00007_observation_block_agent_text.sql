-- +goose Up
ALTER TABLE observation_blocks ADD COLUMN agent_text boolean NOT NULL DEFAULT false;

UPDATE observation_blocks SET agent_text = true
WHERE kind = 'run' OR run_id IS NOT NULL OR origin = 'mcp' OR created_by_kind = 'service_account';

-- +goose Down
ALTER TABLE observation_blocks DROP COLUMN agent_text;
