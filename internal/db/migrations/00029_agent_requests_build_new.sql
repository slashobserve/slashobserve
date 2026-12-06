-- +goose Up
ALTER TABLE agent_requests ADD COLUMN build_new boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE agent_requests DROP COLUMN build_new;
