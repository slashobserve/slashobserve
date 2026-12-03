-- +goose Up
ALTER TABLE chats ADD COLUMN scope jsonb,
    ADD CONSTRAINT chats_scope_check CHECK ((scope IS NULL) OR ((jsonb_typeof(scope) = 'object'::text) AND (pg_column_size(scope) <= 16384)));

ALTER TABLE agent_requests ADD COLUMN scope jsonb,
    ADD CONSTRAINT agent_requests_scope_check CHECK ((scope IS NULL) OR ((jsonb_typeof(scope) = 'object'::text) AND (pg_column_size(scope) <= 16384)));

ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_intent_context_check;
ALTER TABLE agent_requests ADD CONSTRAINT agent_requests_intent_context_check CHECK ((((context_from IS NULL) AND (context_to IS NULL)) OR ((intent = ANY (ARRAY['ask'::text, 'apply'::text])) AND (context_from IS NOT NULL) AND (context_to IS NOT NULL) AND (context_from < context_to))));

-- +goose Down
ALTER TABLE agent_requests DROP CONSTRAINT agent_requests_intent_context_check;
ALTER TABLE agent_requests ADD CONSTRAINT agent_requests_intent_context_check CHECK ((((context_from IS NULL) AND (context_to IS NULL)) OR ((intent = 'ask'::text) AND (context_from IS NOT NULL) AND (context_to IS NOT NULL) AND (context_from < context_to))));
ALTER TABLE agent_requests DROP COLUMN scope;
ALTER TABLE chats DROP COLUMN scope;
