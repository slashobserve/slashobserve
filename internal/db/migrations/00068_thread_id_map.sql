-- +goose Up
CREATE TABLE thread_id_map (
    workspace_id uuid DEFAULT current_setting('slashobserve.workspace_id')::uuid NOT NULL REFERENCES workspaces(id),
    thread_id uuid NOT NULL PRIMARY KEY,
    conversation_id uuid NOT NULL,
    message_id uuid,
    CONSTRAINT thread_id_map_conversation_id_fkey FOREIGN KEY (workspace_id, conversation_id) REFERENCES conversations (workspace_id, id) ON DELETE CASCADE,
    CONSTRAINT thread_id_map_message_id_fkey FOREIGN KEY (workspace_id, message_id) REFERENCES messages (workspace_id, id) ON DELETE CASCADE
);
CREATE INDEX thread_id_map_conversation_idx ON thread_id_map USING btree (conversation_id);
CREATE INDEX thread_id_map_message_idx ON thread_id_map USING btree (message_id) WHERE message_id IS NOT NULL;
ALTER TABLE thread_id_map ENABLE ROW LEVEL SECURITY;
CREATE POLICY thread_id_map_workspace ON thread_id_map
    USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)
    WITH CHECK (workspace_id = current_setting('slashobserve.workspace_id')::uuid);

-- +goose Down
DROP TABLE thread_id_map;
