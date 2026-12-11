-- +goose Up
ALTER TABLE agents DROP CONSTRAINT agents_state_check;
ALTER TABLE agents ADD CONSTRAINT agents_state_check
    CHECK (state = ANY (ARRAY['active', 'paused', 'paused_budget', 'paused_admin', 'stopped_lost_access', 'unreachable']));

-- +goose Down
UPDATE agents SET state = 'paused' WHERE state = 'unreachable';
ALTER TABLE agents DROP CONSTRAINT agents_state_check;
ALTER TABLE agents ADD CONSTRAINT agents_state_check
    CHECK (state = ANY (ARRAY['active', 'paused', 'paused_budget', 'paused_admin', 'stopped_lost_access']));
