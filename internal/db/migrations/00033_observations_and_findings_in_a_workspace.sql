-- +goose Up
ALTER TABLE observations ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE observations ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE observations ADD CONSTRAINT observations_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE observations ADD CONSTRAINT observations_workspace_id_id_key UNIQUE (workspace_id, id);
ALTER TABLE observation_blocks ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE observation_blocks ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE observation_blocks ADD CONSTRAINT observation_blocks_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE observation_blocks ADD CONSTRAINT observation_blocks_workspace_id_id_key UNIQUE (workspace_id, id);
ALTER TABLE observation_dashboards ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE observation_dashboards ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE observation_dashboards ADD CONSTRAINT observation_dashboards_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE observation_pins ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE observation_pins ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE observation_pins ADD CONSTRAINT observation_pins_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE observation_rcas ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE observation_rcas ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE observation_rcas ADD CONSTRAINT observation_rcas_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE observation_rcas ADD CONSTRAINT observation_rcas_workspace_id_id_key UNIQUE (workspace_id, id);
ALTER TABLE snapshots ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE snapshots ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE snapshots ADD CONSTRAINT snapshots_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE snapshots ADD CONSTRAINT snapshots_workspace_id_id_key UNIQUE (workspace_id, id);
ALTER TABLE evidence_pins ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE evidence_pins ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE evidence_pins ADD CONSTRAINT evidence_pins_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE findings ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE findings ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE findings ADD CONSTRAINT findings_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE public_links ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE public_links ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE public_links ADD CONSTRAINT public_links_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE annotations ADD CONSTRAINT annotations_workspace_id_id_key UNIQUE (workspace_id, id);

ALTER TABLE observations DROP CONSTRAINT observations_folder_id_fkey,
    ADD CONSTRAINT observations_folder_id_fkey FOREIGN KEY (workspace_id, folder_id) REFERENCES folders (workspace_id, id) ON DELETE RESTRICT;
ALTER TABLE observation_blocks DROP CONSTRAINT observation_blocks_observation_id_fkey,
    ADD CONSTRAINT observation_blocks_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE observation_blocks DROP CONSTRAINT observation_blocks_snapshot_id_fkey,
    ADD CONSTRAINT observation_blocks_snapshot_id_fkey FOREIGN KEY (workspace_id, snapshot_id) REFERENCES snapshots (workspace_id, id) NOT VALID;
ALTER TABLE observation_dashboards DROP CONSTRAINT observation_dashboards_observation_id_fkey,
    ADD CONSTRAINT observation_dashboards_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE observation_dashboards DROP CONSTRAINT observation_dashboards_block_id_fkey,
    ADD CONSTRAINT observation_dashboards_block_id_fkey FOREIGN KEY (workspace_id, block_id) REFERENCES observation_blocks (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE observation_dashboards DROP CONSTRAINT observation_dashboards_dashboard_id_fkey,
    ADD CONSTRAINT observation_dashboards_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE observation_pins DROP CONSTRAINT observation_pins_observation_id_fkey,
    ADD CONSTRAINT observation_pins_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE observation_pins DROP CONSTRAINT observation_pins_dashboard_id_fkey,
    ADD CONSTRAINT observation_pins_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE observation_pins DROP CONSTRAINT observation_pins_annotation_id_fkey,
    ADD CONSTRAINT observation_pins_annotation_id_fkey FOREIGN KEY (workspace_id, annotation_id) REFERENCES annotations (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE observation_rcas DROP CONSTRAINT observation_rcas_observation_id_fkey,
    ADD CONSTRAINT observation_rcas_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE snapshots DROP CONSTRAINT snapshots_observation_id_fkey,
    ADD CONSTRAINT snapshots_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE evidence_pins DROP CONSTRAINT evidence_pins_observation_id_fkey,
    ADD CONSTRAINT evidence_pins_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE evidence_pins DROP CONSTRAINT evidence_pins_block_id_fkey,
    ADD CONSTRAINT evidence_pins_block_id_fkey FOREIGN KEY (workspace_id, block_id) REFERENCES observation_blocks (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE findings DROP CONSTRAINT findings_observation_id_fkey,
    ADD CONSTRAINT findings_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE findings DROP CONSTRAINT findings_dashboard_id_fkey,
    ADD CONSTRAINT findings_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE findings DROP CONSTRAINT findings_folder_id_fkey,
    ADD CONSTRAINT findings_folder_id_fkey FOREIGN KEY (workspace_id, folder_id) REFERENCES folders (workspace_id, id) ON DELETE RESTRICT;
ALTER TABLE findings DROP CONSTRAINT findings_ask_dashboard_id_fkey,
    ADD CONSTRAINT findings_ask_dashboard_id_fkey FOREIGN KEY (workspace_id, ask_dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE SET NULL (ask_dashboard_id);
ALTER TABLE findings DROP CONSTRAINT findings_annotation_id_fkey,
    ADD CONSTRAINT findings_annotation_id_fkey FOREIGN KEY (workspace_id, annotation_id) REFERENCES annotations (workspace_id, id) ON DELETE SET NULL (annotation_id);
ALTER TABLE public_links DROP CONSTRAINT public_links_dashboard_id_fkey,
    ADD CONSTRAINT public_links_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE public_links DROP CONSTRAINT public_links_rca_id_fkey,
    ADD CONSTRAINT public_links_rca_id_fkey FOREIGN KEY (workspace_id, rca_id) REFERENCES observation_rcas (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE query_terms DROP CONSTRAINT query_terms_dashboard_id_fkey,
    ADD CONSTRAINT query_terms_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE query_terms DROP CONSTRAINT query_terms_observation_id_fkey,
    ADD CONSTRAINT query_terms_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE agents DROP CONSTRAINT agents_observation_id_fkey,
    ADD CONSTRAINT agents_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE SET NULL (observation_id);

DROP INDEX observations_updated_idx;
CREATE INDEX observations_updated_idx ON observations USING btree (workspace_id, updated_at DESC, id DESC);
DROP INDEX findings_creator_idx;
CREATE INDEX findings_creator_idx ON findings USING btree (workspace_id, created_by_id, created_at DESC, id DESC);

ALTER TABLE observations ENABLE ROW LEVEL SECURITY;
CREATE POLICY observations_workspace ON observations
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE observation_blocks ENABLE ROW LEVEL SECURITY;
CREATE POLICY observation_blocks_workspace ON observation_blocks
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE observation_dashboards ENABLE ROW LEVEL SECURITY;
CREATE POLICY observation_dashboards_workspace ON observation_dashboards
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE observation_pins ENABLE ROW LEVEL SECURITY;
CREATE POLICY observation_pins_workspace ON observation_pins
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE observation_rcas ENABLE ROW LEVEL SECURITY;
CREATE POLICY observation_rcas_workspace ON observation_rcas
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE snapshots ENABLE ROW LEVEL SECURITY;
CREATE POLICY snapshots_workspace ON snapshots
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE evidence_pins ENABLE ROW LEVEL SECURITY;
CREATE POLICY evidence_pins_workspace ON evidence_pins
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE findings ENABLE ROW LEVEL SECURITY;
CREATE POLICY findings_workspace ON findings
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE public_links ENABLE ROW LEVEL SECURITY;
CREATE POLICY public_links_workspace ON public_links
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE evidence_pins VALIDATE CONSTRAINT evidence_pins_workspace_id_fkey;
ALTER TABLE evidence_pins VALIDATE CONSTRAINT evidence_pins_observation_id_fkey;
ALTER TABLE evidence_pins VALIDATE CONSTRAINT evidence_pins_block_id_fkey;
ALTER TABLE observation_blocks VALIDATE CONSTRAINT observation_blocks_workspace_id_fkey;
ALTER TABLE observation_blocks VALIDATE CONSTRAINT observation_blocks_observation_id_fkey;
ALTER TABLE observation_blocks VALIDATE CONSTRAINT observation_blocks_snapshot_id_fkey;

-- +goose Down
DELETE FROM public_links WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM evidence_pins WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM observation_dashboards WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM observation_pins WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM findings WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM observation_blocks WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM observation_rcas WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM snapshots WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM observations WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';

ALTER TABLE observations DROP CONSTRAINT observations_folder_id_fkey,
    ADD CONSTRAINT observations_folder_id_fkey FOREIGN KEY (folder_id) REFERENCES folders(id) ON DELETE RESTRICT;
ALTER TABLE observation_blocks DROP CONSTRAINT observation_blocks_observation_id_fkey,
    ADD CONSTRAINT observation_blocks_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE CASCADE;
ALTER TABLE observation_blocks DROP CONSTRAINT observation_blocks_snapshot_id_fkey,
    ADD CONSTRAINT observation_blocks_snapshot_id_fkey FOREIGN KEY (snapshot_id) REFERENCES snapshots(id);
ALTER TABLE observation_dashboards DROP CONSTRAINT observation_dashboards_observation_id_fkey,
    ADD CONSTRAINT observation_dashboards_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE CASCADE;
ALTER TABLE observation_dashboards DROP CONSTRAINT observation_dashboards_block_id_fkey,
    ADD CONSTRAINT observation_dashboards_block_id_fkey FOREIGN KEY (block_id) REFERENCES observation_blocks(id) ON DELETE CASCADE;
ALTER TABLE observation_dashboards DROP CONSTRAINT observation_dashboards_dashboard_id_fkey,
    ADD CONSTRAINT observation_dashboards_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE observation_pins DROP CONSTRAINT observation_pins_observation_id_fkey,
    ADD CONSTRAINT observation_pins_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE CASCADE;
ALTER TABLE observation_pins DROP CONSTRAINT observation_pins_dashboard_id_fkey,
    ADD CONSTRAINT observation_pins_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE observation_pins DROP CONSTRAINT observation_pins_annotation_id_fkey,
    ADD CONSTRAINT observation_pins_annotation_id_fkey FOREIGN KEY (annotation_id) REFERENCES annotations(id) ON DELETE CASCADE;
ALTER TABLE observation_rcas DROP CONSTRAINT observation_rcas_observation_id_fkey,
    ADD CONSTRAINT observation_rcas_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE CASCADE;
ALTER TABLE snapshots DROP CONSTRAINT snapshots_observation_id_fkey,
    ADD CONSTRAINT snapshots_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE CASCADE;
ALTER TABLE evidence_pins DROP CONSTRAINT evidence_pins_observation_id_fkey,
    ADD CONSTRAINT evidence_pins_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE CASCADE;
ALTER TABLE evidence_pins DROP CONSTRAINT evidence_pins_block_id_fkey,
    ADD CONSTRAINT evidence_pins_block_id_fkey FOREIGN KEY (block_id) REFERENCES observation_blocks(id) ON DELETE CASCADE;
ALTER TABLE findings DROP CONSTRAINT findings_observation_id_fkey,
    ADD CONSTRAINT findings_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE CASCADE;
ALTER TABLE findings DROP CONSTRAINT findings_dashboard_id_fkey,
    ADD CONSTRAINT findings_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE findings DROP CONSTRAINT findings_folder_id_fkey,
    ADD CONSTRAINT findings_folder_id_fkey FOREIGN KEY (folder_id) REFERENCES folders(id) ON DELETE RESTRICT;
ALTER TABLE findings DROP CONSTRAINT findings_ask_dashboard_id_fkey,
    ADD CONSTRAINT findings_ask_dashboard_id_fkey FOREIGN KEY (ask_dashboard_id) REFERENCES dashboards(id) ON DELETE SET NULL;
ALTER TABLE findings DROP CONSTRAINT findings_annotation_id_fkey,
    ADD CONSTRAINT findings_annotation_id_fkey FOREIGN KEY (annotation_id) REFERENCES annotations(id) ON DELETE SET NULL;
ALTER TABLE public_links DROP CONSTRAINT public_links_dashboard_id_fkey,
    ADD CONSTRAINT public_links_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE public_links DROP CONSTRAINT public_links_rca_id_fkey,
    ADD CONSTRAINT public_links_rca_id_fkey FOREIGN KEY (rca_id) REFERENCES observation_rcas(id) ON DELETE CASCADE;
ALTER TABLE query_terms DROP CONSTRAINT query_terms_dashboard_id_fkey,
    ADD CONSTRAINT query_terms_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE query_terms DROP CONSTRAINT query_terms_observation_id_fkey,
    ADD CONSTRAINT query_terms_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE CASCADE;
ALTER TABLE agents DROP CONSTRAINT agents_observation_id_fkey,
    ADD CONSTRAINT agents_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE SET NULL;

DROP INDEX observations_updated_idx;
CREATE INDEX observations_updated_idx ON observations USING btree (updated_at DESC, id DESC);
DROP INDEX findings_creator_idx;
CREATE INDEX findings_creator_idx ON findings USING btree (created_by_id, created_at DESC, id DESC);

ALTER TABLE annotations DROP CONSTRAINT annotations_workspace_id_id_key;
DROP POLICY public_links_workspace ON public_links;
ALTER TABLE public_links DISABLE ROW LEVEL SECURITY;
ALTER TABLE public_links DROP COLUMN workspace_id;
DROP POLICY findings_workspace ON findings;
ALTER TABLE findings DISABLE ROW LEVEL SECURITY;
ALTER TABLE findings DROP COLUMN workspace_id;
DROP POLICY evidence_pins_workspace ON evidence_pins;
ALTER TABLE evidence_pins DISABLE ROW LEVEL SECURITY;
ALTER TABLE evidence_pins DROP COLUMN workspace_id;
DROP POLICY snapshots_workspace ON snapshots;
ALTER TABLE snapshots DISABLE ROW LEVEL SECURITY;
ALTER TABLE snapshots DROP CONSTRAINT snapshots_workspace_id_id_key;
ALTER TABLE snapshots DROP COLUMN workspace_id;
DROP POLICY observation_rcas_workspace ON observation_rcas;
ALTER TABLE observation_rcas DISABLE ROW LEVEL SECURITY;
ALTER TABLE observation_rcas DROP CONSTRAINT observation_rcas_workspace_id_id_key;
ALTER TABLE observation_rcas DROP COLUMN workspace_id;
DROP POLICY observation_pins_workspace ON observation_pins;
ALTER TABLE observation_pins DISABLE ROW LEVEL SECURITY;
ALTER TABLE observation_pins DROP COLUMN workspace_id;
DROP POLICY observation_dashboards_workspace ON observation_dashboards;
ALTER TABLE observation_dashboards DISABLE ROW LEVEL SECURITY;
ALTER TABLE observation_dashboards DROP COLUMN workspace_id;
DROP POLICY observation_blocks_workspace ON observation_blocks;
ALTER TABLE observation_blocks DISABLE ROW LEVEL SECURITY;
ALTER TABLE observation_blocks DROP CONSTRAINT observation_blocks_workspace_id_id_key;
ALTER TABLE observation_blocks DROP COLUMN workspace_id;
DROP POLICY observations_workspace ON observations;
ALTER TABLE observations DISABLE ROW LEVEL SECURITY;
ALTER TABLE observations DROP CONSTRAINT observations_workspace_id_id_key;
ALTER TABLE observations DROP COLUMN workspace_id;
