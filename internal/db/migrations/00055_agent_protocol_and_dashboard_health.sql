-- +goose Up
ALTER TABLE agents
    ALTER COLUMN owner_id DROP NOT NULL,
    ALTER COLUMN instructions DROP NOT NULL,
    ADD COLUMN version integer NOT NULL DEFAULT 1,
    ADD COLUMN seen_xid xid8,
    ADD COLUMN seen_seq bigint,
    ADD COLUMN protocol text NOT NULL DEFAULT 'mcp',
    ADD COLUMN builtin boolean NOT NULL DEFAULT false,
    ADD COLUMN grant_id uuid,
    ADD COLUMN service_account_id uuid,
    ADD COLUMN role text,
    ADD COLUMN write_mode text,
    ADD COLUMN allow_private boolean NOT NULL DEFAULT false,
    ADD COLUMN card_url text,
    ADD COLUMN card jsonb,
    ADD COLUMN card_fetched_at timestamp with time zone,
    ADD COLUMN skills jsonb,
    ADD COLUMN binding text,
    ADD COLUMN endpoint_url text,
    ADD COLUMN auth_kind text,
    ADD COLUMN secret bytea,
    ADD CONSTRAINT agents_version_check CHECK (version >= 1),
    ADD CONSTRAINT agents_protocol_check CHECK (protocol = ANY (ARRAY['mcp', 'a2a'])),
    ADD CONSTRAINT agents_builtin_check CHECK (NOT builtin OR (protocol = 'mcp' AND grant_id IS NULL AND service_account_id IS NULL)),
    ADD CONSTRAINT agents_a2a_check CHECK (protocol <> 'a2a' OR (card_url IS NOT NULL AND endpoint_url IS NOT NULL)),
    ADD CONSTRAINT agents_grant_id_fkey FOREIGN KEY (workspace_id, grant_id) REFERENCES oauth_grants (workspace_id, id) ON DELETE SET NULL (grant_id),
    ADD CONSTRAINT agents_service_account_id_fkey FOREIGN KEY (workspace_id, service_account_id) REFERENCES service_accounts (workspace_id, id) ON DELETE SET NULL (service_account_id);
CREATE UNIQUE INDEX agents_observer_key ON agents USING btree (workspace_id) WHERE builtin AND owner_id IS NULL;
CREATE UNIQUE INDEX agents_grant_key ON agents USING btree (workspace_id, grant_id) WHERE grant_id IS NOT NULL;
CREATE UNIQUE INDEX agents_service_account_key ON agents USING btree (workspace_id, service_account_id) WHERE service_account_id IS NOT NULL;

ALTER TABLE dashboards
    ADD COLUMN health jsonb,
    ADD COLUMN import jsonb;
ALTER TABLE dashboards DROP CONSTRAINT dashboards_created_via_check,
    ADD CONSTRAINT dashboards_created_via_check CHECK (created_via = ANY (ARRAY['direct', 'agent', 'starter']));
CREATE UNIQUE INDEX dashboards_import_grafana_uid_key ON dashboards USING btree (workspace_id, (import->>'grafana_uid'));

-- +goose Down
DROP INDEX dashboards_import_grafana_uid_key;
ALTER TABLE dashboards DROP CONSTRAINT dashboards_created_via_check,
    ADD CONSTRAINT dashboards_created_via_check CHECK (created_via = ANY (ARRAY['direct', 'agent']));
ALTER TABLE dashboards
    DROP COLUMN import,
    DROP COLUMN health;

DROP INDEX agents_service_account_key;
DROP INDEX agents_grant_key;
DROP INDEX agents_observer_key;
ALTER TABLE agents
    DROP CONSTRAINT agents_service_account_id_fkey,
    DROP CONSTRAINT agents_grant_id_fkey,
    DROP CONSTRAINT agents_a2a_check,
    DROP CONSTRAINT agents_builtin_check,
    DROP CONSTRAINT agents_protocol_check,
    DROP CONSTRAINT agents_version_check,
    DROP COLUMN secret,
    DROP COLUMN auth_kind,
    DROP COLUMN endpoint_url,
    DROP COLUMN binding,
    DROP COLUMN skills,
    DROP COLUMN card_fetched_at,
    DROP COLUMN card,
    DROP COLUMN card_url,
    DROP COLUMN allow_private,
    DROP COLUMN write_mode,
    DROP COLUMN role,
    DROP COLUMN service_account_id,
    DROP COLUMN grant_id,
    DROP COLUMN builtin,
    DROP COLUMN protocol,
    DROP COLUMN seen_seq,
    DROP COLUMN seen_xid,
    DROP COLUMN version;
ALTER TABLE agents
    ALTER COLUMN instructions SET NOT NULL,
    ALTER COLUMN owner_id SET NOT NULL;
