-- +goose NO TRANSACTION
-- +goose Up
DROP INDEX CONCURRENTLY IF EXISTS messages_anchor_finding_idx;
CREATE INDEX CONCURRENTLY messages_anchor_finding_idx ON messages USING btree ((refs #>> '{anchor,finding_id}')) WHERE refs #>> '{anchor,finding_id}' IS NOT NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS messages_anchor_finding_idx;
