-- +goose Up
ALTER TABLE users ADD COLUMN install_admin_source text,
    ADD CONSTRAINT users_install_admin_source_check CHECK ((install_admin_source = ANY (ARRAY['admin_emails'::text, 'first_user'::text, 'manual'::text])));
UPDATE users u SET install_admin_source = CASE m.role_source WHEN 'group' THEN 'manual' ELSE m.role_source END
FROM workspace_members m
WHERE m.user_id = u.id AND m.workspace_id = '00000000-0000-0000-0000-000000000001'::uuid
  AND m.role = 'admin' AND m.role_source IN ('admin_emails', 'first_user', 'manual', 'group');

ALTER TABLE workspaces DROP CONSTRAINT workspaces_state_check,
    ADD CONSTRAINT workspaces_state_check CHECK ((state = ANY (ARRAY['active'::text, 'suspended'::text, 'deleting'::text]))),
    ADD COLUMN state_changed_at timestamp with time zone DEFAULT now() NOT NULL;

CREATE TABLE install_audit_events (
    id uuid NOT NULL,
    seq bigint GENERATED ALWAYS AS IDENTITY,
    xid xid8 DEFAULT pg_current_xact_id() NOT NULL,
    occurred_at timestamp with time zone NOT NULL,
    category text NOT NULL,
    action text NOT NULL,
    outcome text NOT NULL,
    reason text,
    status integer,
    duration_ms integer,
    actor_kind text NOT NULL,
    actor_id uuid,
    actor_name text,
    actor_role text,
    initiator text NOT NULL,
    agent_id uuid,
    agent_name text,
    run_id uuid,
    auth_method text,
    credential_id text,
    origin text NOT NULL,
    origin_client text,
    tool text,
    client_ip inet,
    user_agent text,
    request_id uuid,
    trace_id text,
    http_method text,
    route text,
    target_kind text,
    target_id text,
    target_name text,
    folder_id uuid,
    dashboard_id uuid,
    observation_id uuid,
    thread_id uuid,
    chat_id uuid,
    datasource_uid text,
    data jsonb DEFAULT '{}'::jsonb NOT NULL,
    activity_seq bigint,
    server_id text NOT NULL,
    server_version text NOT NULL,
    CONSTRAINT install_audit_events_pkey PRIMARY KEY (id),
    CONSTRAINT install_audit_events_action_check CHECK ((action ~ '^[a-z_]+\.[a-z_]+$'::text)),
    CONSTRAINT install_audit_events_actor_kind_check CHECK ((actor_kind = ANY (ARRAY['user'::text, 'service_account'::text, 'anonymous'::text, 'system'::text]))),
    CONSTRAINT install_audit_events_category_check CHECK ((category = ANY (ARRAY['auth'::text, 'access'::text, 'content'::text, 'conversation'::text, 'agent'::text, 'query'::text, 'admin'::text, 'system'::text]))),
    CONSTRAINT install_audit_events_data_check CHECK ((jsonb_typeof(data) = 'object'::text)),
    CONSTRAINT install_audit_events_initiator_check CHECK ((initiator = ANY (ARRAY['person'::text, 'agent'::text, 'system'::text]))),
    CONSTRAINT install_audit_events_outcome_check CHECK ((outcome = ANY (ARRAY['success'::text, 'denied'::text, 'failed'::text, 'unknown'::text])))
);
CREATE INDEX install_audit_events_occurred_idx ON install_audit_events USING btree (occurred_at);
CREATE INDEX install_audit_events_position_idx ON install_audit_events USING btree (xid, seq);
CREATE TRIGGER install_audit_events_append_only BEFORE UPDATE ON install_audit_events FOR EACH ROW EXECUTE FUNCTION audit_events_refuse_change();
CREATE TRIGGER install_audit_events_no_truncate BEFORE TRUNCATE ON install_audit_events FOR EACH STATEMENT EXECUTE FUNCTION audit_events_refuse_change();

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM workspaces WHERE state = 'deleting') THEN
        RAISE EXCEPTION 'a workspace is being deleted; let the purge finish before migrating below 00048, or it would be served again';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE install_audit_events;
UPDATE workspaces SET state = 'active' WHERE state <> 'active';
ALTER TABLE workspaces DROP COLUMN state_changed_at,
    DROP CONSTRAINT workspaces_state_check,
    ADD CONSTRAINT workspaces_state_check CHECK ((state = ANY (ARRAY['active'::text])));
ALTER TABLE users DROP COLUMN install_admin_source;
