-- +goose Up
CREATE TABLE datasource_access_requests (
    id uuid NOT NULL,
    datasource_id uuid NOT NULL,
    requester_id uuid NOT NULL,
    requester_name text NOT NULL,
    reason text DEFAULT ''::text NOT NULL,
    activity_seq bigint NOT NULL,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    decision text,
    decided_at timestamp with time zone,
    decided_by_kind text,
    decided_by_id uuid,
    decided_by_name text,
    CONSTRAINT datasource_access_requests_pkey PRIMARY KEY (id),
    CONSTRAINT datasource_access_requests_reason_check CHECK (((char_length(reason) <= 200) AND (strpos(reason, E'\n') = 0) AND (strpos(reason, E'\r') = 0))),
    CONSTRAINT datasource_access_requests_decision_check CHECK (((decision IS NULL) = (decided_at IS NULL)) AND ((decision IS NULL) OR (decision = ANY (ARRAY['granted'::text, 'declined'::text, 'expired'::text])))),
    CONSTRAINT datasource_access_requests_datasource_id_fkey FOREIGN KEY (datasource_id) REFERENCES datasources(id) ON DELETE CASCADE,
    CONSTRAINT datasource_access_requests_requester_id_fkey FOREIGN KEY (requester_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE UNIQUE INDEX datasource_access_requests_pending_idx ON datasource_access_requests USING btree (datasource_id, requester_id) WHERE (decision IS NULL);
CREATE INDEX datasource_access_requests_requester_idx ON datasource_access_requests USING btree (requester_id);

-- +goose StatementBegin
CREATE FUNCTION datasource_access_request_open(r datasource_access_requests) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT r.decision IS NULL AND r.created_at >= now() - interval '30 days'
$$;
-- +goose StatementEnd

ALTER TABLE activity DROP CONSTRAINT activity_target_kind_check;
ALTER TABLE activity ADD CONSTRAINT activity_target_kind_check CHECK ((target_kind = ANY (ARRAY['dashboard'::text, 'annotation'::text, 'finding'::text, 'run'::text, 'thread'::text, 'saved_search'::text, 'observation'::text, 'proposal'::text, 'user'::text, 'service_account'::text, 'webhook'::text, 'mcp_client'::text, 'outbound_domain'::text, 'grafana_connection'::text, 'public_link'::text, 'datasource'::text, 'access_request'::text, 'datasource_access'::text])));

DROP INDEX activity_inbox_idx;
CREATE INDEX activity_inbox_idx ON activity USING btree (xid, seq) WHERE (type = ANY (ARRAY['proposal.opened'::text, 'observation.block_added'::text, 'thread.mentioned'::text, 'thread.replied'::text, 'run.failed'::text, 'run.succeeded'::text, 'proposal.merged'::text, 'proposal.discarded'::text, 'access_request.opened'::text, 'datasource_access.requested'::text]));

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
  END
$$;
-- +goose StatementEnd

DROP INDEX activity_inbox_idx;
CREATE INDEX activity_inbox_idx ON activity USING btree (xid, seq) WHERE (type = ANY (ARRAY['proposal.opened'::text, 'observation.block_added'::text, 'thread.mentioned'::text, 'thread.replied'::text, 'run.failed'::text, 'run.succeeded'::text, 'proposal.merged'::text, 'proposal.discarded'::text, 'access_request.opened'::text]));

DELETE FROM activity WHERE target_kind = 'datasource_access';
ALTER TABLE activity DROP CONSTRAINT activity_target_kind_check;
ALTER TABLE activity ADD CONSTRAINT activity_target_kind_check CHECK ((target_kind = ANY (ARRAY['dashboard'::text, 'annotation'::text, 'finding'::text, 'run'::text, 'thread'::text, 'saved_search'::text, 'observation'::text, 'proposal'::text, 'user'::text, 'service_account'::text, 'webhook'::text, 'mcp_client'::text, 'outbound_domain'::text, 'grafana_connection'::text, 'public_link'::text, 'datasource'::text, 'access_request'::text])));

DROP FUNCTION datasource_access_request_open(datasource_access_requests);
DROP TABLE datasource_access_requests;
