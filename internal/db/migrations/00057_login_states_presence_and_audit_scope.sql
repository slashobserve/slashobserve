-- +goose Up
CREATE TABLE login_states (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    kind text NOT NULL,
    state_hash bytea,
    client_id text,
    user_id uuid,
    redirect_uri text,
    code_challenge text,
    browser_hash bytea,
    code_hash bytea,
    data jsonb DEFAULT '{}'::jsonb NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    CONSTRAINT login_states_pkey PRIMARY KEY (id),
    CONSTRAINT login_states_state_hash_key UNIQUE (state_hash),
    CONSTRAINT login_states_code_hash_key UNIQUE (code_hash),
    CONSTRAINT login_states_client_id_fkey FOREIGN KEY (client_id) REFERENCES oauth_clients (id) ON DELETE CASCADE,
    CONSTRAINT login_states_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE
);
CREATE INDEX login_states_expires_idx ON login_states USING btree (expires_at);
CREATE INDEX login_states_user_idx ON login_states USING btree (user_id) WHERE (user_id IS NOT NULL);
CREATE INDEX login_states_client_idx ON login_states USING btree (client_id) WHERE (client_id IS NOT NULL);

CREATE TABLE presence (
    id text NOT NULL,
    kind text NOT NULL,
    version text DEFAULT ''::text NOT NULL,
    principal_kind text,
    principal_id uuid,
    client text DEFAULT ''::text NOT NULL,
    started_at timestamp with time zone DEFAULT now() NOT NULL,
    seen_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT presence_pkey PRIMARY KEY (id)
);
CREATE INDEX presence_seen_idx ON presence USING btree (kind, seen_at);

ALTER TABLE jobs ADD COLUMN state jsonb DEFAULT '{}'::jsonb NOT NULL;

ALTER TABLE audit_events ALTER COLUMN workspace_id DROP NOT NULL;
ALTER TABLE audit_events ADD COLUMN scope text DEFAULT 'workspace'::text NOT NULL;
ALTER TABLE audit_events ADD CONSTRAINT audit_events_scope_check CHECK (((scope = 'install'::text) = (workspace_id IS NULL)));

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM audit_events WHERE workspace_id IS NULL) THEN
        RAISE EXCEPTION 'audit_events holds install rows; export them before migrating below 00057, since they belong to no workspace';
    END IF;
END
$$;
-- +goose StatementEnd
ALTER TABLE audit_events DROP CONSTRAINT audit_events_scope_check;
ALTER TABLE audit_events DROP COLUMN scope;
ALTER TABLE audit_events ALTER COLUMN workspace_id SET NOT NULL;
ALTER TABLE jobs DROP COLUMN state;
DROP TABLE presence;
DROP TABLE login_states;
