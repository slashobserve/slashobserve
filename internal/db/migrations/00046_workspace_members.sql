-- +goose Up
CREATE TABLE workspace_members (
    workspace_id uuid DEFAULT current_setting('slashobserve.workspace_id')::uuid NOT NULL,
    user_id uuid NOT NULL,
    role text NOT NULL,
    role_source text DEFAULT 'default'::text NOT NULL,
    role_group text,
    manual_role text,
    manual_role_by_id uuid,
    manual_role_by_name text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT workspace_members_pkey PRIMARY KEY (workspace_id, user_id),
    CONSTRAINT workspace_members_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id),
    CONSTRAINT workspace_members_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT workspace_members_manual_role_by_id_fkey FOREIGN KEY (manual_role_by_id) REFERENCES users(id) ON DELETE SET NULL,
    CONSTRAINT workspace_members_role_check CHECK ((role = ANY (ARRAY['admin'::text, 'editor'::text, 'commenter'::text, 'viewer'::text]))),
    CONSTRAINT workspace_members_manual_role_check CHECK ((manual_role = ANY (ARRAY['admin'::text, 'editor'::text, 'commenter'::text, 'viewer'::text]))),
    CONSTRAINT workspace_members_role_source_check CHECK ((role_source = ANY (ARRAY['admin_emails'::text, 'first_user'::text, 'group'::text, 'manual'::text, 'default'::text])))
);
CREATE INDEX workspace_members_user_idx ON workspace_members USING btree (user_id);
ALTER TABLE workspace_members ENABLE ROW LEVEL SECURITY;
CREATE POLICY workspace_members_workspace ON workspace_members
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

INSERT INTO workspace_members (workspace_id, user_id, role, role_source, role_group, manual_role, manual_role_by_id, manual_role_by_name, created_at)
SELECT '00000000-0000-0000-0000-000000000001'::uuid, id, role, role_source, role_group, manual_role, manual_role_by_id, manual_role_by_name, created_at FROM users;

DROP TRIGGER users_personal_folder ON users;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION create_personal_folder() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  INSERT INTO folders (workspace_id, title, personal, owner_id, created_by_kind, created_by_id, created_by_name)
  SELECT NEW.workspace_id, 'My Dashboards', true, u.id, 'user', u.id, coalesce(nullif(u.name, ''), u.email) FROM users u WHERE u.id = NEW.user_id
  ON CONFLICT (workspace_id, owner_id) WHERE owner_id IS NOT NULL DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER workspace_members_personal_folder AFTER INSERT ON workspace_members FOR EACH ROW EXECUTE FUNCTION create_personal_folder();

ALTER TABLE user_invites ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE user_invites ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE user_invites ADD CONSTRAINT user_invites_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
DROP INDEX user_invites_email_idx;
CREATE UNIQUE INDEX user_invites_email_idx ON user_invites USING btree (workspace_id, lower(email));
DROP INDEX user_invites_created_idx;
CREATE INDEX user_invites_created_idx ON user_invites USING btree (workspace_id, created_at DESC, id DESC);
ALTER TABLE user_invites ENABLE ROW LEVEL SECURITY;
CREATE POLICY user_invites_workspace ON user_invites
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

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
    WHEN a.type IN ('saved_agent.woke', 'saved_agent.wake_refused') AND a.data->'notify' @> to_jsonb(reader::text)
    THEN 'saved_agent_wake'
  END
$$;
-- +goose StatementEnd

DROP POLICY user_invites_workspace ON user_invites;
ALTER TABLE user_invites DISABLE ROW LEVEL SECURITY;
DELETE FROM user_invites WHERE workspace_id <> '00000000-0000-0000-0000-000000000001'::uuid;
DROP INDEX user_invites_created_idx;
CREATE INDEX user_invites_created_idx ON user_invites USING btree (created_at DESC, id DESC);
DROP INDEX user_invites_email_idx;
CREATE UNIQUE INDEX user_invites_email_idx ON user_invites USING btree (lower(email));
ALTER TABLE user_invites DROP COLUMN workspace_id;

DROP TRIGGER workspace_members_personal_folder ON workspace_members;
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION create_personal_folder() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  INSERT INTO folders (workspace_id, title, personal, owner_id, created_by_kind, created_by_id, created_by_name)
  VALUES (coalesce(nullif(current_setting('slashobserve.workspace_id', true), '')::uuid, '00000000-0000-0000-0000-000000000001'::uuid), 'My Dashboards', true, NEW.id, 'user', NEW.id, coalesce(nullif(NEW.name, ''), NEW.email))
  ON CONFLICT (workspace_id, owner_id) WHERE owner_id IS NOT NULL DO NOTHING;
  RETURN NULL;
END
$$;
-- +goose StatementEnd
CREATE TRIGGER users_personal_folder AFTER INSERT ON users FOR EACH ROW EXECUTE FUNCTION create_personal_folder();

UPDATE users u SET role = m.role, role_source = m.role_source, role_group = m.role_group, manual_role = m.manual_role, manual_role_by_id = m.manual_role_by_id, manual_role_by_name = m.manual_role_by_name
FROM workspace_members m WHERE m.user_id = u.id AND m.workspace_id = '00000000-0000-0000-0000-000000000001'::uuid;
DROP TABLE workspace_members;
