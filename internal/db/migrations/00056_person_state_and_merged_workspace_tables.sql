-- +goose Up
CREATE TABLE person_state (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid DEFAULT current_setting('slashobserve.workspace_id')::uuid NOT NULL,
    user_id uuid NOT NULL,
    kind text NOT NULL,
    target_kind text,
    target_id uuid,
    seq bigint,
    read_xid xid8,
    read_seq bigint,
    read_at timestamp with time zone,
    pinned_at timestamp with time zone,
    archived_at timestamp with time zone,
    muted boolean DEFAULT false NOT NULL,
    unread boolean,
    done boolean,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT person_state_pkey PRIMARY KEY (id),
    CONSTRAINT person_state_workspace_id_id_key UNIQUE (workspace_id, id),
    CONSTRAINT person_state_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id),
    CONSTRAINT person_state_user_id_fkey FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE,
    CONSTRAINT person_state_seq_fkey FOREIGN KEY (workspace_id, seq) REFERENCES activity (workspace_id, seq) ON DELETE CASCADE,
    CONSTRAINT person_state_kind_check CHECK (kind = ANY (ARRAY['read'::text, 'pin'::text, 'archive'::text, 'mute'::text, 'star'::text, 'home'::text, 'inbox_item'::text, 'inbox_cursor'::text])),
    CONSTRAINT person_state_target_check CHECK (((kind = ANY (ARRAY['inbox_item'::text, 'inbox_cursor'::text])) = (target_id IS NULL)) AND ((target_kind IS NULL) = (target_id IS NULL))),
    CONSTRAINT person_state_inbox_item_check CHECK (((kind = 'inbox_item') = (seq IS NOT NULL)) AND (kind <> 'inbox_item' OR (unread IS NOT NULL AND done IS NOT NULL))),
    CONSTRAINT person_state_inbox_cursor_check CHECK (((kind = 'inbox_cursor') = (read_xid IS NOT NULL)) AND ((read_xid IS NULL) = (read_seq IS NULL))),
    CONSTRAINT person_state_stamp_check CHECK ((kind <> 'read' OR read_at IS NOT NULL) AND (kind <> 'pin' OR pinned_at IS NOT NULL) AND (kind <> 'archive' OR archived_at IS NOT NULL) AND (kind <> 'mute' OR muted))
);
CREATE UNIQUE INDEX person_state_target_key ON person_state USING btree (workspace_id, user_id, kind, target_id);
CREATE UNIQUE INDEX person_state_inbox_item_key ON person_state USING btree (workspace_id, user_id, seq) WHERE (kind = 'inbox_item');
CREATE UNIQUE INDEX person_state_inbox_cursor_key ON person_state USING btree (workspace_id, user_id) WHERE (kind = 'inbox_cursor');
CREATE UNIQUE INDEX person_state_home_key ON person_state USING btree (workspace_id, user_id) WHERE (kind = 'home');
CREATE INDEX person_state_seq_idx ON person_state USING btree (workspace_id, seq) WHERE (seq IS NOT NULL);
ALTER TABLE person_state ENABLE ROW LEVEL SECURITY;
CREATE POLICY person_state_workspace ON person_state
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

CREATE TABLE observation_links (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    workspace_id uuid DEFAULT current_setting('slashobserve.workspace_id')::uuid NOT NULL,
    observation_id uuid NOT NULL,
    kind text NOT NULL,
    dashboard_id uuid NOT NULL,
    annotation_id uuid,
    block_id uuid,
    created_by_kind text,
    created_by_id uuid,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT observation_links_pkey PRIMARY KEY (id),
    CONSTRAINT observation_links_workspace_id_id_key UNIQUE (workspace_id, id),
    CONSTRAINT observation_links_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id),
    CONSTRAINT observation_links_observation_id_fkey FOREIGN KEY (workspace_id, observation_id) REFERENCES observations (workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT observation_links_dashboard_id_fkey FOREIGN KEY (workspace_id, dashboard_id) REFERENCES dashboards (workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT observation_links_annotation_id_fkey FOREIGN KEY (workspace_id, annotation_id) REFERENCES annotations (workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT observation_links_block_id_fkey FOREIGN KEY (workspace_id, block_id) REFERENCES observation_blocks (workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT observation_links_kind_check CHECK (kind = ANY (ARRAY['link'::text, 'pin'::text])),
    CONSTRAINT observation_links_shape_check CHECK ((kind = 'pin' AND annotation_id IS NOT NULL AND block_id IS NULL) OR (kind = 'link' AND annotation_id IS NULL)),
    CONSTRAINT observation_links_created_by_check CHECK ((created_by_kind IS NULL) = (created_by_id IS NULL) AND (created_by_kind IS NULL OR created_by_kind = ANY (ARRAY['user'::text, 'service_account'::text])) AND (kind <> 'link' OR created_by_id IS NOT NULL))
);
CREATE UNIQUE INDEX observation_links_pin_key ON observation_links USING btree (observation_id, dashboard_id) WHERE (kind = 'pin');
CREATE UNIQUE INDEX observation_links_observation_key ON observation_links USING btree (observation_id, created_by_kind, created_by_id) WHERE (kind = 'link' AND block_id IS NULL);
CREATE UNIQUE INDEX observation_links_block_key ON observation_links USING btree (block_id, created_by_kind, created_by_id) WHERE (kind = 'link' AND block_id IS NOT NULL);
CREATE INDEX observation_links_observation_idx ON observation_links USING btree (observation_id);
CREATE INDEX observation_links_block_idx ON observation_links USING btree (block_id) WHERE (block_id IS NOT NULL);
CREATE INDEX observation_links_dashboard_idx ON observation_links USING btree (dashboard_id);
CREATE INDEX observation_links_annotation_idx ON observation_links USING btree (annotation_id) WHERE (annotation_id IS NOT NULL);
ALTER TABLE observation_links ENABLE ROW LEVEL SECURITY;
CREATE POLICY observation_links_workspace ON observation_links
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE dashboard_views
    ADD COLUMN day date,
    ADD COLUMN views integer,
    ADD COLUMN last_viewed_at timestamp with time zone,
    ADD CONSTRAINT dashboard_views_views_check CHECK (views IS NULL OR views > 0);
CREATE INDEX dashboard_views_day_idx ON dashboard_views USING btree (workspace_id, day) WHERE (day IS NOT NULL);

ALTER TABLE access_requests
    ADD COLUMN target_kind text,
    ADD COLUMN target_id uuid,
    ADD COLUMN decision text,
    ADD COLUMN decided_at timestamp with time zone,
    ADD COLUMN decided_by_kind text,
    ADD COLUMN decided_by_id uuid,
    ADD COLUMN decided_by_name text,
    ADD CONSTRAINT access_requests_workspace_id_id_key UNIQUE (workspace_id, id),
    ADD CONSTRAINT access_requests_target_check CHECK ((target_kind IS NULL) = (target_id IS NULL) AND (target_kind IS NULL OR target_kind = ANY (ARRAY['dashboard'::text, 'observation'::text, 'datasource'::text]))),
    ADD CONSTRAINT access_requests_decision_check CHECK ((decision IS NULL) = (decided_at IS NULL) AND (decision IS NULL OR decision = ANY (ARRAY['granted'::text, 'declined'::text, 'expired'::text])));
ALTER TABLE access_requests DROP CONSTRAINT access_requests_check,
    ADD CONSTRAINT access_requests_check CHECK (num_nonnulls(dashboard_id, observation_id) = CASE WHEN target_kind = 'datasource' THEN 0 ELSE 1 END);
CREATE UNIQUE INDEX access_requests_datasource_open_key ON access_requests USING btree (workspace_id, target_id, requester_id) WHERE (target_kind = 'datasource' AND decision IS NULL);
CREATE INDEX access_requests_target_idx ON access_requests USING btree (workspace_id, target_kind, target_id, requester_kind, requester_id) WHERE (target_kind IS NOT NULL);

ALTER TABLE workspace_members
    ADD COLUMN id uuid DEFAULT gen_random_uuid() NOT NULL,
    ADD COLUMN state text DEFAULT 'active' NOT NULL,
    ADD COLUMN email text,
    ADD COLUMN invited_by_kind text,
    ADD COLUMN invited_by_id uuid,
    ADD COLUMN invited_by_name text;
ALTER TABLE workspace_members
    ADD CONSTRAINT workspace_members_id_key UNIQUE (id),
    ADD CONSTRAINT workspace_members_workspace_id_id_key UNIQUE (workspace_id, id),
    ADD CONSTRAINT workspace_members_state_check CHECK (state = ANY (ARRAY['active'::text, 'invited'::text])),
    ADD CONSTRAINT workspace_members_state_user_check CHECK ((state = 'active') = (user_id IS NOT NULL)),
    ADD CONSTRAINT workspace_members_invited_check CHECK (state = 'active' OR (email IS NOT NULL AND invited_by_kind IS NOT NULL AND invited_by_id IS NOT NULL)),
    ADD CONSTRAINT workspace_members_email_check CHECK (email IS NULL OR (octet_length(email) >= 3 AND octet_length(email) <= 254)),
    ADD CONSTRAINT workspace_members_invited_by_kind_check CHECK (invited_by_kind IS NULL OR invited_by_kind = ANY (ARRAY['user'::text, 'service_account'::text]));
CREATE UNIQUE INDEX workspace_members_invited_email_key ON workspace_members USING btree (workspace_id, lower(email)) WHERE (state = 'invited');
CREATE INDEX workspace_members_invited_idx ON workspace_members USING btree (workspace_id, created_at DESC, id DESC) WHERE (state = 'invited');

-- +goose Down
DROP INDEX workspace_members_invited_idx;
DROP INDEX workspace_members_invited_email_key;
DELETE FROM workspace_members WHERE state = 'invited';
ALTER TABLE workspace_members
    DROP CONSTRAINT workspace_members_invited_by_kind_check,
    DROP CONSTRAINT workspace_members_email_check,
    DROP CONSTRAINT workspace_members_invited_check,
    DROP CONSTRAINT workspace_members_state_user_check,
    DROP CONSTRAINT workspace_members_state_check,
    DROP CONSTRAINT workspace_members_workspace_id_id_key,
    DROP CONSTRAINT workspace_members_id_key;
ALTER TABLE workspace_members
    DROP COLUMN invited_by_name,
    DROP COLUMN invited_by_id,
    DROP COLUMN invited_by_kind,
    DROP COLUMN email,
    DROP COLUMN state,
    DROP COLUMN id;

DROP INDEX access_requests_target_idx;
DROP INDEX access_requests_datasource_open_key;
DELETE FROM access_requests WHERE target_kind = 'datasource';
ALTER TABLE access_requests DROP CONSTRAINT access_requests_check,
    ADD CONSTRAINT access_requests_check CHECK (num_nonnulls(dashboard_id, observation_id) = 1);
ALTER TABLE access_requests
    DROP CONSTRAINT access_requests_decision_check,
    DROP CONSTRAINT access_requests_target_check,
    DROP CONSTRAINT access_requests_workspace_id_id_key;
ALTER TABLE access_requests
    DROP COLUMN decided_by_name,
    DROP COLUMN decided_by_id,
    DROP COLUMN decided_by_kind,
    DROP COLUMN decided_at,
    DROP COLUMN decision,
    DROP COLUMN target_id,
    DROP COLUMN target_kind;

DROP INDEX dashboard_views_day_idx;
ALTER TABLE dashboard_views
    DROP CONSTRAINT dashboard_views_views_check,
    DROP COLUMN last_viewed_at,
    DROP COLUMN views,
    DROP COLUMN day;

DROP TABLE observation_links;
DROP TABLE person_state;
