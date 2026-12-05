-- +goose Up
ALTER TABLE agent_requests ADD COLUMN effort text;
ALTER TABLE chat_queued_turns ADD COLUMN effort text;

-- +goose Down
ALTER TABLE chat_queued_turns DROP COLUMN effort;
ALTER TABLE agent_requests DROP COLUMN effort;
