-- +goose Up
CREATE TABLE workspace_settings (
    workspace_id uuid NOT NULL REFERENCES workspaces(id) DEFAULT current_setting('slashobserve.workspace_id')::uuid,
    key text NOT NULL,
    value text NOT NULL,
    source text DEFAULT 'workspace'::text NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT workspace_settings_pkey PRIMARY KEY (workspace_id, key),
    CONSTRAINT workspace_settings_source_check CHECK ((source = ANY (ARRAY['environment'::text, 'workspace'::text])))
);
ALTER TABLE workspace_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_settings_workspace ON workspace_settings
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose Down
DROP POLICY workspace_settings_workspace ON workspace_settings;
DROP TABLE workspace_settings;
