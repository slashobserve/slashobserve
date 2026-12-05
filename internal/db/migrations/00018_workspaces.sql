-- +goose Up
CREATE TABLE workspaces (
    id uuid NOT NULL,
    slug text NOT NULL,
    name text NOT NULL,
    state text DEFAULT 'active'::text NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT workspaces_pkey PRIMARY KEY (id),
    CONSTRAINT workspaces_slug_key UNIQUE (slug),
    CONSTRAINT workspaces_state_check CHECK ((state = ANY (ARRAY['active'::text])))
);

INSERT INTO workspaces (id, slug, name) VALUES ('00000000-0000-0000-0000-000000000001', 'default', 'Default');

-- +goose Down
DROP TABLE workspaces;
