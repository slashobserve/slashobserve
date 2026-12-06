-- +goose Up
ALTER TABLE agents
    ADD COLUMN monthly_cap_usd double precision NOT NULL DEFAULT 50,
    ADD COLUMN state_changed_at timestamp with time zone NOT NULL DEFAULT clock_timestamp(),
    ADD CONSTRAINT agents_monthly_cap_check CHECK (monthly_cap_usd > 0 AND monthly_cap_usd <= 100000);
UPDATE agents SET monthly_cap_usd = GREATEST(50, cost_cap_usd);
ALTER TABLE agents DROP CONSTRAINT agents_state_check;
ALTER TABLE agents ADD CONSTRAINT agents_state_check
    CHECK (state = ANY (ARRAY['active', 'paused', 'paused_budget', 'paused_admin', 'stopped_lost_access']));

-- +goose Down
UPDATE agents SET state = 'paused' WHERE state IN ('paused_budget', 'paused_admin');
ALTER TABLE agents DROP CONSTRAINT agents_state_check;
ALTER TABLE agents ADD CONSTRAINT agents_state_check
    CHECK (state = ANY (ARRAY['active', 'paused', 'stopped_lost_access']));
ALTER TABLE agents
    DROP CONSTRAINT agents_monthly_cap_check,
    DROP COLUMN state_changed_at,
    DROP COLUMN monthly_cap_usd;
