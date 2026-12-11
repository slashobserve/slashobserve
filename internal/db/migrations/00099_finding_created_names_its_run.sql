-- +goose Up
ALTER TABLE activity DROP CONSTRAINT activity_type_target_check,
    ADD CONSTRAINT activity_type_target_check CHECK (split_part(type, '.', 1) = target_kind OR (type = 'finding.created' AND target_kind = 'run')) NOT VALID;
ALTER TABLE activity VALIDATE CONSTRAINT activity_type_target_check;

-- +goose Down
ALTER TABLE activity DROP CONSTRAINT activity_type_target_check,
    ADD CONSTRAINT activity_type_target_check CHECK (split_part(type, '.', 1) = target_kind) NOT VALID;
