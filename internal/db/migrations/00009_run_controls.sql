-- +goose Up
ALTER TABLE agent_requests ADD COLUMN conclude_requested_at timestamptz;

-- +goose Down
ALTER TABLE agent_requests DROP COLUMN conclude_requested_at;
