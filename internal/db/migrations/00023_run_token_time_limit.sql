-- +goose Up
ALTER TABLE run_tokens ADD COLUMN time_limited boolean DEFAULT false NOT NULL;

-- +goose Down
ALTER TABLE run_tokens DROP COLUMN time_limited;
