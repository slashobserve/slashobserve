-- +goose Up
CREATE TABLE model_provider_lists (
    workspace_id uuid NOT NULL REFERENCES workspaces(id) DEFAULT current_setting('slashobserve.workspace_id')::uuid,
    provider text NOT NULL,
    models jsonb NOT NULL DEFAULT '[]'::jsonb,
    fetched_at timestamp with time zone,
    failure text,
    hidden text[] NOT NULL DEFAULT '{}'::text[],
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT model_provider_lists_pkey PRIMARY KEY (workspace_id, provider)
);
ALTER TABLE model_provider_lists ENABLE ROW LEVEL SECURITY;
CREATE POLICY model_provider_lists_workspace ON model_provider_lists
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE model_providers DROP CONSTRAINT model_providers_models_check;

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM model_providers WHERE cardinality(models) = 0) THEN
        RAISE EXCEPTION 'cannot roll back 00048: a model provider has no typed models; give each one at least one model first';
    END IF;
END
$$;
-- +goose StatementEnd
ALTER TABLE model_providers ADD CONSTRAINT model_providers_models_check CHECK ((cardinality(models) > 0));
DROP POLICY model_provider_lists_workspace ON model_provider_lists;
DROP TABLE model_provider_lists;
