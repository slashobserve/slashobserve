-- +goose Up
ALTER TABLE access_requests ADD COLUMN IF NOT EXISTS workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE access_requests ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE inbox_cursors ADD COLUMN IF NOT EXISTS workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE inbox_cursors ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE inbox_item_states ADD COLUMN IF NOT EXISTS workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE inbox_item_states ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE activity ADD CONSTRAINT activity_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE access_requests ADD CONSTRAINT access_requests_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE inbox_cursors ADD CONSTRAINT inbox_cursors_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE inbox_item_states ADD CONSTRAINT inbox_item_states_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE activity ADD CONSTRAINT activity_workspace_id_seq_key UNIQUE USING INDEX activity_workspace_id_seq_key;
ALTER TABLE inbox_cursors DROP CONSTRAINT inbox_cursors_pkey,
    ADD CONSTRAINT inbox_cursors_pkey PRIMARY KEY (workspace_id, user_id);
ALTER TABLE activity DROP CONSTRAINT activity_folder_id_fkey,
    ADD CONSTRAINT activity_folder_id_fkey FOREIGN KEY (workspace_id, folder_id) REFERENCES folders (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE access_requests DROP CONSTRAINT access_requests_dashboard_id_fkey,
    ADD CONSTRAINT access_requests_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE access_requests DROP CONSTRAINT access_requests_observation_id_fkey,
    ADD CONSTRAINT access_requests_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE access_requests DROP CONSTRAINT access_requests_activity_seq_fkey,
    ADD CONSTRAINT access_requests_activity_seq_fkey FOREIGN KEY (workspace_id, activity_seq) REFERENCES activity (workspace_id, seq) ON DELETE SET NULL (activity_seq) NOT VALID;
ALTER TABLE inbox_item_states DROP CONSTRAINT inbox_item_states_seq_fkey,
    ADD CONSTRAINT inbox_item_states_seq_fkey FOREIGN KEY (workspace_id, seq) REFERENCES activity (workspace_id, seq) ON DELETE CASCADE NOT VALID;
DROP INDEX activity_position_idx;
ALTER INDEX activity_position_ws_idx RENAME TO activity_position_idx;
DROP INDEX activity_inbox_idx;
ALTER INDEX activity_inbox_ws_idx RENAME TO activity_inbox_idx;
DROP INDEX activity_created_idx;
ALTER INDEX activity_created_ws_idx RENAME TO activity_created_idx;
DROP INDEX access_requests_requester_idx;
CREATE INDEX access_requests_requester_idx ON access_requests USING btree (workspace_id, requester_kind, requester_id) WHERE granted_at IS NULL;
ALTER TABLE activity ENABLE ROW LEVEL SECURITY;
CREATE POLICY activity_workspace ON activity
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE audit_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY audit_events_workspace ON audit_events
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE access_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY access_requests_workspace ON access_requests
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE inbox_cursors ENABLE ROW LEVEL SECURITY;
CREATE POLICY inbox_cursors_workspace ON inbox_cursors
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE inbox_item_states ENABLE ROW LEVEL SECURITY;
CREATE POLICY inbox_item_states_workspace ON inbox_item_states
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE activity VALIDATE CONSTRAINT activity_workspace_id_fkey;
ALTER TABLE access_requests VALIDATE CONSTRAINT access_requests_workspace_id_fkey;
ALTER TABLE inbox_cursors VALIDATE CONSTRAINT inbox_cursors_workspace_id_fkey;
ALTER TABLE inbox_item_states VALIDATE CONSTRAINT inbox_item_states_workspace_id_fkey;
ALTER TABLE activity VALIDATE CONSTRAINT activity_folder_id_fkey;
ALTER TABLE access_requests VALIDATE CONSTRAINT access_requests_dashboard_id_fkey;
ALTER TABLE access_requests VALIDATE CONSTRAINT access_requests_observation_id_fkey;
ALTER TABLE access_requests VALIDATE CONSTRAINT access_requests_activity_seq_fkey;
ALTER TABLE inbox_item_states VALIDATE CONSTRAINT inbox_item_states_seq_fkey;

-- +goose Down
DELETE FROM inbox_item_states WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM inbox_cursors WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM access_requests WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM activity WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
ALTER TABLE activity DROP CONSTRAINT activity_folder_id_fkey,
    ADD CONSTRAINT activity_folder_id_fkey FOREIGN KEY (folder_id) REFERENCES folders(id) ON DELETE CASCADE;
ALTER TABLE access_requests DROP CONSTRAINT access_requests_dashboard_id_fkey,
    ADD CONSTRAINT access_requests_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE access_requests DROP CONSTRAINT access_requests_observation_id_fkey,
    ADD CONSTRAINT access_requests_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE CASCADE;
ALTER TABLE access_requests DROP CONSTRAINT access_requests_activity_seq_fkey,
    ADD CONSTRAINT access_requests_activity_seq_fkey FOREIGN KEY (activity_seq) REFERENCES activity(seq) ON DELETE SET NULL;
ALTER TABLE inbox_item_states DROP CONSTRAINT inbox_item_states_seq_fkey,
    ADD CONSTRAINT inbox_item_states_seq_fkey FOREIGN KEY (seq) REFERENCES activity(seq) ON DELETE CASCADE;
DROP INDEX access_requests_requester_idx;
CREATE INDEX access_requests_requester_idx ON access_requests USING btree (requester_kind, requester_id) WHERE (granted_at IS NULL);
ALTER INDEX activity_created_idx RENAME TO activity_created_ws_idx;
CREATE INDEX activity_created_idx ON activity USING btree (created_at);
ALTER INDEX activity_inbox_idx RENAME TO activity_inbox_ws_idx;
CREATE INDEX activity_inbox_idx ON activity USING btree (xid, seq) WHERE (type = ANY (ARRAY['proposal.opened'::text, 'observation.block_added'::text, 'thread.mentioned'::text, 'thread.replied'::text, 'run.failed'::text, 'run.succeeded'::text, 'proposal.merged'::text, 'proposal.discarded'::text, 'access_request.opened'::text, 'datasource_access.requested'::text, 'saved_agent.woke'::text, 'saved_agent.wake_refused'::text]));
ALTER INDEX activity_position_idx RENAME TO activity_position_ws_idx;
CREATE INDEX activity_position_idx ON activity USING btree (xid, seq);
ALTER TABLE inbox_cursors DROP CONSTRAINT inbox_cursors_pkey,
    ADD CONSTRAINT inbox_cursors_pkey PRIMARY KEY (user_id);
ALTER TABLE activity DROP CONSTRAINT activity_workspace_id_seq_key;
DROP POLICY activity_workspace ON activity;
ALTER TABLE activity DISABLE ROW LEVEL SECURITY;
DROP POLICY audit_events_workspace ON audit_events;
ALTER TABLE audit_events DISABLE ROW LEVEL SECURITY;
DROP POLICY access_requests_workspace ON access_requests;
ALTER TABLE access_requests DISABLE ROW LEVEL SECURITY;
DROP POLICY inbox_cursors_workspace ON inbox_cursors;
ALTER TABLE inbox_cursors DISABLE ROW LEVEL SECURITY;
DROP POLICY inbox_item_states_workspace ON inbox_item_states;
ALTER TABLE inbox_item_states DISABLE ROW LEVEL SECURITY;
ALTER TABLE activity DROP CONSTRAINT activity_workspace_id_fkey;
ALTER TABLE access_requests DROP CONSTRAINT access_requests_workspace_id_fkey;
ALTER TABLE inbox_cursors DROP CONSTRAINT inbox_cursors_workspace_id_fkey;
ALTER TABLE inbox_item_states DROP CONSTRAINT inbox_item_states_workspace_id_fkey;
ALTER TABLE access_requests DROP COLUMN workspace_id;
ALTER TABLE inbox_cursors DROP COLUMN workspace_id;
ALTER TABLE inbox_item_states DROP COLUMN workspace_id;
