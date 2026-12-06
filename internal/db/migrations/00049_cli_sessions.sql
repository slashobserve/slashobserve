-- +goose Up
ALTER TABLE sessions ADD COLUMN kind text DEFAULT 'browser' NOT NULL,
    ADD COLUMN label text,
    ADD CONSTRAINT sessions_kind_check CHECK ((kind = ANY (ARRAY['browser'::text, 'cli'::text]))),
    ADD CONSTRAINT sessions_label_check CHECK (((label IS NULL) OR ((length(label) >= 1) AND (length(label) <= 256))));
CREATE INDEX sessions_user_kind_idx ON sessions (user_id, kind);

CREATE TABLE cli_login_requests (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    redirect_uri text NOT NULL,
    state text NOT NULL,
    code_challenge text NOT NULL,
    label text,
    browser_hash bytea NOT NULL,
    code_hash bytea,
    expires_at timestamp with time zone NOT NULL,
    CONSTRAINT cli_login_requests_pkey PRIMARY KEY (id),
    CONSTRAINT cli_login_requests_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    CONSTRAINT cli_login_requests_code_hash_key UNIQUE (code_hash),
    CONSTRAINT cli_login_requests_redirect_uri_check CHECK (((length(redirect_uri) >= 1) AND (length(redirect_uri) <= 64))),
    CONSTRAINT cli_login_requests_state_check CHECK (((length(state) >= 1) AND (length(state) <= 256))),
    CONSTRAINT cli_login_requests_code_challenge_check CHECK ((code_challenge ~ '^[A-Za-z0-9_-]{43}$'::text)),
    CONSTRAINT cli_login_requests_label_check CHECK (((label IS NULL) OR ((length(label) >= 1) AND (length(label) <= 256)))),
    CONSTRAINT cli_login_requests_browser_hash_check CHECK ((length(browser_hash) = 32)),
    CONSTRAINT cli_login_requests_code_hash_check CHECK (((code_hash IS NULL) OR (length(code_hash) = 32)))
);
CREATE INDEX cli_login_requests_user_idx ON cli_login_requests (user_id);
CREATE INDEX cli_login_requests_expires_idx ON cli_login_requests (expires_at);

-- +goose Down
DROP TABLE cli_login_requests;
DELETE FROM sessions WHERE kind = 'cli';
DROP INDEX sessions_user_kind_idx;
ALTER TABLE sessions DROP COLUMN label, DROP COLUMN kind;
