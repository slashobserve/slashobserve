-- +goose Up
ALTER TABLE webhooks ADD COLUMN assigned_to text;

-- +goose Down
ALTER TABLE webhooks DROP COLUMN assigned_to;
