-- +goose Up
ALTER TABLE agent_requests ADD COLUMN model text;
ALTER TABLE chat_queued_turns ADD COLUMN model text;

-- +goose Down
ALTER TABLE chat_queued_turns DROP COLUMN model;
ALTER TABLE agent_requests DROP COLUMN model;
