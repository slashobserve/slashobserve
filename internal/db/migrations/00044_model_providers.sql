-- +goose Up
CREATE TABLE model_providers (
    workspace_id uuid NOT NULL REFERENCES workspaces(id) DEFAULT current_setting('slashobserve.workspace_id')::uuid,
    id uuid NOT NULL,
    uid text NOT NULL,
    kind text NOT NULL,
    label text NOT NULL,
    base_url text,
    key_ciphertext bytea,
    models text[] NOT NULL,
    default_effort text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT model_providers_pkey PRIMARY KEY (id),
    CONSTRAINT model_providers_kind_check CHECK ((kind = ANY (ARRAY['anthropic'::text, 'openai'::text, 'openai_compatible'::text]))),
    CONSTRAINT model_providers_models_check CHECK ((cardinality(models) > 0)),
    CONSTRAINT model_providers_compatible_url_check CHECK ((kind <> 'openai_compatible'::text OR base_url IS NOT NULL))
);
CREATE UNIQUE INDEX model_providers_uid_key ON model_providers (workspace_id, uid);
CREATE UNIQUE INDEX model_providers_label_key ON model_providers (workspace_id, lower(label));
ALTER TABLE model_providers ENABLE ROW LEVEL SECURITY;
CREATE POLICY model_providers_workspace ON model_providers
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose Down
DROP POLICY model_providers_workspace ON model_providers;
DROP TABLE model_providers;
