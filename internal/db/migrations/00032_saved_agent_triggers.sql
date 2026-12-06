-- +goose Up
CREATE TABLE agent_triggers (
    id uuid DEFAULT gen_random_uuid() NOT NULL PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) DEFAULT current_setting('slashobserve.workspace_id')::uuid,
    agent_id uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    kind text NOT NULL,
    filter jsonb NOT NULL,
    cooldown_seconds integer NOT NULL DEFAULT 1800,
    state text NOT NULL DEFAULT 'active',
    cursor_xid xid8,
    cursor_seq bigint,
    next_due_at timestamp with time zone,
    rule_state text,
    rule_since timestamp with time zone,
    rule_value double precision,
    rule_checked_at timestamp with time zone,
    rule_firing_id uuid,
    last_woke_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    updated_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT agent_triggers_kind_check CHECK (kind = ANY (ARRAY['event', 'rule', 'schedule'])),
    CONSTRAINT agent_triggers_state_check CHECK (state = ANY (ARRAY['active', 'paused'])),
    CONSTRAINT agent_triggers_cooldown_check CHECK (cooldown_seconds >= 0 AND cooldown_seconds <= 604800),
    CONSTRAINT agent_triggers_rule_state_check CHECK (rule_state IS NULL OR rule_state = ANY (ARRAY['ok', 'pending', 'firing', 'no_data', 'error'])),
    CONSTRAINT agent_triggers_cursor_check CHECK ((cursor_xid IS NULL) = (cursor_seq IS NULL))
);
CREATE INDEX agent_triggers_agent_idx ON agent_triggers USING btree (workspace_id, agent_id, created_at, id);
CREATE INDEX agent_triggers_due_idx ON agent_triggers USING btree (workspace_id, next_due_at) WHERE state = 'active' AND next_due_at IS NOT NULL;
ALTER TABLE agent_triggers ENABLE ROW LEVEL SECURITY;
CREATE POLICY agent_triggers_workspace ON agent_triggers
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

CREATE TABLE agent_trigger_firings (
    id uuid DEFAULT gen_random_uuid() NOT NULL PRIMARY KEY,
    workspace_id uuid NOT NULL REFERENCES workspaces(id) DEFAULT current_setting('slashobserve.workspace_id')::uuid,
    agent_id uuid NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    trigger_id uuid NOT NULL REFERENCES agent_triggers(id) ON DELETE CASCADE,
    trigger_kind text NOT NULL,
    fired_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    resolved_at timestamp with time zone,
    outcome text NOT NULL,
    reason text NOT NULL DEFAULT '',
    summary text NOT NULL,
    dedupe_key text NOT NULL DEFAULT '',
    hop integer NOT NULL DEFAULT 0,
    run_id uuid,
    block_id uuid,
    block_version integer,
    CONSTRAINT agent_trigger_firings_outcome_check CHECK (outcome = ANY (ARRAY['woke', 'refused'])),
    CONSTRAINT agent_trigger_firings_summary_check CHECK (char_length(summary) <= 300),
    CONSTRAINT agent_trigger_firings_hop_check CHECK (hop >= 0)
);
CREATE INDEX agent_trigger_firings_trigger_idx ON agent_trigger_firings USING btree (workspace_id, trigger_id, fired_at DESC, id DESC);
CREATE INDEX agent_trigger_firings_agent_idx ON agent_trigger_firings USING btree (workspace_id, agent_id, fired_at DESC, id DESC);
ALTER TABLE agent_trigger_firings ENABLE ROW LEVEL SECURITY;
CREATE POLICY agent_trigger_firings_workspace ON agent_trigger_firings
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE activity DROP CONSTRAINT activity_target_kind_check;
ALTER TABLE activity ADD CONSTRAINT activity_target_kind_check CHECK ((target_kind = ANY (ARRAY['dashboard'::text, 'annotation'::text, 'finding'::text, 'run'::text, 'thread'::text, 'saved_search'::text, 'observation'::text, 'proposal'::text, 'user'::text, 'service_account'::text, 'webhook'::text, 'mcp_client'::text, 'outbound_domain'::text, 'grafana_connection'::text, 'public_link'::text, 'datasource'::text, 'access_request'::text, 'datasource_access'::text, 'saved_agent'::text])));

DROP INDEX activity_inbox_idx;
CREATE INDEX activity_inbox_idx ON activity USING btree (xid, seq) WHERE (type = ANY (ARRAY['proposal.opened'::text, 'observation.block_added'::text, 'thread.mentioned'::text, 'thread.replied'::text, 'run.failed'::text, 'run.succeeded'::text, 'proposal.merged'::text, 'proposal.discarded'::text, 'access_request.opened'::text, 'datasource_access.requested'::text, 'saved_agent.woke'::text, 'saved_agent.wake_refused'::text]));

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION inbox_reason(a activity, reader uuid, editable uuid[], repair_prefix text) RETURNS text
    LANGUAGE sql STABLE
    AS $$
  SELECT CASE
    WHEN a.type = 'proposal.opened' AND a.folder_id = ANY(editable) AND EXISTS (
      SELECT 1 FROM proposals p
      WHERE p.id = a.target_id AND p.state = 'open' AND CASE WHEN p.awaits = 'requester'
        THEN p.author_kind = 'user' AND p.author_id = reader
        ELSE NOT (p.author_kind = 'user' AND p.author_id = reader) END
    ) THEN 'proposal'
    WHEN a.type = 'observation.block_added' AND a.data->>'state' = 'requested'
      AND NOT (a.actor_kind = 'user' AND a.actor_id = reader) AND EXISTS (
      SELECT 1 FROM observations o
      JOIN observation_blocks b ON b.observation_id = o.id
      WHERE o.id = a.target_id AND b.id = (a.data->>'block_id')::uuid AND b.state = 'requested'
        AND o.created_by_kind = 'user' AND o.created_by_id = reader AND o.folder_id = ANY(editable)
    ) THEN 'requested_block'
    WHEN a.type = 'thread.mentioned' AND NOT (a.actor_kind = 'user' AND a.actor_id = reader)
      AND a.data->'mentioned'->>'kind' = 'user' AND a.data->'mentioned'->>'id' = reader::text
    THEN 'mention'
    WHEN a.type = 'thread.replied' AND (
      (NOT (a.actor_kind = 'user' AND a.actor_id = reader) AND EXISTS (
        SELECT 1 FROM thread_messages reply
        JOIN thread_messages earlier ON earlier.thread_id = reply.thread_id AND earlier.created_at < reply.created_at
        WHERE reply.id = (a.data->>'message_id')::uuid AND reply.thread_id = a.target_id
          AND earlier.author_kind = 'user' AND earlier.author_id = reader
      ))
      OR (a.run_id IS NOT NULL AND EXISTS (
        SELECT 1 FROM agent_requests r
        WHERE r.id = a.run_id AND r.requested_by_kind = 'user' AND r.requested_by_id = reader
      ))
    ) THEN 'reply'
    WHEN a.type = 'run.failed' AND EXISTS (
      SELECT 1 FROM agent_requests r
      WHERE r.id = a.target_id AND r.requested_by_kind = 'user' AND r.requested_by_id = reader AND r.state = 'failed'
        AND NOT EXISTS (SELECT 1 FROM agent_requests c WHERE c.continues_id = r.id)
    ) THEN 'run_failed'
    WHEN a.type = 'run.succeeded' AND EXISTS (
      SELECT 1 FROM agent_requests r
      WHERE r.id = a.target_id AND r.requested_by_kind = 'user' AND r.requested_by_id = reader
        AND r.intent = 'apply' AND r.base_version IS NOT NULL AND starts_with(r.prompt, repair_prefix) AND r.result_version IS NOT NULL
    ) THEN 'repaired'
    WHEN a.type IN ('proposal.merged', 'proposal.discarded')
      AND NOT (a.actor_kind = 'user' AND a.actor_id = reader) AND EXISTS (
      SELECT 1 FROM proposals p
      WHERE p.id = a.target_id AND p.author_kind = 'user' AND p.author_id = reader
    ) THEN 'proposal_closed'
    WHEN a.type = 'access_request.opened' AND EXISTS (
      SELECT 1 FROM access_requests r
      WHERE r.id = a.target_id AND reader = ANY(r.granters) AND (access_request_open(r) OR (r.granted_at IS NULL AND EXISTS (
        SELECT 1 FROM inbox_item_states s WHERE s.seq = a.seq AND s.user_id = reader AND s.done
      )))
    ) THEN 'access_request'
    WHEN a.type = 'datasource_access.requested' AND EXISTS (
      SELECT 1 FROM users u WHERE u.id = reader AND u.role = 'admin' AND u.deactivated_at IS NULL
    ) AND EXISTS (
      SELECT 1 FROM datasource_access_requests r
      WHERE r.id = a.target_id AND (datasource_access_request_open(r) OR EXISTS (
        SELECT 1 FROM inbox_item_states s WHERE s.seq = a.seq AND s.user_id = reader AND s.done
      ))
    ) THEN 'datasource_access'
    WHEN a.type IN ('saved_agent.woke', 'saved_agent.wake_refused') AND a.data->'notify' @> to_jsonb(reader::text)
    THEN 'saved_agent_wake'
  END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION inbox_reason(a activity, reader uuid, editable uuid[], repair_prefix text) RETURNS text
    LANGUAGE sql STABLE
    AS $$
  SELECT CASE
    WHEN a.type = 'proposal.opened' AND a.folder_id = ANY(editable) AND EXISTS (
      SELECT 1 FROM proposals p
      WHERE p.id = a.target_id AND p.state = 'open' AND CASE WHEN p.awaits = 'requester'
        THEN p.author_kind = 'user' AND p.author_id = reader
        ELSE NOT (p.author_kind = 'user' AND p.author_id = reader) END
    ) THEN 'proposal'
    WHEN a.type = 'observation.block_added' AND a.data->>'state' = 'requested'
      AND NOT (a.actor_kind = 'user' AND a.actor_id = reader) AND EXISTS (
      SELECT 1 FROM observations o
      JOIN observation_blocks b ON b.observation_id = o.id
      WHERE o.id = a.target_id AND b.id = (a.data->>'block_id')::uuid AND b.state = 'requested'
        AND o.created_by_kind = 'user' AND o.created_by_id = reader AND o.folder_id = ANY(editable)
    ) THEN 'requested_block'
    WHEN a.type = 'thread.mentioned' AND NOT (a.actor_kind = 'user' AND a.actor_id = reader)
      AND a.data->'mentioned'->>'kind' = 'user' AND a.data->'mentioned'->>'id' = reader::text
    THEN 'mention'
    WHEN a.type = 'thread.replied' AND (
      (NOT (a.actor_kind = 'user' AND a.actor_id = reader) AND EXISTS (
        SELECT 1 FROM thread_messages reply
        JOIN thread_messages earlier ON earlier.thread_id = reply.thread_id AND earlier.created_at < reply.created_at
        WHERE reply.id = (a.data->>'message_id')::uuid AND reply.thread_id = a.target_id
          AND earlier.author_kind = 'user' AND earlier.author_id = reader
      ))
      OR (a.run_id IS NOT NULL AND EXISTS (
        SELECT 1 FROM agent_requests r
        WHERE r.id = a.run_id AND r.requested_by_kind = 'user' AND r.requested_by_id = reader
      ))
    ) THEN 'reply'
    WHEN a.type = 'run.failed' AND EXISTS (
      SELECT 1 FROM agent_requests r
      WHERE r.id = a.target_id AND r.requested_by_kind = 'user' AND r.requested_by_id = reader AND r.state = 'failed'
        AND NOT EXISTS (SELECT 1 FROM agent_requests c WHERE c.continues_id = r.id)
    ) THEN 'run_failed'
    WHEN a.type = 'run.succeeded' AND EXISTS (
      SELECT 1 FROM agent_requests r
      WHERE r.id = a.target_id AND r.requested_by_kind = 'user' AND r.requested_by_id = reader
        AND r.intent = 'apply' AND r.base_version IS NOT NULL AND starts_with(r.prompt, repair_prefix) AND r.result_version IS NOT NULL
    ) THEN 'repaired'
    WHEN a.type IN ('proposal.merged', 'proposal.discarded')
      AND NOT (a.actor_kind = 'user' AND a.actor_id = reader) AND EXISTS (
      SELECT 1 FROM proposals p
      WHERE p.id = a.target_id AND p.author_kind = 'user' AND p.author_id = reader
    ) THEN 'proposal_closed'
    WHEN a.type = 'access_request.opened' AND EXISTS (
      SELECT 1 FROM access_requests r
      WHERE r.id = a.target_id AND reader = ANY(r.granters) AND (access_request_open(r) OR (r.granted_at IS NULL AND EXISTS (
        SELECT 1 FROM inbox_item_states s WHERE s.seq = a.seq AND s.user_id = reader AND s.done
      )))
    ) THEN 'access_request'
    WHEN a.type = 'datasource_access.requested' AND EXISTS (
      SELECT 1 FROM users u WHERE u.id = reader AND u.role = 'admin' AND u.deactivated_at IS NULL
    ) AND EXISTS (
      SELECT 1 FROM datasource_access_requests r
      WHERE r.id = a.target_id AND (datasource_access_request_open(r) OR EXISTS (
        SELECT 1 FROM inbox_item_states s WHERE s.seq = a.seq AND s.user_id = reader AND s.done
      ))
    ) THEN 'datasource_access'
  END
$$;
-- +goose StatementEnd

DROP INDEX activity_inbox_idx;
CREATE INDEX activity_inbox_idx ON activity USING btree (xid, seq) WHERE (type = ANY (ARRAY['proposal.opened'::text, 'observation.block_added'::text, 'thread.mentioned'::text, 'thread.replied'::text, 'run.failed'::text, 'run.succeeded'::text, 'proposal.merged'::text, 'proposal.discarded'::text, 'access_request.opened'::text, 'datasource_access.requested'::text]));

DELETE FROM activity WHERE target_kind = 'saved_agent';
ALTER TABLE activity DROP CONSTRAINT activity_target_kind_check;
ALTER TABLE activity ADD CONSTRAINT activity_target_kind_check CHECK ((target_kind = ANY (ARRAY['dashboard'::text, 'annotation'::text, 'finding'::text, 'run'::text, 'thread'::text, 'saved_search'::text, 'observation'::text, 'proposal'::text, 'user'::text, 'service_account'::text, 'webhook'::text, 'mcp_client'::text, 'outbound_domain'::text, 'grafana_connection'::text, 'public_link'::text, 'datasource'::text, 'access_request'::text, 'datasource_access'::text])));

DROP POLICY agent_trigger_firings_workspace ON agent_trigger_firings;
DROP TABLE agent_trigger_firings;
DROP POLICY agent_triggers_workspace ON agent_triggers;
DROP TABLE agent_triggers;
