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
    CONSTRAINT person_state_seq_fkey FOREIGN KEY (workspace_id, seq) REFERENCES activity (workspace_id, seq) ON DELETE CASCADE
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
    CONSTRAINT observation_links_block_id_fkey FOREIGN KEY (workspace_id, block_id) REFERENCES observation_blocks (workspace_id, id) ON DELETE CASCADE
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
    ADD COLUMN last_viewed_at timestamp with time zone;
CREATE INDEX dashboard_views_day_idx ON dashboard_views USING btree (workspace_id, day) WHERE (day IS NOT NULL);

ALTER TABLE access_requests
    ADD COLUMN target_kind text,
    ADD COLUMN target_id uuid,
    ADD COLUMN decision text,
    ADD COLUMN decided_at timestamp with time zone,
    ADD COLUMN decided_by_kind text,
    ADD COLUMN decided_by_id uuid,
    ADD COLUMN decided_by_name text,
    ADD CONSTRAINT access_requests_workspace_id_id_key UNIQUE (workspace_id, id);
ALTER TABLE access_requests DROP CONSTRAINT access_requests_check,
    ADD CONSTRAINT access_requests_check CHECK (num_nonnulls(dashboard_id, observation_id) = 1 OR coalesce(target_kind = 'datasource', false));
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
    ADD CONSTRAINT workspace_members_state_user_check CHECK ((state = 'active') = (user_id IS NOT NULL));
CREATE UNIQUE INDEX workspace_members_invited_email_key ON workspace_members USING btree (workspace_id, lower(email)) WHERE (state = 'invited');
CREATE INDEX workspace_members_invited_idx ON workspace_members USING btree (workspace_id, created_at DESC, id DESC) WHERE (state = 'invited');

-- +goose Down
DROP INDEX workspace_members_invited_idx;
DROP INDEX workspace_members_invited_email_key;
DELETE FROM workspace_members WHERE state = 'invited';
ALTER TABLE workspace_members
    DROP CONSTRAINT workspace_members_state_user_check,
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
    DROP COLUMN last_viewed_at,
    DROP COLUMN views,
    DROP COLUMN day;

DROP TABLE observation_links;
DROP TABLE person_state;
