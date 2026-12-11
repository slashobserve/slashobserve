-- +goose Up
ALTER TABLE activity DROP CONSTRAINT activity_type_target_check,
    ADD CONSTRAINT activity_type_target_check CHECK (split_part(type, '.', 1) = target_kind OR (type = 'finding.created' AND target_kind = 'run')) NOT VALID;
ALTER TABLE activity VALIDATE CONSTRAINT activity_type_target_check;

-- +goose Down
UPDATE activity a SET target_kind = 'finding',
    target_id = coalesce((SELECT (o.body ->> 'finding_id')::uuid FROM run_outputs o WHERE o.run_id = a.target_id AND o.kind = 'answer'), a.target_id)
WHERE a.type = 'finding.created' AND a.target_kind = 'run';
UPDATE activity SET finding_id = target_id WHERE type = 'finding.created' AND observation_id IS NOT NULL AND finding_id IS NULL;
ALTER TABLE activity DROP CONSTRAINT activity_type_target_check,
    ADD CONSTRAINT activity_type_target_check CHECK (split_part(type, '.', 1) = target_kind) NOT VALID;
ALTER TABLE activity VALIDATE CONSTRAINT activity_type_target_check;
