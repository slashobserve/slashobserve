-- +goose Up
CREATE TABLE agents (
    id uuid DEFAULT gen_random_uuid() NOT NULL PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) DEFAULT current_setting('slashobserve.workspace_id')::uuid,
    name text NOT NULL,
    owner_kind text NOT NULL,
    owner_id uuid NOT NULL,
    instructions text NOT NULL,
    datasource_uids text[] DEFAULT '{}' NOT NULL,
    folder_ids uuid[] DEFAULT '{}' NOT NULL,
    tools text[] DEFAULT '{}' NOT NULL,
    tell_user_ids uuid[] DEFAULT '{}' NOT NULL,
    tell_team_ids uuid[] DEFAULT '{}' NOT NULL,
    model text,
    effort text,
    activation text DEFAULT 'manual' NOT NULL,
    cost_cap_usd double precision NOT NULL,
    state text DEFAULT 'active' NOT NULL,
    observation_id uuid REFERENCES observations(id) ON DELETE SET NULL,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    updated_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT agents_owner_kind_check CHECK (owner_kind = ANY (ARRAY['user', 'service_account'])),
    CONSTRAINT agents_activation_check CHECK (activation = 'manual'),
    CONSTRAINT agents_state_check CHECK (state = ANY (ARRAY['active', 'paused', 'stopped_lost_access'])),
    CONSTRAINT agents_cost_cap_check CHECK (cost_cap_usd > 0 AND cost_cap_usd <= 10000)
);
CREATE UNIQUE INDEX agents_name_key ON agents USING btree (workspace_id, lower(name));
CREATE INDEX agents_listing_idx ON agents USING btree (workspace_id, updated_at DESC, id DESC);
CREATE INDEX agents_observation_idx ON agents USING btree (observation_id) WHERE observation_id IS NOT NULL;
ALTER TABLE agents ENABLE ROW LEVEL SECURITY;
CREATE POLICY agents_workspace ON agents
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose Down
DROP POLICY agents_workspace ON agents;
DROP TABLE agents;
