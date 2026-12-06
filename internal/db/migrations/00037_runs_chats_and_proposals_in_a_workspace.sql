-- +goose Up
ALTER TABLE agent_request_builds ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE agent_request_builds ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE agent_request_builds ADD CONSTRAINT agent_request_builds_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE run_sessions ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE run_sessions ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE run_sessions ADD CONSTRAINT run_sessions_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE run_tokens ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE run_tokens ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE run_tokens ADD CONSTRAINT run_tokens_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE chats ADD COLUMN IF NOT EXISTS workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE chats ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE chats ADD CONSTRAINT chats_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE chats ADD CONSTRAINT chats_workspace_id_id_key UNIQUE USING INDEX chats_workspace_id_id_key;
ALTER TABLE chat_queued_turns ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE chat_queued_turns ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE chat_queued_turns ADD CONSTRAINT chat_queued_turns_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE proposals ADD COLUMN IF NOT EXISTS workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE proposals ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE proposals ADD CONSTRAINT proposals_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE proposals ADD CONSTRAINT proposals_workspace_id_id_key UNIQUE USING INDEX proposals_workspace_id_id_key;
ALTER TABLE proposal_revisions ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE proposal_revisions ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE proposal_revisions ADD CONSTRAINT proposal_revisions_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE agent_requests ADD CONSTRAINT agent_requests_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id) NOT VALID;
ALTER TABLE findings ADD CONSTRAINT findings_workspace_id_id_key UNIQUE USING INDEX findings_workspace_id_id_key;

ALTER TABLE agent_request_builds DROP CONSTRAINT agent_request_builds_agent_request_id_fkey,
    ADD CONSTRAINT agent_request_builds_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES agent_requests (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE agent_request_builds DROP CONSTRAINT agent_request_builds_dashboard_id_fkey,
    ADD CONSTRAINT agent_request_builds_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE agent_request_builds DROP CONSTRAINT agent_request_builds_folder_id_fkey,
    ADD CONSTRAINT agent_request_builds_folder_id_fkey FOREIGN KEY (workspace_id, folder_id) REFERENCES folders (workspace_id, id) ON DELETE SET NULL (folder_id) NOT VALID;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_applies_finding_id_fkey,
    ADD CONSTRAINT agent_requests_applies_finding_id_fkey FOREIGN KEY (workspace_id, applies_finding_id) REFERENCES findings (workspace_id, id) ON DELETE SET NULL (applies_finding_id) NOT VALID;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_block_id_fkey,
    ADD CONSTRAINT agent_requests_block_id_fkey FOREIGN KEY (workspace_id, block_id) REFERENCES observation_blocks (workspace_id, id) ON DELETE SET NULL (block_id) NOT VALID;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_chat_id_fkey,
    ADD CONSTRAINT agent_requests_chat_id_fkey FOREIGN KEY (workspace_id, chat_id) REFERENCES chats (workspace_id, id) ON DELETE SET NULL (chat_id) NOT VALID;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_continues_id_fkey,
    ADD CONSTRAINT agent_requests_continues_id_fkey FOREIGN KEY (workspace_id, continues_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (continues_id) NOT VALID;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_dashboard_id_fkey,
    ADD CONSTRAINT agent_requests_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_observation_id_fkey,
    ADD CONSTRAINT agent_requests_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE SET NULL (observation_id) NOT VALID;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_rerun_of_fkey,
    ADD CONSTRAINT agent_requests_rerun_of_fkey FOREIGN KEY (workspace_id, rerun_of) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (rerun_of) NOT VALID;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_retries_id_fkey,
    ADD CONSTRAINT agent_requests_retries_id_fkey FOREIGN KEY (workspace_id, retries_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (retries_id) NOT VALID;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_subject_observation_id_fkey,
    ADD CONSTRAINT agent_requests_subject_observation_id_fkey FOREIGN KEY (workspace_id, subject_observation_id) REFERENCES observations (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE chat_queued_turns DROP CONSTRAINT chat_queued_turns_chat_id_fkey,
    ADD CONSTRAINT chat_queued_turns_chat_id_fkey FOREIGN KEY (workspace_id, chat_id) REFERENCES chats (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE chats DROP CONSTRAINT chats_dashboard_id_fkey,
    ADD CONSTRAINT chats_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE SET NULL (dashboard_id) NOT VALID;
ALTER TABLE chats DROP CONSTRAINT chats_observation_id_fkey,
    ADD CONSTRAINT chats_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE SET NULL (observation_id) NOT VALID;
ALTER TABLE proposal_revisions DROP CONSTRAINT proposal_revisions_proposal_id_fkey,
    ADD CONSTRAINT proposal_revisions_proposal_id_fkey FOREIGN KEY (workspace_id, proposal_id) REFERENCES proposals (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE proposals DROP CONSTRAINT proposals_dashboard_id_fkey,
    ADD CONSTRAINT proposals_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE proposals DROP CONSTRAINT proposals_run_id_fkey,
    ADD CONSTRAINT proposals_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (run_id);
ALTER TABLE run_sessions DROP CONSTRAINT run_sessions_agent_request_id_fkey,
    ADD CONSTRAINT run_sessions_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES agent_requests (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE run_tokens DROP CONSTRAINT run_tokens_agent_request_id_fkey,
    ADD CONSTRAINT run_tokens_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES agent_requests (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE dashboard_versions DROP CONSTRAINT dashboard_versions_agent_request_id_fkey,
    ADD CONSTRAINT dashboard_versions_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (agent_request_id) NOT VALID;
ALTER TABLE dashboard_versions DROP CONSTRAINT dashboard_versions_merged_proposal_id_fkey,
    ADD CONSTRAINT dashboard_versions_merged_proposal_id_fkey FOREIGN KEY (workspace_id, merged_proposal_id) REFERENCES proposals (workspace_id, id) ON DELETE SET NULL (merged_proposal_id) NOT VALID;
ALTER TABLE dashboards DROP CONSTRAINT dashboards_created_run_id_fkey,
    ADD CONSTRAINT dashboards_created_run_id_fkey FOREIGN KEY (workspace_id, created_run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (created_run_id);
ALTER TABLE evidence_pins DROP CONSTRAINT evidence_pins_agent_request_id_fkey,
    ADD CONSTRAINT evidence_pins_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES agent_requests (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE evidence_pins DROP CONSTRAINT evidence_pins_chat_id_fkey,
    ADD CONSTRAINT evidence_pins_chat_id_fkey FOREIGN KEY (workspace_id, chat_id) REFERENCES chats (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE findings DROP CONSTRAINT findings_agent_request_id_fkey,
    ADD CONSTRAINT findings_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (agent_request_id) NOT VALID;
ALTER TABLE observation_blocks DROP CONSTRAINT observation_blocks_run_id_fkey,
    ADD CONSTRAINT observation_blocks_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (run_id) NOT VALID;
ALTER TABLE observation_rcas DROP CONSTRAINT observation_rcas_run_id_fkey,
    ADD CONSTRAINT observation_rcas_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (run_id);
ALTER TABLE observations DROP CONSTRAINT observations_run_id_fkey,
    ADD CONSTRAINT observations_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (run_id);
ALTER TABLE snapshots DROP CONSTRAINT snapshots_run_id_fkey,
    ADD CONSTRAINT snapshots_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (run_id) NOT VALID;

DROP INDEX run_tokens_expires_idx;
CREATE INDEX run_tokens_expires_idx ON run_tokens USING btree (workspace_id, expires_at);
DROP INDEX agent_requests_claim_idx;
ALTER INDEX agent_requests_claim_ws_idx RENAME TO agent_requests_claim_idx;
DROP INDEX agent_requests_awaiting_reply_idx;
ALTER INDEX agent_requests_awaiting_reply_ws_idx RENAME TO agent_requests_awaiting_reply_idx;
DROP INDEX agent_requests_requester_idx;
ALTER INDEX agent_requests_requester_ws_idx RENAME TO agent_requests_requester_idx;
DROP INDEX agent_requests_create_active_idx;
ALTER INDEX agent_requests_create_active_ws_idx RENAME TO agent_requests_create_active_idx;
DROP INDEX agent_requests_investigation_active_idx;
ALTER INDEX agent_requests_investigation_active_ws_idx RENAME TO agent_requests_investigation_active_idx;
DROP INDEX agent_requests_suggest_intent_active_idx;
ALTER INDEX agent_requests_suggest_intent_active_ws_idx RENAME TO agent_requests_suggest_intent_active_idx;
DROP INDEX chats_owner_recent_idx;
ALTER INDEX chats_owner_recent_ws_idx RENAME TO chats_owner_recent_idx;
DROP INDEX chats_owner_dashboard_idx;
ALTER INDEX chats_owner_dashboard_ws_idx RENAME TO chats_owner_dashboard_idx;
DROP INDEX chats_owner_observation_idx;
ALTER INDEX chats_owner_observation_ws_idx RENAME TO chats_owner_observation_idx;
DROP INDEX agent_requests_client_idx;
ALTER INDEX agent_requests_client_ws_idx RENAME TO agent_requests_client_idx;
DROP INDEX agent_requests_listed_intent_idx;
ALTER INDEX agent_requests_listed_intent_ws_idx RENAME TO agent_requests_listed_intent_idx;
DROP INDEX agent_requests_builtin_spend_idx;
ALTER INDEX agent_requests_builtin_spend_ws_idx RENAME TO agent_requests_builtin_spend_idx;

ALTER TABLE agent_requests ENABLE ROW LEVEL SECURITY;
CREATE POLICY agent_requests_workspace ON agent_requests
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE agent_request_builds ENABLE ROW LEVEL SECURITY;
CREATE POLICY agent_request_builds_workspace ON agent_request_builds
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE run_sessions ENABLE ROW LEVEL SECURITY;
CREATE POLICY run_sessions_workspace ON run_sessions
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE run_tokens ENABLE ROW LEVEL SECURITY;
CREATE POLICY run_tokens_workspace ON run_tokens
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE chats ENABLE ROW LEVEL SECURITY;
CREATE POLICY chats_workspace ON chats
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE chat_queued_turns ENABLE ROW LEVEL SECURITY;
CREATE POLICY chat_queued_turns_workspace ON chat_queued_turns
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE proposals ENABLE ROW LEVEL SECURITY;
CREATE POLICY proposals_workspace ON proposals
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);
ALTER TABLE proposal_revisions ENABLE ROW LEVEL SECURITY;
CREATE POLICY proposal_revisions_workspace ON proposal_revisions
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE agent_request_builds VALIDATE CONSTRAINT agent_request_builds_workspace_id_fkey;
ALTER TABLE agent_request_builds VALIDATE CONSTRAINT agent_request_builds_agent_request_id_fkey;
ALTER TABLE agent_request_builds VALIDATE CONSTRAINT agent_request_builds_dashboard_id_fkey;
ALTER TABLE agent_request_builds VALIDATE CONSTRAINT agent_request_builds_folder_id_fkey;
ALTER TABLE agent_requests VALIDATE CONSTRAINT agent_requests_workspace_id_fkey;
ALTER TABLE agent_requests VALIDATE CONSTRAINT agent_requests_applies_finding_id_fkey;
ALTER TABLE agent_requests VALIDATE CONSTRAINT agent_requests_block_id_fkey;
ALTER TABLE agent_requests VALIDATE CONSTRAINT agent_requests_chat_id_fkey;
ALTER TABLE agent_requests VALIDATE CONSTRAINT agent_requests_continues_id_fkey;
ALTER TABLE agent_requests VALIDATE CONSTRAINT agent_requests_dashboard_id_fkey;
ALTER TABLE agent_requests VALIDATE CONSTRAINT agent_requests_observation_id_fkey;
ALTER TABLE agent_requests VALIDATE CONSTRAINT agent_requests_rerun_of_fkey;
ALTER TABLE agent_requests VALIDATE CONSTRAINT agent_requests_retries_id_fkey;
ALTER TABLE agent_requests VALIDATE CONSTRAINT agent_requests_subject_observation_id_fkey;
ALTER TABLE chats VALIDATE CONSTRAINT chats_workspace_id_fkey;
ALTER TABLE chats VALIDATE CONSTRAINT chats_dashboard_id_fkey;
ALTER TABLE chats VALIDATE CONSTRAINT chats_observation_id_fkey;
ALTER TABLE dashboard_versions VALIDATE CONSTRAINT dashboard_versions_agent_request_id_fkey;
ALTER TABLE dashboard_versions VALIDATE CONSTRAINT dashboard_versions_merged_proposal_id_fkey;
ALTER TABLE evidence_pins VALIDATE CONSTRAINT evidence_pins_agent_request_id_fkey;
ALTER TABLE evidence_pins VALIDATE CONSTRAINT evidence_pins_chat_id_fkey;
ALTER TABLE findings VALIDATE CONSTRAINT findings_agent_request_id_fkey;
ALTER TABLE observation_blocks VALIDATE CONSTRAINT observation_blocks_run_id_fkey;
ALTER TABLE proposal_revisions VALIDATE CONSTRAINT proposal_revisions_workspace_id_fkey;
ALTER TABLE proposal_revisions VALIDATE CONSTRAINT proposal_revisions_proposal_id_fkey;
ALTER TABLE run_sessions VALIDATE CONSTRAINT run_sessions_workspace_id_fkey;
ALTER TABLE run_sessions VALIDATE CONSTRAINT run_sessions_agent_request_id_fkey;
ALTER TABLE snapshots VALIDATE CONSTRAINT snapshots_run_id_fkey;

-- +goose Down
DELETE FROM run_tokens WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM run_sessions WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM agent_request_builds WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM chat_queued_turns WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM proposal_revisions WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM agent_requests WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM proposals WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';
DELETE FROM chats WHERE workspace_id <> '00000000-0000-0000-0000-000000000001';

ALTER TABLE agent_request_builds DROP CONSTRAINT agent_request_builds_agent_request_id_fkey,
    ADD CONSTRAINT agent_request_builds_agent_request_id_fkey FOREIGN KEY (agent_request_id) REFERENCES agent_requests(id) ON DELETE CASCADE;
ALTER TABLE agent_request_builds DROP CONSTRAINT agent_request_builds_dashboard_id_fkey,
    ADD CONSTRAINT agent_request_builds_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE agent_request_builds DROP CONSTRAINT agent_request_builds_folder_id_fkey,
    ADD CONSTRAINT agent_request_builds_folder_id_fkey FOREIGN KEY (folder_id) REFERENCES folders(id) ON DELETE SET NULL;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_applies_finding_id_fkey,
    ADD CONSTRAINT agent_requests_applies_finding_id_fkey FOREIGN KEY (applies_finding_id) REFERENCES findings(id) ON DELETE SET NULL;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_block_id_fkey,
    ADD CONSTRAINT agent_requests_block_id_fkey FOREIGN KEY (block_id) REFERENCES observation_blocks(id) ON DELETE SET NULL;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_chat_id_fkey,
    ADD CONSTRAINT agent_requests_chat_id_fkey FOREIGN KEY (chat_id) REFERENCES chats(id) ON DELETE SET NULL;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_continues_id_fkey,
    ADD CONSTRAINT agent_requests_continues_id_fkey FOREIGN KEY (continues_id) REFERENCES agent_requests(id) ON DELETE SET NULL;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_dashboard_id_fkey,
    ADD CONSTRAINT agent_requests_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_observation_id_fkey,
    ADD CONSTRAINT agent_requests_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE SET NULL;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_rerun_of_fkey,
    ADD CONSTRAINT agent_requests_rerun_of_fkey FOREIGN KEY (rerun_of) REFERENCES agent_requests(id) ON DELETE SET NULL;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_retries_id_fkey,
    ADD CONSTRAINT agent_requests_retries_id_fkey FOREIGN KEY (retries_id) REFERENCES agent_requests(id) ON DELETE SET NULL;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_subject_observation_id_fkey,
    ADD CONSTRAINT agent_requests_subject_observation_id_fkey FOREIGN KEY (subject_observation_id) REFERENCES observations(id) ON DELETE CASCADE;
ALTER TABLE chat_queued_turns DROP CONSTRAINT chat_queued_turns_chat_id_fkey,
    ADD CONSTRAINT chat_queued_turns_chat_id_fkey FOREIGN KEY (chat_id) REFERENCES chats(id) ON DELETE CASCADE;
ALTER TABLE chats DROP CONSTRAINT chats_dashboard_id_fkey,
    ADD CONSTRAINT chats_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE SET NULL;
ALTER TABLE chats DROP CONSTRAINT chats_observation_id_fkey,
    ADD CONSTRAINT chats_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE SET NULL;
ALTER TABLE proposal_revisions DROP CONSTRAINT proposal_revisions_proposal_id_fkey,
    ADD CONSTRAINT proposal_revisions_proposal_id_fkey FOREIGN KEY (proposal_id) REFERENCES proposals(id) ON DELETE CASCADE;
ALTER TABLE proposals DROP CONSTRAINT proposals_dashboard_id_fkey,
    ADD CONSTRAINT proposals_dashboard_id_fkey FOREIGN KEY (dashboard_id) REFERENCES dashboards(id) ON DELETE CASCADE;
ALTER TABLE proposals DROP CONSTRAINT proposals_run_id_fkey,
    ADD CONSTRAINT proposals_run_id_fkey FOREIGN KEY (run_id) REFERENCES agent_requests(id) ON DELETE SET NULL;
ALTER TABLE run_sessions DROP CONSTRAINT run_sessions_agent_request_id_fkey,
    ADD CONSTRAINT run_sessions_agent_request_id_fkey FOREIGN KEY (agent_request_id) REFERENCES agent_requests(id) ON DELETE CASCADE;
ALTER TABLE run_tokens DROP CONSTRAINT run_tokens_agent_request_id_fkey,
    ADD CONSTRAINT run_tokens_agent_request_id_fkey FOREIGN KEY (agent_request_id) REFERENCES agent_requests(id) ON DELETE CASCADE;
ALTER TABLE dashboard_versions DROP CONSTRAINT dashboard_versions_agent_request_id_fkey,
    ADD CONSTRAINT dashboard_versions_agent_request_id_fkey FOREIGN KEY (agent_request_id) REFERENCES agent_requests(id) ON DELETE SET NULL;
ALTER TABLE dashboard_versions DROP CONSTRAINT dashboard_versions_merged_proposal_id_fkey,
    ADD CONSTRAINT dashboard_versions_merged_proposal_id_fkey FOREIGN KEY (merged_proposal_id) REFERENCES proposals(id) ON DELETE SET NULL;
ALTER TABLE dashboards DROP CONSTRAINT dashboards_created_run_id_fkey,
    ADD CONSTRAINT dashboards_created_run_id_fkey FOREIGN KEY (created_run_id) REFERENCES agent_requests(id) ON DELETE SET NULL;
ALTER TABLE evidence_pins DROP CONSTRAINT evidence_pins_agent_request_id_fkey,
    ADD CONSTRAINT evidence_pins_agent_request_id_fkey FOREIGN KEY (agent_request_id) REFERENCES agent_requests(id) ON DELETE CASCADE;
ALTER TABLE evidence_pins DROP CONSTRAINT evidence_pins_chat_id_fkey,
    ADD CONSTRAINT evidence_pins_chat_id_fkey FOREIGN KEY (chat_id) REFERENCES chats(id) ON DELETE CASCADE;
ALTER TABLE findings DROP CONSTRAINT findings_agent_request_id_fkey,
    ADD CONSTRAINT findings_agent_request_id_fkey FOREIGN KEY (agent_request_id) REFERENCES agent_requests(id) ON DELETE SET NULL;
ALTER TABLE observation_blocks DROP CONSTRAINT observation_blocks_run_id_fkey,
    ADD CONSTRAINT observation_blocks_run_id_fkey FOREIGN KEY (run_id) REFERENCES agent_requests(id) ON DELETE SET NULL;
ALTER TABLE observation_rcas DROP CONSTRAINT observation_rcas_run_id_fkey,
    ADD CONSTRAINT observation_rcas_run_id_fkey FOREIGN KEY (run_id) REFERENCES agent_requests(id) ON DELETE SET NULL;
ALTER TABLE observations DROP CONSTRAINT observations_run_id_fkey,
    ADD CONSTRAINT observations_run_id_fkey FOREIGN KEY (run_id) REFERENCES agent_requests(id) ON DELETE SET NULL;
ALTER TABLE snapshots DROP CONSTRAINT snapshots_run_id_fkey,
    ADD CONSTRAINT snapshots_run_id_fkey FOREIGN KEY (run_id) REFERENCES agent_requests(id) ON DELETE SET NULL;

ALTER INDEX agent_requests_client_idx RENAME TO agent_requests_client_ws_idx;
CREATE UNIQUE INDEX agent_requests_client_idx ON agent_requests USING btree (requested_by_kind, requested_by_id, client_id) WHERE client_id IS NOT NULL;
ALTER INDEX agent_requests_listed_intent_idx RENAME TO agent_requests_listed_intent_ws_idx;
CREATE INDEX agent_requests_listed_intent_idx ON agent_requests USING btree (created_at DESC, id DESC) WHERE intent <> 'suggest' AND archived_at IS NULL;
ALTER INDEX agent_requests_builtin_spend_idx RENAME TO agent_requests_builtin_spend_ws_idx;
CREATE INDEX agent_requests_builtin_spend_idx ON agent_requests USING btree (finished_at) WHERE assigned_kind = 'builtin' AND run_usage IS NOT NULL;
DROP INDEX run_tokens_expires_idx;
CREATE INDEX run_tokens_expires_idx ON run_tokens USING btree (expires_at);
ALTER INDEX agent_requests_claim_idx RENAME TO agent_requests_claim_ws_idx;
CREATE INDEX agent_requests_claim_idx ON agent_requests USING btree (created_at) WHERE status IN ('queued', 'running');
ALTER INDEX agent_requests_awaiting_reply_idx RENAME TO agent_requests_awaiting_reply_ws_idx;
CREATE INDEX agent_requests_awaiting_reply_idx ON agent_requests USING btree (finished_at DESC, id) WHERE thread_message_id IS NOT NULL AND thread_replied_at IS NULL;
ALTER INDEX agent_requests_requester_idx RENAME TO agent_requests_requester_ws_idx;
CREATE INDEX agent_requests_requester_idx ON agent_requests USING btree (requested_by_id, created_at DESC, id DESC);
ALTER INDEX agent_requests_create_active_idx RENAME TO agent_requests_create_active_ws_idx;
CREATE INDEX agent_requests_create_active_idx ON agent_requests USING btree (requested_by_id) WHERE kind = 'build' AND intent = 'ask' AND status IN ('queued', 'running');
ALTER INDEX agent_requests_investigation_active_idx RENAME TO agent_requests_investigation_active_ws_idx;
CREATE INDEX agent_requests_investigation_active_idx ON agent_requests USING btree (requested_by_id) WHERE investigation AND status IN ('queued', 'running');
ALTER INDEX agent_requests_suggest_intent_active_idx RENAME TO agent_requests_suggest_intent_active_ws_idx;
CREATE INDEX agent_requests_suggest_intent_active_idx ON agent_requests USING btree (requested_by_id) WHERE intent = 'suggest' AND status IN ('queued', 'running');
ALTER INDEX chats_owner_recent_idx RENAME TO chats_owner_recent_ws_idx;
CREATE INDEX chats_owner_recent_idx ON chats USING btree (owner_id, last_turn_at DESC, id DESC) WHERE archived_at IS NULL;
ALTER INDEX chats_owner_dashboard_idx RENAME TO chats_owner_dashboard_ws_idx;
CREATE INDEX chats_owner_dashboard_idx ON chats USING btree (owner_id, dashboard_id) WHERE dashboard_id IS NOT NULL;
ALTER INDEX chats_owner_observation_idx RENAME TO chats_owner_observation_ws_idx;
CREATE INDEX chats_owner_observation_idx ON chats USING btree (owner_id, observation_id) WHERE observation_id IS NOT NULL;

ALTER TABLE findings DROP CONSTRAINT findings_workspace_id_id_key;
DROP POLICY proposal_revisions_workspace ON proposal_revisions;
ALTER TABLE proposal_revisions DISABLE ROW LEVEL SECURITY;
ALTER TABLE proposal_revisions DROP COLUMN workspace_id;
DROP POLICY proposals_workspace ON proposals;
ALTER TABLE proposals DISABLE ROW LEVEL SECURITY;
ALTER TABLE proposals DROP CONSTRAINT proposals_workspace_id_id_key;
ALTER TABLE proposals DROP COLUMN workspace_id;
DROP POLICY chat_queued_turns_workspace ON chat_queued_turns;
ALTER TABLE chat_queued_turns DISABLE ROW LEVEL SECURITY;
ALTER TABLE chat_queued_turns DROP COLUMN workspace_id;
DROP POLICY chats_workspace ON chats;
ALTER TABLE chats DISABLE ROW LEVEL SECURITY;
ALTER TABLE chats DROP CONSTRAINT chats_workspace_id_id_key;
ALTER TABLE chats DROP COLUMN workspace_id;
DROP POLICY run_tokens_workspace ON run_tokens;
ALTER TABLE run_tokens DISABLE ROW LEVEL SECURITY;
ALTER TABLE run_tokens DROP COLUMN workspace_id;
DROP POLICY run_sessions_workspace ON run_sessions;
ALTER TABLE run_sessions DISABLE ROW LEVEL SECURITY;
ALTER TABLE run_sessions DROP COLUMN workspace_id;
DROP POLICY agent_request_builds_workspace ON agent_request_builds;
ALTER TABLE agent_request_builds DISABLE ROW LEVEL SECURITY;
ALTER TABLE agent_request_builds DROP COLUMN workspace_id;
DROP POLICY agent_requests_workspace ON agent_requests;
ALTER TABLE agent_requests DISABLE ROW LEVEL SECURITY;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_workspace_id_fkey;
