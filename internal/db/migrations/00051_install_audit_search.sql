-- +goose Up
ALTER TABLE install_audit_events ADD COLUMN search tsvector GENERATED ALWAYS AS (to_tsvector('simple'::regconfig, ((((((((((((action || ' '::text) || COALESCE(actor_name, ''::text)) || ' '::text) || COALESCE(target_name, ''::text)) || ' '::text) || COALESCE(reason, ''::text)) || ' '::text) || COALESCE(tool, ''::text)) || ' '::text) || COALESCE(route, ''::text)) || ' '::text) || COALESCE((data ->> 'query'::text), ''::text)))) STORED NOT NULL;
CREATE INDEX install_audit_events_search_idx ON install_audit_events USING gin (search);

-- +goose Down
DROP INDEX install_audit_events_search_idx;
ALTER TABLE install_audit_events DROP COLUMN search;
