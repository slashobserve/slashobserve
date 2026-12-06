-- +goose Up
ALTER TABLE agent_requests ADD COLUMN context jsonb;
ALTER TABLE chat_queued_turns ADD COLUMN context jsonb;

-- +goose Down
ALTER TABLE chat_queued_turns DROP COLUMN context;
ALTER TABLE agent_requests DROP COLUMN context;
