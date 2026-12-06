-- +goose Up
ALTER TABLE threads ADD COLUMN IF NOT EXISTS workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE threads ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE threads ADD CONSTRAINT threads_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE threads ADD CONSTRAINT threads_workspace_id_id_key UNIQUE USING INDEX threads_workspace_id_id_key;
ALTER TABLE thread_messages ADD COLUMN IF NOT EXISTS workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE thread_messages ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE thread_messages ADD CONSTRAINT thread_messages_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE thread_messages ADD CONSTRAINT thread_messages_workspace_id_id_key UNIQUE USING INDEX thread_messages_workspace_id_id_key;
ALTER TABLE thread_mentions ADD CONSTRAINT thread_mentions_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE thread_reads ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE thread_reads ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE thread_reads ADD CONSTRAINT thread_reads_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);

ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_comment_id_fkey,
    ADD CONSTRAINT agent_requests_comment_id_fkey FOREIGN KEY (workspace_id, comment_id) REFERENCES threads (workspace_id, id) ON DELETE SET NULL (comment_id);
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_thread_message_id_fkey,
    ADD CONSTRAINT agent_requests_thread_message_id_fkey FOREIGN KEY (workspace_id, thread_message_id) REFERENCES thread_messages (workspace_id, id) ON DELETE SET NULL (thread_message_id);
ALTER TABLE thread_mentions DROP CONSTRAINT thread_mentions_message_id_fkey,
    ADD CONSTRAINT thread_mentions_message_id_fkey FOREIGN KEY (workspace_id, message_id) REFERENCES thread_messages (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE thread_mentions DROP CONSTRAINT thread_mentions_agent_service_account_id_fkey,
    ADD CONSTRAINT thread_mentions_agent_service_account_id_fkey FOREIGN KEY (workspace_id, agent_service_account_id) REFERENCES service_accounts (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE thread_messages DROP CONSTRAINT thread_messages_observation_block_id_fkey,
    ADD CONSTRAINT thread_messages_observation_block_id_fkey FOREIGN KEY (workspace_id, observation_block_id) REFERENCES observation_blocks (workspace_id, id) ON DELETE SET NULL (observation_block_id) NOT VALID;
ALTER TABLE thread_messages DROP CONSTRAINT thread_messages_reply_to_id_fkey,
    ADD CONSTRAINT thread_messages_reply_to_id_fkey FOREIGN KEY (workspace_id, reply_to_id) REFERENCES thread_messages (workspace_id, id) ON DELETE SET NULL (reply_to_id) NOT VALID;
ALTER TABLE thread_messages DROP CONSTRAINT thread_messages_run_id_fkey,
    ADD CONSTRAINT thread_messages_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (run_id) NOT VALID;
ALTER TABLE thread_messages DROP CONSTRAINT thread_messages_thread_id_fkey,
    ADD CONSTRAINT thread_messages_thread_id_fkey FOREIGN KEY (workspace_id, thread_id) REFERENCES threads (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE thread_reads DROP CONSTRAINT thread_reads_thread_id_fkey,
    ADD CONSTRAINT thread_reads_thread_id_fkey FOREIGN KEY (workspace_id, thread_id) REFERENCES threads (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE threads DROP CONSTRAINT threads_annotation_id_fkey,
    ADD CONSTRAINT threads_annotation_id_fkey FOREIGN KEY (workspace_id, annotation_id) REFERENCES annotations (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE threads DROP CONSTRAINT threads_block_id_fkey,
    ADD CONSTRAINT threads_block_id_fkey FOREIGN KEY (workspace_id, block_id) REFERENCES observation_blocks (workspace_id, id) ON DELETE SET NULL (block_id);
ALTER TABLE threads DROP CONSTRAINT threads_finding_id_fkey,
    ADD CONSTRAINT threads_finding_id_fkey FOREIGN KEY (workspace_id, finding_id) REFERENCES findings (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE threads DROP CONSTRAINT threads_observation_id_fkey,
    ADD CONSTRAINT threads_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE threads DROP CONSTRAINT threads_proposal_id_fkey,
    ADD CONSTRAINT threads_proposal_id_fkey FOREIGN KEY (workspace_id, proposal_id) REFERENCES proposals (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE threads ADD CONSTRAINT threads_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;

DROP INDEX thread_messages_client_idx;
ALTER INDEX thread_messages_client_ws_idx RENAME TO thread_messages_client_idx;

ALTER TABLE threads ENABLE ROW LEVEL SECURITY;
CREATE POLICY threads_workspace ON threads
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE thread_messages ENABLE ROW LEVEL SECURITY;
CREATE POLICY thread_messages_workspace ON thread_messages
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE thread_mentions ENABLE ROW LEVEL SECURITY;
CREATE POLICY thread_mentions_workspace ON thread_mentions
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE thread_reads ENABLE ROW LEVEL SECURITY;
CREATE POLICY thread_reads_workspace ON thread_reads
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE thread_mentions VALIDATE CONSTRAINT thread_mentions_workspace_id_fkey;
ALTER TABLE thread_messages VALIDATE CONSTRAINT thread_messages_workspace_id_fkey;
ALTER TABLE thread_mentions VALIDATE CONSTRAINT thread_mentions_agent_service_account_id_fkey;
ALTER TABLE thread_mentions VALIDATE CONSTRAINT thread_mentions_message_id_fkey;
ALTER TABLE thread_messages VALIDATE CONSTRAINT thread_messages_observation_block_id_fkey;
ALTER TABLE thread_messages VALIDATE CONSTRAINT thread_messages_reply_to_id_fkey;
ALTER TABLE thread_messages VALIDATE CONSTRAINT thread_messages_run_id_fkey;
ALTER TABLE thread_messages VALIDATE CONSTRAINT thread_messages_thread_id_fkey;

-- +goose Down
DELETE FROM thread_mentions WHERE workspace_id <> '00000000-0000-0000-0000-000000000001'::uuid;
DELETE FROM thread_reads WHERE workspace_id <> '00000000-0000-0000-0000-000000000001'::uuid;
DELETE FROM thread_messages WHERE workspace_id <> '00000000-0000-0000-0000-000000000001'::uuid;
DELETE FROM threads WHERE workspace_id <> '00000000-0000-0000-0000-000000000001'::uuid;

ALTER TABLE threads DROP CONSTRAINT threads_dashboard_id_fkey;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_comment_id_fkey,
    ADD CONSTRAINT agent_requests_comment_id_fkey FOREIGN KEY (comment_id) REFERENCES threads(id) ON DELETE SET NULL;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_thread_message_id_fkey,
    ADD CONSTRAINT agent_requests_thread_message_id_fkey FOREIGN KEY (thread_message_id) REFERENCES thread_messages(id) ON DELETE SET NULL;
ALTER TABLE thread_mentions DROP CONSTRAINT thread_mentions_agent_service_account_id_fkey,
    ADD CONSTRAINT thread_mentions_agent_service_account_id_fkey FOREIGN KEY (agent_service_account_id) REFERENCES service_accounts(id) ON DELETE CASCADE;
ALTER TABLE thread_mentions DROP CONSTRAINT thread_mentions_message_id_fkey,
    ADD CONSTRAINT thread_mentions_message_id_fkey FOREIGN KEY (message_id) REFERENCES thread_messages(id) ON DELETE CASCADE;
ALTER TABLE thread_messages DROP CONSTRAINT thread_messages_observation_block_id_fkey,
    ADD CONSTRAINT thread_messages_observation_block_id_fkey FOREIGN KEY (observation_block_id) REFERENCES observation_blocks(id) ON DELETE SET NULL;
ALTER TABLE thread_messages DROP CONSTRAINT thread_messages_reply_to_id_fkey,
    ADD CONSTRAINT thread_messages_reply_to_id_fkey FOREIGN KEY (reply_to_id) REFERENCES thread_messages(id) ON DELETE SET NULL;
ALTER TABLE thread_messages DROP CONSTRAINT thread_messages_run_id_fkey,
    ADD CONSTRAINT thread_messages_run_id_fkey FOREIGN KEY (run_id) REFERENCES agent_requests(id) ON DELETE SET NULL;
ALTER TABLE thread_messages DROP CONSTRAINT thread_messages_thread_id_fkey,
    ADD CONSTRAINT thread_messages_thread_id_fkey FOREIGN KEY (thread_id) REFERENCES threads(id) ON DELETE CASCADE;
ALTER TABLE thread_reads DROP CONSTRAINT thread_reads_thread_id_fkey,
    ADD CONSTRAINT thread_reads_thread_id_fkey FOREIGN KEY (thread_id) REFERENCES threads(id) ON DELETE CASCADE;
ALTER TABLE threads DROP CONSTRAINT threads_annotation_id_fkey,
    ADD CONSTRAINT threads_annotation_id_fkey FOREIGN KEY (annotation_id) REFERENCES annotations(id) ON DELETE CASCADE;
ALTER TABLE threads DROP CONSTRAINT threads_block_id_fkey,
    ADD CONSTRAINT threads_block_id_fkey FOREIGN KEY (block_id) REFERENCES observation_blocks(id) ON DELETE SET NULL;
ALTER TABLE threads DROP CONSTRAINT threads_finding_id_fkey,
    ADD CONSTRAINT threads_finding_id_fkey FOREIGN KEY (finding_id) REFERENCES findings(id) ON DELETE CASCADE;
ALTER TABLE threads DROP CONSTRAINT threads_observation_id_fkey,
    ADD CONSTRAINT threads_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE CASCADE;
ALTER TABLE threads DROP CONSTRAINT threads_proposal_id_fkey,
    ADD CONSTRAINT threads_proposal_id_fkey FOREIGN KEY (proposal_id) REFERENCES proposals(id) ON DELETE CASCADE;

ALTER INDEX thread_messages_client_idx RENAME TO thread_messages_client_ws_idx;
CREATE UNIQUE INDEX thread_messages_client_idx ON thread_messages USING btree (author_kind, author_id, client_id) WHERE client_id IS NOT NULL;

DROP POLICY thread_reads_workspace ON thread_reads;
ALTER TABLE thread_reads DISABLE ROW LEVEL SECURITY;
ALTER TABLE thread_reads DROP COLUMN workspace_id;
DROP POLICY thread_mentions_workspace ON thread_mentions;
ALTER TABLE thread_mentions DISABLE ROW LEVEL SECURITY;
ALTER TABLE thread_mentions DROP CONSTRAINT thread_mentions_workspace_id_fkey;
DROP POLICY thread_messages_workspace ON thread_messages;
ALTER TABLE thread_messages DISABLE ROW LEVEL SECURITY;
ALTER TABLE thread_messages DROP CONSTRAINT thread_messages_workspace_id_id_key;
ALTER TABLE thread_messages DROP CONSTRAINT thread_messages_workspace_id_fkey;
DROP POLICY threads_workspace ON threads;
ALTER TABLE threads DISABLE ROW LEVEL SECURITY;
ALTER TABLE threads DROP CONSTRAINT threads_workspace_id_id_key;
ALTER TABLE threads DROP CONSTRAINT threads_workspace_id_fkey;
