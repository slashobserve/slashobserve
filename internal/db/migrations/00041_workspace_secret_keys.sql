-- +goose Up
CREATE TABLE workspace_secret_keys (
    workspace_id uuid NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE DEFAULT current_setting('slashobserve.workspace_id')::uuid,
    version integer NOT NULL,
    sealed_key bytea NOT NULL,
    state text DEFAULT 'active'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    retired_at timestamp with time zone,
    CONSTRAINT workspace_secret_keys_pkey PRIMARY KEY (workspace_id, version),
    CONSTRAINT workspace_secret_keys_version_check CHECK ((version > 0)),
    CONSTRAINT workspace_secret_keys_state_check CHECK ((state = ANY (ARRAY['active'::text, 'retired'::text]))),
    CONSTRAINT workspace_secret_keys_retired_check CHECK (((state = 'retired'::text) = (retired_at IS NOT NULL)))
);
CREATE UNIQUE INDEX workspace_secret_keys_one_active ON workspace_secret_keys (workspace_id) WHERE (state = 'active'::text);
ALTER TABLE workspace_secret_keys ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_secret_keys_workspace ON workspace_secret_keys
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose Down
DROP POLICY workspace_secret_keys_workspace ON workspace_secret_keys;
DROP TABLE workspace_secret_keys;
