-- +goose Up
ALTER TABLE agents
    DROP CONSTRAINT agents_version_check,
    ADD CONSTRAINT agents_connection_check CHECK (builtin OR protocol <> 'mcp' OR num_nonnulls(grant_id, service_account_id) <= 1);

-- +goose Down
ALTER TABLE agents
    DROP CONSTRAINT agents_connection_check,
    ADD CONSTRAINT agents_version_check CHECK (version >= 1);
