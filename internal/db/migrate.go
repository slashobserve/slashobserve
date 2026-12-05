package db

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/pressly/goose/v3/lock"
)

const (
	migrationTable = "slashobserve_migrations"
	legacyTable    = "goose_db_version"
)

// migrationLockID differs from goose's own lock, which the migrators take inside it.
const migrationLockID int64 = 4097083627

const (
	corePrefix         = "slashobserve_"
	maxMigrationPrefix = 32
	versionTableSuffix = "migrations"
)

var (
	ErrNotUpgradable = errors.New("this database is from a release before this one and cannot be upgraded; start this release on a new database")
	ErrPrefixInUse   = errors.New("a migration set's table prefix is already used by tables that are not its own")

	migrationPrefixPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*_$`)
)

type MigrationSet struct {
	Prefix string
	Files  fs.FS
}

func (s MigrationSet) versionTable() string { return s.Prefix + versionTableSuffix }

type SetMigrationError struct {
	Prefix string
	Err    error
}

func (e *SetMigrationError) Error() string {
	return fmt.Sprintf("apply the migrations of the set %q: %v", e.Prefix, e.Err)
}

func (e *SetMigrationError) Unwrap() error { return e.Err }

func ValidateMigrationSets(sets []MigrationSet) error {
	var errs []error
	for i, s := range sets {
		switch {
		case s.Prefix == "":
			errs = append(errs, fmt.Errorf("migration set %d has no table prefix", i))
		case len(s.Prefix) > maxMigrationPrefix || !migrationPrefixPattern.MatchString(s.Prefix):
			errs = append(errs, fmt.Errorf("migration set prefix %q must be lower case letters, digits and underscores, start with a letter, end with an underscore and be at most %d characters", s.Prefix, maxMigrationPrefix))
		case strings.HasPrefix(s.Prefix, corePrefix):
			errs = append(errs, fmt.Errorf("migration set prefix %q is inside the core's %q", s.Prefix, corePrefix))
		}
		if s.Files == nil {
			errs = append(errs, fmt.Errorf("migration set %q has no files", s.Prefix))
		}
		for _, earlier := range sets[:i] {
			if s.Prefix != "" && earlier.Prefix != "" && (strings.HasPrefix(s.Prefix, earlier.Prefix) || strings.HasPrefix(earlier.Prefix, s.Prefix)) {
				errs = append(errs, fmt.Errorf("migration set prefix %q overlaps %q", s.Prefix, earlier.Prefix))
			}
		}
	}
	return errors.Join(errs...)
}

func (d *DB) refuseTakenPrefix(ctx context.Context, s MigrationSet) error {
	started, err := d.tableExists(ctx, s.versionTable())
	if err != nil || started {
		return err
	}
	var taken bool
	err = d.sqlDB.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM pg_tables WHERE schemaname = 'public' AND left(tablename, length($1::text)) = $1::text)", s.Prefix).Scan(&taken)
	if err != nil {
		return err
	}
	if taken {
		return fmt.Errorf("%w: %q", ErrPrefixInUse, s.Prefix)
	}
	return nil
}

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
