-- +goose Up
CREATE TABLE conversations (
    id uuid DEFAULT gen_random_uuid() NOT NULL PRIMARY KEY,
    workspace_id uuid DEFAULT current_setting('slashobserve.workspace_id')::uuid NOT NULL REFERENCES workspaces(id),
    subject_kind text NOT NULL,
    dashboard_id uuid,
    observation_id uuid,
    proposal_id uuid,
    agent_id uuid,
    visibility text NOT NULL,
    owner_kind text,
    owner_id uuid,
    title text,
    responder_id uuid,
    scope jsonb,
    seen_xid xid8,
    seen_seq bigint,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    last_message_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT conversations_workspace_id_id_key UNIQUE (workspace_id, id),
    CONSTRAINT conversations_subject_kind_check CHECK (subject_kind = ANY (ARRAY['home'::text, 'dashboard'::text, 'observation'::text, 'proposal'::text, 'agent'::text])),
    CONSTRAINT conversations_subject_check CHECK ((dashboard_id IS NULL OR subject_kind = 'dashboard') AND (observation_id IS NULL OR subject_kind = 'observation')
        AND (proposal_id IS NULL OR subject_kind = 'proposal') AND (agent_id IS NULL OR subject_kind = 'agent')),
    CONSTRAINT conversations_visibility_check CHECK (visibility = ANY (ARRAY['private'::text, 'shared'::text])),
    CONSTRAINT conversations_owner_kind_check CHECK (owner_kind = ANY (ARRAY['person'::text, 'agent'::text])),
    CONSTRAINT conversations_owner_check CHECK ((owner_kind IS NULL) = (owner_id IS NULL) AND (visibility <> 'private' OR owner_id IS NOT NULL)),
    CONSTRAINT conversations_title_check CHECK (title IS NULL OR char_length(title) BETWEEN 1 AND 120),
    CONSTRAINT conversations_scope_check CHECK (scope IS NULL OR (jsonb_typeof(scope) = 'object' AND pg_column_size(scope) <= 16384)),
    CONSTRAINT conversations_seen_check CHECK ((seen_xid IS NULL) = (seen_seq IS NULL)),
    CONSTRAINT conversations_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE SET NULL (dashboard_id),
    CONSTRAINT conversations_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE SET NULL (observation_id),
    CONSTRAINT conversations_proposal_id_fkey FOREIGN KEY (workspace_id, proposal_id) REFERENCES proposals (workspace_id, id) ON DELETE SET NULL (proposal_id),
    CONSTRAINT conversations_agent_id_fkey FOREIGN KEY (workspace_id, agent_id) REFERENCES agents (workspace_id, id) ON DELETE SET NULL (agent_id),
    CONSTRAINT conversations_responder_id_fkey FOREIGN KEY (workspace_id, responder_id) REFERENCES agents (workspace_id, id) ON DELETE SET NULL (responder_id)
);
CREATE UNIQUE INDEX conversations_shared_subject_key ON conversations USING btree (subject_kind, (COALESCE(dashboard_id, observation_id, proposal_id, agent_id)))
    WHERE visibility = 'shared' AND COALESCE(dashboard_id, observation_id, proposal_id, agent_id) IS NOT NULL;
CREATE INDEX conversations_owner_recent_idx ON conversations USING btree (workspace_id, owner_id, last_message_at DESC, id DESC) WHERE owner_id IS NOT NULL;
CREATE INDEX conversations_dashboard_idx ON conversations USING btree (dashboard_id) WHERE dashboard_id IS NOT NULL;
CREATE INDEX conversations_observation_idx ON conversations USING btree (observation_id) WHERE observation_id IS NOT NULL;
CREATE INDEX conversations_proposal_idx ON conversations USING btree (proposal_id) WHERE proposal_id IS NOT NULL;
CREATE INDEX conversations_agent_idx ON conversations USING btree (agent_id) WHERE agent_id IS NOT NULL;
CREATE INDEX conversations_responder_idx ON conversations USING btree (responder_id) WHERE responder_id IS NOT NULL;
ALTER TABLE conversations ENABLE ROW LEVEL SECURITY;
CREATE POLICY conversations_workspace ON conversations
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

CREATE TABLE messages (
    id uuid DEFAULT gen_random_uuid() NOT NULL PRIMARY KEY,
    workspace_id uuid DEFAULT current_setting('slashobserve.workspace_id')::uuid NOT NULL REFERENCES workspaces(id),
    conversation_id uuid NOT NULL,
    thread_id uuid,
    reply_to_id uuid,
    run_id uuid,
    kind text DEFAULT 'message'::text NOT NULL,
    state text DEFAULT 'sent'::text NOT NULL,
    author_kind text NOT NULL,
    author_id uuid NOT NULL,
    author_name text NOT NULL,
    author_email text,
    origin text,
    origin_client text,
    body text NOT NULL,
    refs jsonb DEFAULT '{}'::jsonb NOT NULL,
    dashboard_id uuid,
    dashboard_version integer,
    resolved_by_version integer,
    resolved_at timestamp with time zone,
    resolved_by_kind text,
    resolved_by_id uuid,
    resolved_by_name text,
    resolved_run_id uuid,
    digest jsonb,
    last_reply_at timestamp with time zone,
    agent_id uuid,
    agent_off boolean DEFAULT false NOT NULL,
    due_at timestamp with time zone,
    start_attempts integer DEFAULT 0 NOT NULL,
    starting_until timestamp with time zone,
    model text,
    effort text,
    client_id text,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    edited_at timestamp with time zone,
    CONSTRAINT messages_workspace_id_id_key UNIQUE (workspace_id, id),
    CONSTRAINT messages_workspace_id_conversation_id_id_key UNIQUE (workspace_id, conversation_id, id),
    CONSTRAINT messages_client_key UNIQUE (workspace_id, author_kind, author_id, client_id),
    CONSTRAINT messages_kind_check CHECK (kind = ANY (ARRAY['message'::text, 'wake'::text, 'run'::text, 'system'::text])),
    CONSTRAINT messages_state_check CHECK (state = ANY (ARRAY['sent'::text, 'queued'::text, 'starting'::text, 'failed'::text])),
    CONSTRAINT messages_author_kind_check CHECK (author_kind = ANY (ARRAY['user'::text, 'service_account'::text, 'agent'::text])),
    CONSTRAINT messages_origin_check CHECK (origin = ANY (ARRAY['web'::text, 'cli'::text, 'mcp'::text, 'api'::text])),
    CONSTRAINT messages_origin_client_check CHECK (origin_client IS NULL OR (origin = 'mcp' AND char_length(origin_client) BETWEEN 1 AND 64)),
    CONSTRAINT messages_body_check CHECK (char_length(body) <= 4000 AND (kind <> 'message' OR char_length(body) >= 1)),
    CONSTRAINT messages_refs_check CHECK (jsonb_typeof(refs) = 'object' AND pg_column_size(refs) <= 16384),
    CONSTRAINT messages_thread_check CHECK (thread_id <> id),
    CONSTRAINT messages_reply_check CHECK (thread_id IS NULL OR num_nonnulls(resolved_at, resolved_by_kind, resolved_by_id, resolved_by_name, resolved_run_id, resolved_by_version, digest, last_reply_at) = 0),
    CONSTRAINT messages_resolved_check CHECK ((resolved_at IS NULL) = (resolved_by_kind IS NULL)),
    CONSTRAINT messages_resolved_by_kind_check CHECK (resolved_by_kind = ANY (ARRAY['user'::text, 'service_account'::text, 'agent'::text])),
    CONSTRAINT messages_anchor_check CHECK ((dashboard_id IS NULL) = (dashboard_version IS NULL)),
    CONSTRAINT messages_resolved_by_version_check CHECK (resolved_by_version IS NULL OR (resolved_at IS NOT NULL AND dashboard_id IS NOT NULL AND resolved_by_version >= dashboard_version)),
    CONSTRAINT messages_digest_check CHECK (digest IS NULL OR jsonb_typeof(digest) = 'object'),
    CONSTRAINT messages_start_attempts_check CHECK (start_attempts >= 0),
    CONSTRAINT messages_client_id_check CHECK (client_id IS NULL OR char_length(client_id) BETWEEN 1 AND 128),
    CONSTRAINT messages_conversation_id_fkey FOREIGN KEY (workspace_id, conversation_id) REFERENCES conversations (workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT messages_thread_id_fkey FOREIGN KEY (workspace_id, conversation_id, thread_id) REFERENCES messages (workspace_id, conversation_id, id) ON DELETE CASCADE,
    CONSTRAINT messages_reply_to_id_fkey FOREIGN KEY (workspace_id, reply_to_id) REFERENCES messages (workspace_id, id) ON DELETE SET NULL (reply_to_id),
    CONSTRAINT messages_dashboard_version_fkey FOREIGN KEY (workspace_id, dashboard_id, dashboard_version) REFERENCES dashboard_versions (workspace_id, dashboard_id, version) ON DELETE CASCADE,
    CONSTRAINT messages_resolved_by_version_fkey FOREIGN KEY (workspace_id, dashboard_id, resolved_by_version) REFERENCES dashboard_versions (workspace_id, dashboard_id, version) ON DELETE SET NULL (resolved_by_version),
    CONSTRAINT messages_agent_id_fkey FOREIGN KEY (workspace_id, agent_id) REFERENCES agents (workspace_id, id) ON DELETE SET NULL (agent_id)
);
CREATE UNIQUE INDEX messages_queued_key ON messages USING btree (conversation_id, (COALESCE(thread_id, conversation_id))) WHERE state = 'queued';
CREATE INDEX messages_conversation_created_idx ON messages USING btree (workspace_id, conversation_id, created_at);
CREATE INDEX messages_thread_created_idx ON messages USING btree (thread_id, created_at, id) WHERE thread_id IS NOT NULL;
CREATE INDEX messages_reply_to_idx ON messages USING btree (reply_to_id) WHERE reply_to_id IS NOT NULL;
CREATE INDEX messages_run_idx ON messages USING btree (run_id) WHERE run_id IS NOT NULL;
CREATE INDEX messages_resolved_run_idx ON messages USING btree (resolved_run_id) WHERE resolved_run_id IS NOT NULL;
CREATE INDEX messages_dashboard_idx ON messages USING btree (dashboard_id, dashboard_version) WHERE dashboard_id IS NOT NULL;
CREATE INDEX messages_agent_idx ON messages USING btree (agent_id) WHERE agent_id IS NOT NULL;
CREATE INDEX messages_mentions_idx ON messages USING gin ((refs -> 'mentions') jsonb_path_ops);
CREATE INDEX messages_anchor_block_idx ON messages USING btree ((refs #>> '{anchor,block_id}')) WHERE refs #>> '{anchor,block_id}' IS NOT NULL;
CREATE INDEX messages_anchor_annotation_idx ON messages USING btree ((refs #>> '{anchor,annotation_id}')) WHERE refs #>> '{anchor,annotation_id}' IS NOT NULL;
CREATE INDEX messages_search_idx ON messages USING gin (message_search_vector(body));
ALTER TABLE messages ENABLE ROW LEVEL SECURITY;
CREATE POLICY messages_workspace ON messages
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

CREATE TABLE runs (
    id uuid DEFAULT gen_random_uuid() NOT NULL PRIMARY KEY,
    workspace_id uuid DEFAULT current_setting('slashobserve.workspace_id')::uuid NOT NULL REFERENCES workspaces(id),
    conversation_id uuid,
    message_id uuid,
    kind text NOT NULL,
    intent text NOT NULL,
    title text,
    agent_id uuid,
    requested_by_kind text NOT NULL,
    requested_by_id uuid NOT NULL,
    requested_by_name text NOT NULL,
    origin text NOT NULL,
    state text DEFAULT 'queued'::text NOT NULL,
    failure_code text,
    dashboard_id uuid,
    applies_run_id uuid,
    continues_id uuid,
    read_restricted boolean DEFAULT false NOT NULL,
    model text,
    effort text,
    input jsonb DEFAULT '{}'::jsonb NOT NULL,
    session jsonb,
    push_config bytea,
    attempt integer DEFAULT 0 NOT NULL,
    claim_epoch integer DEFAULT 0 NOT NULL,
    lease_until timestamp with time zone,
    started_at timestamp with time zone,
    cancel_requested_at timestamp with time zone,
    conclude_requested_at timestamp with time zone,
    error text,
    usage jsonb,
    last_event_seq bigint DEFAULT 0 NOT NULL,
    rerun_of uuid,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    finished_at timestamp with time zone,
    CONSTRAINT runs_workspace_id_id_key UNIQUE (workspace_id, id),
    CONSTRAINT runs_kind_check CHECK (kind = ANY (ARRAY['ask'::text, 'investigate'::text, 'revise'::text, 'build'::text])),
    CONSTRAINT runs_intent_check CHECK (intent = ANY (ARRAY['ask'::text, 'apply'::text, 'suggest'::text])),
    CONSTRAINT runs_requested_by_kind_check CHECK (requested_by_kind = ANY (ARRAY['user'::text, 'service_account'::text, 'agent'::text])),
    CONSTRAINT runs_origin_check CHECK (origin = ANY (ARRAY['person'::text, 'mention'::text, 'agent'::text, 'a2a'::text, 'system'::text])),
    CONSTRAINT runs_state_check CHECK (state = ANY (ARRAY['queued'::text, 'running'::text, 'canceling'::text, 'input_required'::text, 'succeeded'::text, 'failed'::text, 'canceled'::text])),
    CONSTRAINT runs_canceling_check CHECK (state <> 'canceling' OR cancel_requested_at IS NOT NULL),
    CONSTRAINT runs_applies_run_check CHECK (applies_run_id IS NULL OR intent = 'apply'),
    CONSTRAINT runs_title_check CHECK (title IS NULL OR char_length(title) BETWEEN 1 AND 120),
    CONSTRAINT runs_error_check CHECK (error IS NULL OR char_length(error) <= 500),
    CONSTRAINT runs_input_check CHECK (jsonb_typeof(input) = 'object' AND pg_column_size(input) <= 65536),
    CONSTRAINT runs_session_check CHECK (session IS NULL OR jsonb_typeof(session) = 'object'),
    CONSTRAINT runs_usage_check CHECK (usage IS NULL OR jsonb_typeof(usage) = 'object'),
    CONSTRAINT runs_push_config_check CHECK (push_config IS NULL OR octet_length(push_config) BETWEEN 1 AND 8192),
    CONSTRAINT runs_attempt_check CHECK (attempt >= 0),
    CONSTRAINT runs_claim_epoch_check CHECK (claim_epoch >= 0),
    CONSTRAINT runs_last_event_seq_check CHECK (last_event_seq >= 0),
    CONSTRAINT runs_conversation_id_fkey FOREIGN KEY (workspace_id, conversation_id) REFERENCES conversations (workspace_id, id) ON DELETE SET NULL (conversation_id),
    CONSTRAINT runs_message_id_fkey FOREIGN KEY (workspace_id, message_id) REFERENCES messages (workspace_id, id) ON DELETE SET NULL (message_id),
    CONSTRAINT runs_agent_id_fkey FOREIGN KEY (workspace_id, agent_id) REFERENCES agents (workspace_id, id) ON DELETE SET NULL (agent_id),
    CONSTRAINT runs_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT runs_applies_run_id_fkey FOREIGN KEY (workspace_id, applies_run_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (applies_run_id),
    CONSTRAINT runs_continues_id_fkey FOREIGN KEY (workspace_id, continues_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (continues_id),
    CONSTRAINT runs_rerun_of_fkey FOREIGN KEY (workspace_id, rerun_of) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (rerun_of)
);
CREATE UNIQUE INDEX runs_running_dashboard_key ON runs USING btree (workspace_id, dashboard_id)
    WHERE state = ANY (ARRAY['running'::text, 'canceling'::text]) AND kind = ANY (ARRAY['revise'::text, 'build'::text]);
CREATE UNIQUE INDEX runs_applies_run_key ON runs USING btree (applies_run_id)
    WHERE applies_run_id IS NOT NULL AND state = ANY (ARRAY['queued'::text, 'running'::text, 'canceling'::text, 'input_required'::text, 'succeeded'::text]);
CREATE INDEX runs_applies_run_idx ON runs USING btree (applies_run_id) WHERE applies_run_id IS NOT NULL;
CREATE UNIQUE INDEX runs_continues_key ON runs USING btree (continues_id) WHERE continues_id IS NOT NULL;
CREATE INDEX runs_rerun_of_idx ON runs USING btree (rerun_of) WHERE rerun_of IS NOT NULL;
CREATE INDEX runs_agent_active_idx ON runs USING btree (workspace_id, agent_id) WHERE state = ANY (ARRAY['queued'::text, 'running'::text]);
CREATE INDEX runs_agent_idx ON runs USING btree (agent_id) WHERE agent_id IS NOT NULL;
CREATE INDEX runs_conversation_idx ON runs USING btree (conversation_id, created_at, id) WHERE conversation_id IS NOT NULL;
CREATE INDEX runs_message_idx ON runs USING btree (message_id) WHERE message_id IS NOT NULL;
CREATE INDEX runs_dashboard_idx ON runs USING btree (dashboard_id, created_at DESC, id DESC) WHERE dashboard_id IS NOT NULL;
ALTER TABLE runs ENABLE ROW LEVEL SECURITY;
CREATE POLICY runs_workspace ON runs
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE messages ADD CONSTRAINT messages_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (run_id),
    ADD CONSTRAINT messages_resolved_run_id_fkey FOREIGN KEY (workspace_id, resolved_run_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (resolved_run_id);

CREATE TABLE run_events (
    workspace_id uuid DEFAULT current_setting('slashobserve.workspace_id')::uuid NOT NULL REFERENCES workspaces(id),
    run_id uuid NOT NULL,
    seq bigint NOT NULL,
    kind text NOT NULL,
    tool text,
    status text,
    data jsonb DEFAULT '{}'::jsonb NOT NULL,
    at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT run_events_pkey PRIMARY KEY (run_id, seq, at),
    CONSTRAINT run_events_seq_check CHECK (seq >= 1),
    CONSTRAINT run_events_kind_check CHECK (kind = ANY (ARRAY['step'::text, 'state'::text, 'usage'::text, 'note'::text])),
    CONSTRAINT run_events_tool_check CHECK (tool IS NULL OR char_length(tool) BETWEEN 1 AND 64),
    CONSTRAINT run_events_status_check CHECK (status IS NULL OR char_length(status) BETWEEN 1 AND 64),
    CONSTRAINT run_events_data_check CHECK (jsonb_typeof(data) = 'object' AND pg_column_size(data) <= 16384),
    CONSTRAINT run_events_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES runs (workspace_id, id) ON DELETE CASCADE
) PARTITION BY RANGE (at);
ALTER TABLE run_events ENABLE ROW LEVEL SECURITY;
CREATE POLICY run_events_workspace ON run_events
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose StatementBegin
CREATE FUNCTION run_events_add_partition(month date) RETURNS boolean
    LANGUAGE plpgsql
    AS $$
DECLARE
  starts date := date_trunc('month', month)::date;
  name text := 'run_events_' || to_char(date_trunc('month', month), 'YYYYMM');
BEGIN
  PERFORM pg_advisory_xact_lock(hashtextextended('run_events_partitions', 0));
  IF EXISTS (SELECT 1 FROM pg_inherits WHERE inhparent = 'run_events'::regclass AND inhrelid = to_regclass(name)) THEN
    RETURN false;
  END IF;
  IF to_regclass(name) IS NOT NULL THEN
    RAISE EXCEPTION 'run event partition % already exists outside run_events and is refused', name USING ERRCODE = 'duplicate_table';
  END IF;
  EXECUTE format('CREATE TABLE %I (LIKE run_events INCLUDING DEFAULTS INCLUDING CONSTRAINTS)', name);
  EXECUTE format('ALTER TABLE run_events ATTACH PARTITION %I FOR VALUES FROM (%L) TO (%L)', name,
    starts::timestamp AT TIME ZONE 'UTC', (starts + interval '1 month')::timestamp AT TIME ZONE 'UTC');
  RETURN true;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
  month date;
BEGIN
  FOR month IN SELECT generate_series(date_trunc('month', (now() - interval '1 hour') AT TIME ZONE 'UTC'), date_trunc('month', now() AT TIME ZONE 'UTC') + interval '2 months', interval '1 month')::date LOOP
    PERFORM run_events_add_partition(month);
  END LOOP;
END
$$;
-- +goose StatementEnd

CREATE TABLE run_outputs (
    workspace_id uuid DEFAULT current_setting('slashobserve.workspace_id')::uuid NOT NULL REFERENCES workspaces(id),
    run_id uuid NOT NULL,
    seq integer NOT NULL,
    kind text NOT NULL,
    ref_kind text,
    ref_id uuid,
    ref_version integer,
    body jsonb DEFAULT '{}'::jsonb NOT NULL,
    placed_by_id uuid REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    updated_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT run_outputs_pkey PRIMARY KEY (run_id, seq),
    CONSTRAINT run_outputs_seq_check CHECK (seq >= 1),
    CONSTRAINT run_outputs_kind_check CHECK (kind = ANY (ARRAY['answer'::text, 'proposal'::text, 'version'::text, 'block'::text, 'placement'::text, 'draft'::text])),
    CONSTRAINT run_outputs_ref_check CHECK ((ref_kind IS NULL) = (ref_id IS NULL) AND (ref_version IS NULL OR ref_id IS NOT NULL)),
    CONSTRAINT run_outputs_ref_kind_check CHECK (ref_kind IS NULL OR char_length(ref_kind) BETWEEN 1 AND 32),
    CONSTRAINT run_outputs_ref_version_check CHECK (ref_version >= 1),
    CONSTRAINT run_outputs_body_check CHECK (jsonb_typeof(body) = 'object'),
    CONSTRAINT run_outputs_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES runs (workspace_id, id) ON DELETE CASCADE
);
CREATE INDEX run_outputs_ref_idx ON run_outputs USING btree (workspace_id, ref_kind, ref_id) WHERE ref_id IS NOT NULL;
CREATE UNIQUE INDEX run_outputs_answer_key ON run_outputs USING btree (run_id) WHERE kind = 'answer';
CREATE UNIQUE INDEX run_outputs_draft_key ON run_outputs USING btree (run_id) WHERE kind = 'draft';
CREATE INDEX run_outputs_placed_by_idx ON run_outputs USING btree (placed_by_id) WHERE placed_by_id IS NOT NULL;
CREATE INDEX run_outputs_root_cause_component_search_idx ON run_outputs USING gin (search_vector(body ->> 'root_cause_component', ''::text, ''::text, ''::text))
    WHERE kind = 'answer' AND body ? 'root_cause_component';
ALTER TABLE run_outputs ENABLE ROW LEVEL SECURITY;
CREATE POLICY run_outputs_workspace ON run_outputs
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

CREATE TABLE message_reactions (
    workspace_id uuid DEFAULT current_setting('slashobserve.workspace_id')::uuid NOT NULL REFERENCES workspaces(id),
    message_id uuid NOT NULL,
    actor_kind text NOT NULL,
    actor_id uuid NOT NULL,
    actor_name text NOT NULL,
    emoji text NOT NULL,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT message_reactions_pkey PRIMARY KEY (message_id, actor_kind, actor_id, emoji),
    CONSTRAINT message_reactions_actor_kind_check CHECK (actor_kind = ANY (ARRAY['person'::text, 'agent'::text])),
    CONSTRAINT message_reactions_emoji_check CHECK (octet_length(emoji) BETWEEN 1 AND 32),
    CONSTRAINT message_reactions_message_id_fkey FOREIGN KEY (workspace_id, message_id) REFERENCES messages (workspace_id, id) ON DELETE CASCADE
);
CREATE INDEX message_reactions_message_idx ON message_reactions USING btree (workspace_id, message_id);
ALTER TABLE message_reactions ENABLE ROW LEVEL SECURITY;
CREATE POLICY message_reactions_workspace ON message_reactions
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE agent_trigger_firings ADD COLUMN message_id uuid;
ALTER TABLE agent_trigger_firings ADD CONSTRAINT agent_trigger_firings_message_id_fkey FOREIGN KEY (workspace_id, message_id) REFERENCES messages (workspace_id, id) ON DELETE SET NULL (message_id);
CREATE INDEX agent_trigger_firings_message_idx ON agent_trigger_firings USING btree (message_id) WHERE message_id IS NOT NULL;

ALTER TABLE run_tokens ADD COLUMN run_id uuid;
ALTER TABLE run_tokens ADD CONSTRAINT run_tokens_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES runs (workspace_id, id) ON DELETE CASCADE;
CREATE INDEX run_tokens_run_idx ON run_tokens USING btree (run_id) WHERE run_id IS NOT NULL;

ALTER TABLE dashboard_versions ADD COLUMN run_id uuid;
ALTER TABLE dashboard_versions ADD CONSTRAINT dashboard_versions_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (run_id);

ALTER TABLE activity DROP CONSTRAINT activity_target_kind_check,
    ADD CONSTRAINT activity_target_kind_check CHECK ((target_kind = ANY (ARRAY['dashboard'::text, 'annotation'::text, 'finding'::text, 'run'::text, 'thread'::text, 'saved_search'::text, 'observation'::text, 'proposal'::text, 'user'::text, 'service_account'::text, 'webhook'::text, 'mcp_client'::text, 'outbound_domain'::text, 'grafana_connection'::text, 'public_link'::text, 'datasource'::text, 'access_request'::text, 'datasource_access'::text, 'saved_agent'::text, 'conversation'::text]))) NOT VALID;
ALTER TABLE activity VALIDATE CONSTRAINT activity_target_kind_check;

-- +goose Down
ALTER TABLE activity DROP CONSTRAINT activity_target_kind_check,
    ADD CONSTRAINT activity_target_kind_check CHECK ((target_kind = ANY (ARRAY['dashboard'::text, 'annotation'::text, 'finding'::text, 'run'::text, 'thread'::text, 'saved_search'::text, 'observation'::text, 'proposal'::text, 'user'::text, 'service_account'::text, 'webhook'::text, 'mcp_client'::text, 'outbound_domain'::text, 'grafana_connection'::text, 'public_link'::text, 'datasource'::text, 'access_request'::text, 'datasource_access'::text, 'saved_agent'::text]))) NOT VALID;
ALTER TABLE dashboard_versions DROP COLUMN run_id;
ALTER TABLE run_tokens DROP COLUMN run_id;
ALTER TABLE agent_trigger_firings DROP COLUMN message_id;
DROP TABLE message_reactions;
DROP TABLE run_outputs;
DROP TABLE run_events;
DROP FUNCTION run_events_add_partition(date);
ALTER TABLE messages DROP CONSTRAINT messages_run_id_fkey, DROP CONSTRAINT messages_resolved_run_id_fkey;
DROP TABLE runs;
DROP TABLE messages;
DROP TABLE conversations;
