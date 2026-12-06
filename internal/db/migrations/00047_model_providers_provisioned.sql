-- +goose Up
ALTER TABLE model_providers ADD COLUMN provisioned boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE model_providers DROP COLUMN provisioned;
