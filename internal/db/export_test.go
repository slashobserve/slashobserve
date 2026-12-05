package db

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func ScopedPool(d *DB) dbsqlc.DBTX {
	return scopedPool{d: d}
}

func BarePool(d *DB) *pgxpool.Pool {
	return d.pool
}
