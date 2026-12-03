-- +goose Up
CREATE TABLE chat_queued_turns (
    chat_id uuid PRIMARY KEY REFERENCES chats(id) ON DELETE CASCADE,
    prompt text NOT NULL,
    kind text NOT NULL,
    client_id uuid DEFAULT gen_random_uuid() NOT NULL,
    requested_by_name text NOT NULL,
    origin text,
    due_at timestamp with time zone,
    starting_until timestamp with time zone,
    start_attempts integer DEFAULT 0 NOT NULL,
    created_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    updated_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT chat_queued_turns_kind_check CHECK ((kind = ANY (ARRAY['ask'::text, 'investigate'::text, 'revise'::text]))),
    CONSTRAINT chat_queued_turns_prompt_check CHECK (((length(prompt) >= 1) AND (length(prompt) <= 4000))),
    CONSTRAINT chat_queued_turns_origin_check CHECK (((origin IS NULL) OR (origin = ANY (ARRAY['web'::text, 'cli'::text, 'api'::text])))),
    CONSTRAINT chat_queued_turns_start_attempts_check CHECK ((start_attempts >= 0))
);

-- +goose Down
DROP TABLE chat_queued_turns;
