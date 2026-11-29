package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/pressly/goose/v3/lock"
)

const (
	migrationTable = "slashobserve_migrations"
	legacyTable    = "goose_db_version"
)

// migrationLockID differs from goose's own lock, which the migrators take inside it.
const migrationLockID int64 = 4097083627

var ErrNotUpgradable = errors.New("this database is from a release before this one and cannot be upgraded; start this release on a new database")

func (d *DB) refuseOlderRelease(ctx context.Context) error {
	older, err := d.tableExists(ctx, legacyTable)
	if err != nil {
		return err
	}
	if !older {
		return nil
	}
	started, err := d.historyStarted(ctx)
	if err != nil || started {
		return err
	}
	return ErrNotUpgradable
}

func (d *DB) historyStarted(ctx context.Context) (bool, error) {
	exists, err := d.tableExists(ctx, migrationTable)
	if err != nil || !exists {
		return false, err
	}
	var started bool
	err = d.sqlDB.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+migrationTable+" WHERE version_id > 0)").Scan(&started)
	return started, err
}

// The lock is polled with pg_try_advisory_lock from an idle session, as goose's own is: a waiter blocked inside
// pg_advisory_lock holds a snapshot, which a CREATE INDEX CONCURRENTLY of the holder would wait for forever.
func (d *DB) withMigrationLock(ctx context.Context, fn func() error) error {
	conn, err := d.sqlDB.Conn(ctx)
	if err != nil {
		return fmt.Errorf("acquire the migration lock connection: %w", err)
	}
	defer func() { _ = conn.Close() }()
	locker, err := lock.NewPostgresSessionLocker(lock.WithLockID(migrationLockID), lock.WithLockTimeout(2, 900))
	if err != nil {
		return err
	}
	if err := locker.SessionLock(ctx, conn); err != nil {
		return fmt.Errorf("take the migration lock: %w", err)
	}
	defer func() { _ = locker.SessionUnlock(context.WithoutCancel(ctx), conn) }()
	return fn()
}

func (d *DB) tableExists(ctx context.Context, name string) (bool, error) {
	var exists bool
	err := d.sqlDB.QueryRowContext(ctx, "SELECT to_regclass('public.' || $1) IS NOT NULL", name).Scan(&exists)
	return exists, err
}
