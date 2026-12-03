-- +goose Up
ALTER TABLE proposal_revisions
    ADD COLUMN checked_panels integer,
    ADD COLUMN panels_with_data integer,
    ADD CONSTRAINT proposal_revisions_query_check_check CHECK ((
        (checked_panels IS NULL AND panels_with_data IS NULL)
        OR (checked_panels >= 0 AND panels_with_data >= 0 AND panels_with_data <= checked_panels)
    ));

-- +goose Down
ALTER TABLE proposal_revisions
    DROP CONSTRAINT proposal_revisions_query_check_check,
    DROP COLUMN panels_with_data,
    DROP COLUMN checked_panels;
