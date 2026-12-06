package db

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const workspaceTables = `SELECT c.relname::text FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid
WHERE c.relnamespace = 'public'::regnamespace AND c.relkind IN ('r', 'p') AND NOT c.relispartition
  AND a.attname = 'workspace_id' AND a.attnum > 0 AND NOT a.attisdropped
ORDER BY c.relname`

func (d *DB) WorkspaceTables(ctx context.Context) ([]string, error) {
	rows, err := d.direct.Query(ctx, workspaceTables)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

// The outer workspace_id filter stays because ctid repeats across the partitions of a partitioned table.
func (d *DB) DeleteWorkspaceRows(ctx context.Context, table string, w uuid.UUID, limit int) (int64, error) {
	t := pgx.Identifier{table}.Sanitize()
	tag, err := d.direct.Exec(ctx, "DELETE FROM "+t+" WHERE workspace_id = $1 AND ctid = ANY(ARRAY(SELECT ctid FROM "+t+" WHERE workspace_id = $1 LIMIT $2))", w, limit)
	return tag.RowsAffected(), err
}
