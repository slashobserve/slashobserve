-- +goose Up
ALTER TABLE dashboard_versions ADD CONSTRAINT dashboard_versions_workspace_id_dashboard_id_version_key UNIQUE USING INDEX dashboard_versions_workspace_id_dashboard_id_version_key;
ALTER TABLE agents ADD CONSTRAINT agents_workspace_id_id_key UNIQUE (workspace_id, id);
ALTER TABLE agent_triggers ADD CONSTRAINT agent_triggers_workspace_id_id_key UNIQUE (workspace_id, id);

ALTER TABLE agent_triggers DROP CONSTRAINT agent_triggers_agent_id_fkey,
    ADD CONSTRAINT agent_triggers_agent_id_fkey FOREIGN KEY (workspace_id, agent_id) REFERENCES agents (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE agent_trigger_firings DROP CONSTRAINT agent_trigger_firings_agent_id_fkey,
    DROP CONSTRAINT agent_trigger_firings_trigger_id_fkey,
    ADD CONSTRAINT agent_trigger_firings_agent_id_fkey FOREIGN KEY (workspace_id, agent_id) REFERENCES agents (workspace_id, id) ON DELETE CASCADE NOT VALID,
    ADD CONSTRAINT agent_trigger_firings_trigger_id_fkey FOREIGN KEY (workspace_id, trigger_id) REFERENCES agent_triggers (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE evidence_pins DROP CONSTRAINT evidence_pins_dashboard_version_fkey,
    ADD CONSTRAINT evidence_pins_dashboard_version_fkey FOREIGN KEY (workspace_id, dashboard_id, dashboard_version) REFERENCES dashboard_versions (workspace_id, dashboard_id, version) ON DELETE CASCADE NOT VALID;
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_committed_version_fkey,
    ADD CONSTRAINT agent_requests_committed_version_fkey FOREIGN KEY (workspace_id, committed_dashboard_id, committed_version) REFERENCES dashboard_versions (workspace_id, dashboard_id, version) ON DELETE SET NULL (committed_dashboard_id, committed_version) NOT VALID;

ALTER TABLE agent_triggers VALIDATE CONSTRAINT agent_triggers_agent_id_fkey;
ALTER TABLE agent_trigger_firings VALIDATE CONSTRAINT agent_trigger_firings_agent_id_fkey;
ALTER TABLE agent_trigger_firings VALIDATE CONSTRAINT agent_trigger_firings_trigger_id_fkey;
ALTER TABLE evidence_pins VALIDATE CONSTRAINT evidence_pins_dashboard_version_fkey;
ALTER TABLE agent_requests VALIDATE CONSTRAINT agent_requests_committed_version_fkey;

-- +goose Down
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_committed_version_fkey,
    ADD CONSTRAINT agent_requests_committed_version_fkey FOREIGN KEY (committed_dashboard_id, committed_version) REFERENCES dashboard_versions (dashboard_id, version) ON DELETE SET NULL;
ALTER TABLE evidence_pins DROP CONSTRAINT evidence_pins_dashboard_version_fkey,
    ADD CONSTRAINT evidence_pins_dashboard_version_fkey FOREIGN KEY (dashboard_id, dashboard_version) REFERENCES dashboard_versions (dashboard_id, version) ON DELETE CASCADE;
ALTER TABLE agent_trigger_firings DROP CONSTRAINT agent_trigger_firings_agent_id_fkey,
    DROP CONSTRAINT agent_trigger_firings_trigger_id_fkey,
    ADD CONSTRAINT agent_trigger_firings_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES agents (id) ON DELETE CASCADE,
    ADD CONSTRAINT agent_trigger_firings_trigger_id_fkey FOREIGN KEY (trigger_id) REFERENCES agent_triggers (id) ON DELETE CASCADE;
ALTER TABLE agent_triggers DROP CONSTRAINT agent_triggers_agent_id_fkey,
    ADD CONSTRAINT agent_triggers_agent_id_fkey FOREIGN KEY (agent_id) REFERENCES agents (id) ON DELETE CASCADE;
ALTER TABLE agent_triggers DROP CONSTRAINT agent_triggers_workspace_id_id_key;
ALTER TABLE agents DROP CONSTRAINT agents_workspace_id_id_key;
ALTER TABLE dashboard_versions DROP CONSTRAINT dashboard_versions_workspace_id_dashboard_id_version_key;
