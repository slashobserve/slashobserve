-- +goose Up
CREATE INDEX agent_requests_saved_agent_idx ON agent_requests USING btree ((scope #>> '{agent,id}'), created_at DESC, id DESC)
    WHERE scope #>> '{agent,id}' IS NOT NULL;

-- +goose Down
DROP INDEX agent_requests_saved_agent_idx;
