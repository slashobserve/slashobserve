-- +goose Up
ALTER TABLE findings ADD COLUMN existing jsonb;

-- +goose Down
ALTER TABLE findings DROP COLUMN existing;
