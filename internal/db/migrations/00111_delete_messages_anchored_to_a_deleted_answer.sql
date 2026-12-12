-- +goose Up
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_answer_messages() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  DELETE FROM messages m WHERE m.workspace_id = OLD.workspace_id AND m.refs #>> '{anchor,finding_id}' = OLD.body ->> 'finding_id';
  RETURN OLD;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER run_outputs_delete_answer_messages AFTER DELETE ON run_outputs FOR EACH ROW WHEN (OLD.kind = 'answer') EXECUTE FUNCTION delete_answer_messages();

DELETE FROM messages m
WHERE m.refs #>> '{anchor,kind}' = 'answer' AND m.refs #>> '{anchor,finding_id}' IS NOT NULL
  AND NOT EXISTS (
    SELECT 1 FROM run_outputs o
    WHERE o.workspace_id = m.workspace_id AND o.kind = 'answer' AND (o.body ->> 'finding_id')::uuid = (m.refs #>> '{anchor,finding_id}')::uuid
  );

-- +goose Down
DROP TRIGGER run_outputs_delete_answer_messages ON run_outputs;
DROP FUNCTION delete_answer_messages();
