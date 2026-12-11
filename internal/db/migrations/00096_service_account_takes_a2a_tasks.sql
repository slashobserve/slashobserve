-- +goose Up
ALTER TABLE service_accounts ADD COLUMN takes_a2a_tasks boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE service_accounts DROP COLUMN takes_a2a_tasks;
