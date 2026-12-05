-- +goose Up
CREATE TABLE query_terms (
    workspace_id uuid DEFAULT current_setting('slashobserve.workspace_id')::uuid NOT NULL,
    subject_kind text NOT NULL,
    dashboard_id uuid,
    observation_id uuid,
    version integer NOT NULL,
    extractor smallint NOT NULL,
    datasource_uids text[] NOT NULL,
    datasource_types text[] NOT NULL,
    metrics text[] NOT NULL,
    metric_prefixes text[] NOT NULL,
    selectors text[] NOT NULL,
    services text[] NOT NULL,
    tables text[] NOT NULL,
    data_panels integer NOT NULL,
    unparsed integer NOT NULL,
    truncated boolean NOT NULL,
    indexed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT query_terms_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id),
    CONSTRAINT query_terms_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE,
    CONSTRAINT query_terms_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE CASCADE,
    CONSTRAINT query_terms_subject_kind_check CHECK ((subject_kind = ANY (ARRAY['dashboard'::text, 'observation'::text]))),
    CONSTRAINT query_terms_subject_check CHECK (((subject_kind = 'dashboard') = (dashboard_id IS NOT NULL)) AND ((subject_kind = 'observation') = (observation_id IS NOT NULL)))
);

CREATE UNIQUE INDEX query_terms_dashboard_key ON query_terms USING btree (workspace_id, dashboard_id);
CREATE UNIQUE INDEX query_terms_observation_key ON query_terms USING btree (workspace_id, observation_id);
CREATE INDEX query_terms_metrics ON query_terms USING gin (metrics);
CREATE INDEX query_terms_prefixes ON query_terms USING gin (metric_prefixes);
CREATE INDEX query_terms_selectors ON query_terms USING gin (selectors);
CREATE INDEX query_terms_services ON query_terms USING gin (services);

ALTER TABLE query_terms ENABLE ROW LEVEL SECURITY;
CREATE POLICY query_terms_workspace ON query_terms
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose Down
DROP TABLE query_terms;
