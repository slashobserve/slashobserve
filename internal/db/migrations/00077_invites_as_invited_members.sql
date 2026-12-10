-- +goose Up
ALTER TABLE workspace_members ADD CONSTRAINT workspace_members_workspace_id_user_id_key UNIQUE (workspace_id, user_id);
ALTER TABLE workspace_members DROP CONSTRAINT workspace_members_pkey;
ALTER TABLE workspace_members DROP CONSTRAINT workspace_members_id_key;
ALTER TABLE workspace_members ADD CONSTRAINT workspace_members_pkey PRIMARY KEY (id);
ALTER TABLE workspace_members ALTER COLUMN user_id DROP NOT NULL;

CREATE TRIGGER workspace_members_personal_folder_on_accept AFTER UPDATE OF user_id ON workspace_members
    FOR EACH ROW WHEN (OLD.user_id IS NULL AND NEW.user_id IS NOT NULL) EXECUTE FUNCTION create_personal_folder();

INSERT INTO workspace_members (id, workspace_id, state, email, role, invited_by_kind, invited_by_id, invited_by_name, created_at)
SELECT id, workspace_id, 'invited', email, role, created_by_kind, created_by_id, created_by_name, created_at
FROM user_invites
ON CONFLICT DO NOTHING;

-- +goose Down
DROP TRIGGER workspace_members_personal_folder_on_accept ON workspace_members;
DELETE FROM user_invites WHERE NOT EXISTS (SELECT 1 FROM workspace_members m WHERE m.id = user_invites.id AND m.state = 'invited');
INSERT INTO user_invites (id, workspace_id, email, role, created_by_kind, created_by_id, created_by_name, created_at, updated_at)
SELECT id, workspace_id, email, role, invited_by_kind, invited_by_id, coalesce(invited_by_name, ''), created_at, created_at
FROM workspace_members
WHERE state = 'invited' AND octet_length(email) BETWEEN 3 AND 254
ON CONFLICT DO NOTHING;
DELETE FROM workspace_members WHERE state = 'invited';
ALTER TABLE workspace_members ALTER COLUMN user_id SET NOT NULL;
ALTER TABLE workspace_members DROP CONSTRAINT workspace_members_pkey;
ALTER TABLE workspace_members ADD CONSTRAINT workspace_members_id_key UNIQUE (id);
ALTER TABLE workspace_members DROP CONSTRAINT workspace_members_workspace_id_user_id_key;
ALTER TABLE workspace_members ADD CONSTRAINT workspace_members_pkey PRIMARY KEY (workspace_id, user_id);
