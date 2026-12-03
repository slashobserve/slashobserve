-- +goose Up
ALTER TABLE agent_requests ADD COLUMN conclude_requested_at timestamptz;
ALTER TABLE agent_requests ADD COLUMN extra_calls integer NOT NULL DEFAULT 0 CHECK (extra_calls >= 0);

-- +goose Down
ALTER TABLE agent_requests DROP COLUMN extra_calls;
ALTER TABLE agent_requests DROP COLUMN conclude_requested_at;
