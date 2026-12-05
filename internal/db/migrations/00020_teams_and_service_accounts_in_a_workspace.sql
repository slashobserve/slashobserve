-- +goose Up
ALTER TABLE teams ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE teams ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE teams ADD CONSTRAINT teams_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
DROP INDEX teams_name_idx;
CREATE UNIQUE INDEX teams_name_idx ON teams USING btree (workspace_id, lower(name));
ALTER TABLE teams ADD CONSTRAINT teams_workspace_id_id_key UNIQUE (workspace_id, id);
ALTER TABLE teams ENABLE ROW LEVEL SECURITY;
CREATE POLICY teams_workspace ON teams
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE service_accounts ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE service_accounts ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE service_accounts ADD CONSTRAINT service_accounts_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE service_accounts DROP CONSTRAINT service_accounts_name_key,
    ADD CONSTRAINT service_accounts_name_key UNIQUE (workspace_id, name);
ALTER TABLE service_accounts ADD CONSTRAINT service_accounts_workspace_id_id_key UNIQUE (workspace_id, id);
ALTER TABLE service_accounts ENABLE ROW LEVEL SECURITY;
CREATE POLICY service_accounts_workspace ON service_accounts
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE team_members ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE team_members ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE team_members ADD CONSTRAINT team_members_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE team_members DROP CONSTRAINT team_members_team_id_fkey,
    ADD CONSTRAINT team_members_team_id_fkey FOREIGN KEY (workspace_id, team_id) REFERENCES teams (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE team_members ENABLE ROW LEVEL SECURITY;
CREATE POLICY team_members_workspace ON team_members
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

ALTER TABLE service_account_keys ADD COLUMN workspace_id uuid DEFAULT '00000000-0000-0000-0000-000000000001'::uuid NOT NULL;
ALTER TABLE service_account_keys ALTER COLUMN workspace_id SET DEFAULT current_setting('slashobserve.workspace_id')::uuid;
ALTER TABLE service_account_keys ADD CONSTRAINT service_account_keys_workspace_id_fkey FOREIGN KEY (workspace_id) REFERENCES workspaces(id);
ALTER TABLE service_account_keys DROP CONSTRAINT service_account_keys_service_account_id_fkey,
    ADD CONSTRAINT service_account_keys_service_account_id_fkey FOREIGN KEY (workspace_id, service_account_id) REFERENCES service_accounts (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE service_account_keys ENABLE ROW LEVEL SECURITY;
CREATE POLICY service_account_keys_workspace ON service_account_keys
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose Down
DROP POLICY service_account_keys_workspace ON service_account_keys;
ALTER TABLE service_account_keys DISABLE ROW LEVEL SECURITY;
ALTER TABLE service_account_keys DROP CONSTRAINT service_account_keys_service_account_id_fkey,
    ADD CONSTRAINT service_account_keys_service_account_id_fkey FOREIGN KEY (service_account_id) REFERENCES service_accounts(id) ON DELETE CASCADE;
ALTER TABLE service_account_keys DROP COLUMN workspace_id;

DROP POLICY team_members_workspace ON team_members;
ALTER TABLE team_members DISABLE ROW LEVEL SECURITY;
ALTER TABLE team_members DROP CONSTRAINT team_members_team_id_fkey,
    ADD CONSTRAINT team_members_team_id_fkey FOREIGN KEY (team_id) REFERENCES teams(id) ON DELETE CASCADE;
ALTER TABLE team_members DROP COLUMN workspace_id;

DROP POLICY service_accounts_workspace ON service_accounts;
ALTER TABLE service_accounts DISABLE ROW LEVEL SECURITY;
ALTER TABLE service_accounts DROP CONSTRAINT service_accounts_workspace_id_id_key;
ALTER TABLE service_accounts DROP CONSTRAINT service_accounts_name_key,
    ADD CONSTRAINT service_accounts_name_key UNIQUE (name);
ALTER TABLE service_accounts DROP COLUMN workspace_id;

DROP POLICY teams_workspace ON teams;
ALTER TABLE teams DISABLE ROW LEVEL SECURITY;
ALTER TABLE teams DROP CONSTRAINT teams_workspace_id_id_key;
DROP INDEX teams_name_idx;
CREATE UNIQUE INDEX teams_name_idx ON teams USING btree (lower(name));
ALTER TABLE teams DROP COLUMN workspace_id;
