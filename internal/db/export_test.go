package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func ScopedPool(d *DB) dbsqlc.DBTX {
	return scopedPool{d: d}
}

func BarePool(d *DB) *pgxpool.Pool {
	return d.pool
}

func DirectPool(d *DB) *pgxpool.Pool {
	return d.direct
}

func MigrateTo(ctx context.Context, d *DB, version int64) error {
	_, err := d.migrator.UpTo(ctx, version)
	return err
}

func MigrateDownTo(ctx context.Context, d *DB, version int64) error {
	_, err := d.migrator.DownTo(ctx, version)
	return err
}
