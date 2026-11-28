package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/database"
	"github.com/pressly/goose/v3/lock"
)

// The 0.1.x history lived in goose_db_version; the history that starts at the baseline has its own table, so a
// 0.1.x database stays recognisable however far the new numbering goes.
const (
	migrationTable = "slashobserve_migrations"
	legacyTable    = "goose_db_version"

	// v0.1.5's last migration: bridge/ holds the 0.1.x migrations after it, up to main's 00106, and 00107, which
	// drops what the baseline left out.
	firstBridgeableVersion = 91
	lastLegacyVersion      = 107
	// A database migrated by a build of the baseline before its history moved to its own table.
	maxBaselineEraVersion = 5
)

// migrationLockID differs from goose's own lock, which the migrators take inside it.
const migrationLockID int64 = 4097083627

//go:embed bridge/*.sql
var bridgeFiles embed.FS

var ErrBeforeV015 = errors.New("this database is from a release before 0.1.5; upgrade it with 0.1.5 first")

// adoptLegacyHistory moves a database whose history is still in goose_db_version onto the baseline history. It
// runs under the migration session lock, so a second server sees the result instead of repeating it.
func (d *DB) adoptLegacyHistory(ctx context.Context) error {
	legacy, err := d.tableExists(ctx, legacyTable)
	if err != nil || !legacy {
		return err
	}
	started, err := d.newHistoryStarted(ctx)
	if err != nil || started {
		return err
	}
	bridge, err := newBridge(d.sqlDB, d.logger)
	if err != nil {
		return err
	}
	version, err := bridge.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("read the 0.1.x migration version: %w", err)
	}
	switch {
	case version <= maxBaselineEraVersion:
		return d.renameBaselineEraHistory(ctx)
	case version < firstBridgeableVersion:
		return ErrBeforeV015
	case version > lastLegacyVersion:
		return fmt.Errorf("the 0.1.x migration version %d is newer than any 0.1.x release", version)
	}
	d.logger.InfoContext(ctx, "upgrading a 0.1.x database to the migration baseline", slog.Int64("from_version", version))
	results, err := bridge.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply the 0.1.x migrations after %d: %w", version, err)
	}
	for _, result := range results {
		d.logger.InfoContext(ctx, "applied 0.1.x migration",
			slog.Int64("version", result.Source.Version),
			slog.Duration("duration", result.Duration))
	}
	return d.startHistoryAtBaseline(ctx)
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

func newBridge(sqlDB *sql.DB, logger *slog.Logger) (*goose.Provider, error) {
	migrations, err := fs.Sub(bridgeFiles, "bridge")
	if err != nil {
		return nil, fmt.Errorf("load embedded 0.1.x migrations: %w", err)
	}
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, fmt.Errorf("create migration lock: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations,
		goose.WithTableName(legacyTable),
		goose.WithSessionLocker(locker),
		goose.WithDisableGlobalRegistry(true),
		goose.WithSlog(logger),
	)
	if err != nil {
		return nil, fmt.Errorf("create 0.1.x migration provider: %w", err)
	}
	return provider, nil
}

// The baseline equals the 0.1.x schema at lastLegacyVersion, so the new history records it as applied rather
// than running it; dropping the old table in the same transaction makes the switch all or nothing.
func (d *DB) startHistoryAtBaseline(ctx context.Context) error {
	store, err := database.NewStore(database.DialectPostgres, migrationTable)
	if err != nil {
		return err
	}
	return d.inSQLTx(ctx, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRowContext(ctx, "SELECT to_regclass('public.' || $1) IS NOT NULL", migrationTable).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			if err := store.CreateVersionTable(ctx, tx); err != nil {
				return err
			}
			if err := store.Insert(ctx, tx, database.InsertRequest{Version: 0}); err != nil {
				return err
			}
		}
		if err := store.Insert(ctx, tx, database.InsertRequest{Version: 1}); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "DROP TABLE "+legacyTable)
		return err
	})
}

func (d *DB) renameBaselineEraHistory(ctx context.Context) error {
	return d.inSQLTx(ctx, func(tx *sql.Tx) error {
		for _, statement := range []string{
			"DROP TABLE IF EXISTS " + migrationTable,
			"ALTER TABLE " + legacyTable + " RENAME TO " + migrationTable,
			"ALTER SEQUENCE " + legacyTable + "_id_seq RENAME TO " + migrationTable + "_id_seq",
			"ALTER INDEX " + legacyTable + "_pkey RENAME TO " + migrationTable + "_pkey",
		} {
			if _, err := tx.ExecContext(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	})
}

// Any read through the migrator creates its version table holding only version 0, so a /readyz check against a
// 0.1.x database can leave an empty one behind; only a recorded migration means the new history has started.
func (d *DB) newHistoryStarted(ctx context.Context) (bool, error) {
	exists, err := d.tableExists(ctx, migrationTable)
	if err != nil || !exists {
		return false, err
	}
	var started bool
	err = d.sqlDB.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM "+migrationTable+" WHERE version_id > 0)").Scan(&started)
	return started, err
}

func (d *DB) tableExists(ctx context.Context, name string) (bool, error) {
	var exists bool
	err := d.sqlDB.QueryRowContext(ctx, "SELECT to_regclass('public.' || $1) IS NOT NULL", name).Scan(&exists)
	return exists, err
}

func (d *DB) inSQLTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := d.sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
