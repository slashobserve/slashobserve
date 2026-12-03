-- +goose Up
ALTER TABLE agent_requests ADD COLUMN model text;

-- +goose Down
ALTER TABLE agent_requests DROP COLUMN model;
