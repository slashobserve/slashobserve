package db

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func (d *DB) Pool() *pgxpool.Pool {
	return d.pool
}

func BridgeTo(ctx context.Context, d *DB, version int64) error {
	bridge, err := newBridge(d.sqlDB, d.logger)
	if err != nil {
		return err
	}
	_, err = bridge.UpTo(ctx, version)
	return err
}
