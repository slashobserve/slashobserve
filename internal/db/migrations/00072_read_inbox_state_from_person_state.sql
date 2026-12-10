-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access_request_open(r access_requests) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT r.granted_at IS NULL AND r.created_at >= now() - interval '30 days' AND NOT EXISTS (
    SELECT 1 FROM person_state s
    WHERE s.kind = 'inbox_item' AND s.seq = r.activity_seq AND s.done AND s.user_id = ANY(r.granters)
  ) AND NOT EXISTS (
    SELECT 1 FROM access_requests n
    WHERE coalesce(n.dashboard_id, n.observation_id) = coalesce(r.dashboard_id, r.observation_id)
      AND n.requester_kind = r.requester_kind AND n.requester_id = r.requester_id
      AND (n.created_at, n.id) > (r.created_at, r.id)
  )
$$;
-- +goose StatementEnd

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
        SELECT 1 FROM person_state s WHERE s.kind = 'inbox_item' AND s.seq = a.seq AND s.user_id = reader AND s.done
      )))
    ) THEN 'access_request'
    WHEN a.type = 'datasource_access.requested' AND EXISTS (
      SELECT 1 FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE m.user_id = reader AND m.workspace_id = a.workspace_id AND m.role = 'admin' AND u.deactivated_at IS NULL
    ) AND EXISTS (
      SELECT 1 FROM datasource_access_requests r
      WHERE r.id = a.target_id AND (datasource_access_request_open(r) OR EXISTS (
        SELECT 1 FROM person_state s WHERE s.kind = 'inbox_item' AND s.seq = a.seq AND s.user_id = reader AND s.done
      ))
    ) THEN 'datasource_access'
    WHEN a.type IN ('saved_agent.woke', 'saved_agent.wake_refused') AND a.data->'notify' @> to_jsonb(reader::text)
    THEN 'saved_agent_wake'
  END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_personal_folder_contents() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
  gone uuid[];
BEGIN
  DELETE FROM saved_searches s USING folders f WHERE s.folder_id = f.id AND f.owner_id = OLD.id;
  DELETE FROM findings x USING folders f WHERE x.folder_id = f.id AND f.owner_id = OLD.id;
  DELETE FROM observations o USING folders f WHERE o.folder_id = f.id AND f.owner_id = OLD.id;
  WITH removed AS (
    DELETE FROM dashboards d USING folders f WHERE d.folder_id = f.id AND f.owner_id = OLD.id RETURNING d.id
  ) SELECT coalesce(array_agg(id), '{}') INTO gone FROM removed;
  DELETE FROM person_state WHERE kind = 'star' AND target_kind = 'dashboard' AND target_id = ANY(gone);
  RETURN OLD;
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION access_request_open(r access_requests) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT r.granted_at IS NULL AND r.created_at >= now() - interval '30 days' AND NOT EXISTS (
    SELECT 1 FROM inbox_item_states s
    WHERE s.seq = r.activity_seq AND s.done AND s.user_id = ANY(r.granters)
  ) AND NOT EXISTS (
    SELECT 1 FROM access_requests n
    WHERE coalesce(n.dashboard_id, n.observation_id) = coalesce(r.dashboard_id, r.observation_id)
      AND n.requester_kind = r.requester_kind AND n.requester_id = r.requester_id
      AND (n.created_at, n.id) > (r.created_at, r.id)
  )
$$;
-- +goose StatementEnd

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
      SELECT 1 FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE m.user_id = reader AND m.workspace_id = a.workspace_id AND m.role = 'admin' AND u.deactivated_at IS NULL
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

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_personal_folder_contents() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  DELETE FROM saved_searches s USING folders f WHERE s.folder_id = f.id AND f.owner_id = OLD.id;
  DELETE FROM findings x USING folders f WHERE x.folder_id = f.id AND f.owner_id = OLD.id;
  DELETE FROM observations o USING folders f WHERE o.folder_id = f.id AND f.owner_id = OLD.id;
  DELETE FROM dashboards d USING folders f WHERE d.folder_id = f.id AND f.owner_id = OLD.id;
  RETURN OLD;
END
$$;
-- +goose StatementEnd
