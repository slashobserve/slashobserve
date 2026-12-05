package db_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/logtest"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

func migrationVersions(t *testing.T) []int64 {
	t.Helper()
	entries, err := fs.Glob(os.DirFS("migrations"), "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	var versions []int64
	for _, name := range entries {
		v, err := strconv.ParseInt(strings.SplitN(name, "_", 2)[0], 10, 64)
		if err != nil {
			t.Fatalf("migration %s has no numeric prefix", name)
		}
		versions = append(versions, v)
	}
	return versions
}

func open(t *testing.T, cfg db.Config) *db.DB {
	t.Helper()
	d, err := db.Open(t.Context(), cfg, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(d.Close)
	return d
}

func TestMigrationsApplyFromAnEmptyDatabaseInOrderAndOnlyOnce(t *testing.T) {
	t.Parallel()
	empty := dbtest.NewUnmigrated(t)
	logger, logs := logtest.New()
	d, err := db.Open(t.Context(), db.Config{URL: empty.URL()}, logger)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if err := d.CheckMigrations(t.Context()); !errors.Is(err, db.ErrMigrationsPending) {
		t.Fatalf("CheckMigrations on an empty database = %v, want ErrMigrationsPending", err)
	}

	var wg sync.WaitGroup
	applied := make([][]db.AppliedMigration, 2)
	errs := make([]error, 2)
	for i := range 2 {
		wg.Go(func() {
			other, err := db.Open(t.Context(), db.Config{URL: empty.URL()}, logger)
			if err != nil {
				errs[i] = err
				return
			}
			defer other.Close()
			applied[i], errs[i] = other.Migrate(t.Context())
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	var versions []int64
	for _, a := range slices.Concat(applied...) {
		versions = append(versions, a.Version)
	}
	if want := migrationVersions(t); !slices.Equal(versions, want) {
		t.Fatalf("two concurrent migrators applied %v, want each of %v once in order", versions, want)
	}
	if got := len(logs.Records(t)); got != len(versions) {
		t.Errorf("logged %d records, want one per applied migration (%d)", got, len(versions))
	}

	again, err := d.Migrate(t.Context())
	if err != nil || len(again) != 0 {
		t.Fatalf("a second Migrate applied %v, %v; want nothing", again, err)
	}
	if err := d.CheckMigrations(t.Context()); err != nil {
		t.Fatalf("CheckMigrations after Migrate = %v", err)
	}
	fresh := open(t, db.Config{URL: empty.URL()})
	if err := fresh.CheckMigrations(t.Context()); err != nil {
		t.Fatalf("CheckMigrations of a migrated database from a new handle = %v", err)
	}
}

func TestADatabaseFromAnOlderReleaseIsRefusedBeforeAnythingApplies(t *testing.T) {
	t.Parallel()
	legacy := dbtest.NewUnmigrated(t)
	legacy.Exec(t, `CREATE TABLE goose_db_version (id serial, version_id bigint)`)
	d := open(t, db.Config{URL: legacy.URL()})
	if _, err := d.Migrate(t.Context()); !errors.Is(err, db.ErrNotUpgradable) {
		t.Fatalf("Migrate = %v, want ErrNotUpgradable", err)
	}
	var tables int
	if err := legacy.SQLDB(t).QueryRowContext(t.Context(), `SELECT count(*) FROM pg_tables WHERE tablename = 'users'`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("users tables = %d, %v; want none", tables, err)
	}

	started := dbtest.New(t)
	started.Exec(t, `CREATE TABLE goose_db_version (id serial, version_id bigint)`)
	if _, err := open(t, db.Config{URL: started.URL()}).Migrate(t.Context()); err != nil {
		t.Fatalf("a database whose own history started is not an older release: %v", err)
	}
}

func TestAFailedMigrationNamesItsVersion(t *testing.T) {
	t.Parallel()
	broken := dbtest.NewUnmigrated(t)
	broken.Exec(t, `CREATE TABLE users (id int)`)
	_, err := open(t, db.Config{URL: broken.URL()}).Migrate(t.Context())
	if v, ok := db.FailedMigrationVersion(err); !ok || v != 1 {
		t.Fatalf("FailedMigrationVersion(%v) = %d, %v; want 1", err, v, ok)
	}
	if _, ok := db.FailedMigrationVersion(errors.New("other")); ok {
		t.Fatal("an unrelated error names a migration")
	}
}

func TestTheGeneratedQueriesMatchTheMigrationsAndQueries(t *testing.T) {
	if testing.Short() {
		t.Skip("runs sqlc")
	}
	t.Parallel()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "go", "tool", "-modfile=tools/sqlc/go.mod", "sqlc", "diff")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("internal/db/dbsqlc differs from what make generate writes: %v\n%s", err, out)
	}
}

func TestOpenRefusesBadURLs(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	other := dbtest.New(t)
	cases := []struct {
		name string
		cfg  db.Config
		want error
	}{
		{"unparsable", db.Config{URL: "postgres://%zz"}, nil},
		{"unreachable", db.Config{URL: "postgres://nobody@127.0.0.1:1/x?connect_timeout=1"}, nil},
		{"unparsable direct", db.Config{URL: d.URL(), DirectURL: "postgres://%zz"}, db.ErrDirectURL},
		{"unreachable direct", db.Config{URL: d.URL(), DirectURL: "postgres://nobody@127.0.0.1:1/x?connect_timeout=1"}, db.ErrDirectURL},
		{"direct to another database", db.Config{URL: d.URL(), DirectURL: other.URL()}, db.ErrDirectURLMismatch},
	}
	for _, c := range cases {
		got, err := db.Open(t.Context(), c.cfg, slog.New(slog.DiscardHandler))
		if err == nil {
			got.Close()
			t.Errorf("%s: Open succeeded", c.name)
			continue
		}
		if c.want != nil && !errors.Is(err, c.want) {
			t.Errorf("%s: Open = %v, want %v", c.name, err, c.want)
		}
	}

	same := open(t, db.Config{URL: d.URL(), DirectURL: d.URL()})
	if err := same.Ping(t.Context()); err != nil {
		t.Fatalf("a direct URL to the same database: %v", err)
	}
}

func TestThePoolHasAFloorThatAnExplicitMaximumOverrides(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	cases := []struct {
		url   string
		floor int
		want  int32
	}{
		{d.URL(), 0, 16},
		{d.URL(), 40, 40},
		{d.URL(), -5, 16},
		{d.URL() + "&pool_max_conns=3", 40, 3},
	}
	for _, c := range cases {
		if got := open(t, db.Config{URL: c.url, MaxConnsFloor: c.floor}).Stat().MaxConns(); got != c.want {
			t.Errorf("%s floor %d: MaxConns = %d, want %d", c.url, c.floor, got, c.want)
		}
	}
}

func countFolders(t *testing.T, d *dbtest.Database) int {
	t.Helper()
	var n int
	if err := d.SQLDB(t).QueryRowContext(t.Context(), `SELECT count(*) FROM folders WHERE title LIKE 'tx-%'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func insertSetting(ctx context.Context, q *dbsqlc.Queries, name string) error {
	_, err := q.CreateFolder(ctx, dbsqlc.CreateFolderParams{Title: name})
	return err
}

func TestInTxCommitsOnSuccessAndRollsBackOnErrorOrPanic(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	ctx := t.Context()
	if err := d.InTx(ctx, func(q *dbsqlc.Queries) error { return insertSetting(ctx, q, "tx-1") }); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	if err := d.InTx(ctx, func(q *dbsqlc.Queries) error {
		if err := insertSetting(ctx, q, "tx-2"); err != nil {
			return err
		}
		return boom
	}); !errors.Is(err, boom) {
		t.Fatalf("InTx = %v, want boom", err)
	}
	func() {
		defer func() {
			if recover() != "panic" {
				t.Error("InTx swallowed the panic")
			}
		}()
		_ = d.InTx(ctx, func(q *dbsqlc.Queries) error {
			_ = insertSetting(ctx, q, "tx-3")
			panic("panic")
		})
	}()
	if n := countFolders(t, d); n != 1 {
		t.Fatalf("%d rows survived, want only the committed one", n)
	}
}

func TestAFailedSavepointRollsBackAloneAndLeavesTheTransactionUsable(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	ctx := t.Context()
	err := d.InTxWithSavepoints(ctx, func(q *dbsqlc.Queries, savepoint db.Savepoint) error {
		if err := savepoint(func(sq *dbsqlc.Queries) error { return insertSetting(ctx, sq, "tx-kept") }); err != nil {
			return err
		}
		if err := savepoint(func(sq *dbsqlc.Queries) error {
			if err := insertSetting(ctx, sq, "tx-dropped"); err != nil {
				return err
			}
			return insertSetting(ctx, sq, "tx-kept")
		}); db.ViolatedUnique(err) == "" {
			return fmt.Errorf("savepoint = %w, want a unique violation", err)
		}
		func() {
			defer func() { _ = recover() }()
			_ = savepoint(func(sq *dbsqlc.Queries) error {
				_ = insertSetting(ctx, sq, "tx-panicked")
				panic("savepoint panic")
			})
		}()
		return insertSetting(ctx, q, "tx-after")
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := countFolders(t, d); n != 2 {
		t.Fatalf("%d rows committed, want the kept one and the one after the failed savepoint", n)
	}
}

func TestReadWithinIsReadOnlyAndTimeBounded(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	err := d.ReadWithin(t.Context(), time.Minute, func(r db.Rows) error {
		rows, err := r.Query(t.Context(), `INSERT INTO teams (name, created_by_name) VALUES ('read', 'Ada')`)
		if err == nil {
			rows.Close()
			err = rows.Err()
		}
		return err
	})
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "25006" {
		t.Fatalf("a write inside ReadWithin = %v, want read_only_sql_transaction", err)
	}
	err = d.ReadWithin(t.Context(), 50*time.Millisecond, func(r db.Rows) error {
		rows, err := r.Query(t.Context(), `SELECT pg_sleep(5)`)
		if err == nil {
			rows.Close()
			err = rows.Err()
		}
		return err
	})
	if !errors.As(err, &pgErr) || pgErr.Code != "57014" {
		t.Fatalf("a slow read = %v, want query_canceled", err)
	}
}

func TestListenDeliversNotificationsUntilTheContextEnds(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	ctx, cancel := context.WithCancel(t.Context())
	listening := make(chan struct{})
	payloads := make(chan string, 2)
	done := make(chan error, 1)
	go func() {
		done <- d.Listen(ctx, "test channel", func() { close(listening) }, func(p string) { payloads <- p })
	}()
	<-listening
	for _, p := range []string{"one", "two"} {
		d.Exec(t, `SELECT pg_notify('test channel', $1)`, p)
	}
	for _, want := range []string{"one", "two"} {
		if got := <-payloads; got != want {
			t.Fatalf("payload %q, want %q", got, want)
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Listen = %v, want context.Canceled", err)
	}
}

func TestSessionLocksSerializeHoldersOfTheSameName(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	held := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- d.WithSessionLock(t.Context(), "boot", func(context.Context) error {
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	if err := d.WithSessionLock(t.Context(), "other", func(context.Context) error { return nil }); err != nil {
		t.Fatalf("a different name waited: %v", err)
	}
	short, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	ran := false
	if err := d.WithSessionLock(short, "boot", func(context.Context) error { ran = true; return nil }); !errors.Is(err, context.DeadlineExceeded) || ran {
		t.Fatalf("a second holder ran=%v err=%v while the first held the lock", ran, err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := d.WithSessionLock(t.Context(), "boot", func(context.Context) error { return nil }); err != nil {
		t.Fatalf("the lock was not released with its connection: %v", err)
	}
}

func TestExecOutsideTransactionRunsStatementsATransactionRefuses(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	if err := d.ExecOutsideTransaction(t.Context(), `CREATE INDEX CONCURRENTLY teams_created_by ON teams (created_by_name)`); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresErrorsAreClassifiedByCode(t *testing.T) {
	t.Parallel()
	fk := fmt.Errorf("wrap: %w", &pgconn.PgError{Code: "23503", ConstraintName: "fk"})
	unique := &pgconn.PgError{Code: "23505", ConstraintName: "uq"}
	if !db.IsForeignKeyViolation(fk) || db.ViolatedForeignKey(fk) != "fk" || db.ViolatedUnique(fk) != "" {
		t.Error("a wrapped foreign key violation is misread")
	}
	if db.IsForeignKeyViolation(unique) || db.ViolatedForeignKey(unique) != "" || db.ViolatedUnique(unique) != "uq" {
		t.Error("a unique violation is misread")
	}
	if db.IsForeignKeyViolation(pgx.ErrNoRows) || db.ViolatedUnique(pgx.ErrNoRows) != "" {
		t.Error("a non-Postgres error is read as a violation")
	}
}

func TestParseUUIDAcceptsOnlyTheCanonicalForm(t *testing.T) {
	t.Parallel()
	cases := map[string]bool{
		"0190a0a0-0000-7000-8000-00000000000A": true,
		"0190a0a0-0000-7000-8000-00000000000a": true,
		"0190a0a000007000800000000000000a":     false,
		"0190a0a0x0000-7000-8000-00000000000a": false,
		"0190a0a0-0000-7000-8000-00000000000g": false,
		"0190a0a0-0000-7000-8000-00000000000":  false,
		"{190a0a0-0000-7000-8000-00000000000a": false,
	}
	for s, ok := range cases {
		id, err := db.ParseUUID(s)
		if (err == nil) != ok || ok && !id.Valid {
			t.Errorf("ParseUUID(%q) = %v, %v; want ok=%v", s, id, err, ok)
		}
	}
}

func TestMigrationSetPrefixesThatCouldCollideAreRefusedByName(t *testing.T) {
	t.Parallel()
	files := fstest.MapFS{}
	set := func(prefix string) db.MigrationSet { return db.MigrationSet{Prefix: prefix, Files: files} }
	for _, tc := range []struct {
		name string
		sets []db.MigrationSet
		want string
	}{
		{"none", nil, ""},
		{"one well formed", []db.MigrationSet{set("ee_")}, ""},
		{"two apart", []db.MigrationSet{set("ee_"), set("other_")}, ""},
		{"no prefix", []db.MigrationSet{set("")}, "has no table prefix"},
		{"no trailing underscore", []db.MigrationSet{set("ee")}, "must be lower case"},
		{"upper case", []db.MigrationSet{set("EE_")}, "must be lower case"},
		{"a leading digit", []db.MigrationSet{set("1ee_")}, "must be lower case"},
		{"too long", []db.MigrationSet{set(strings.Repeat("a", 40) + "_")}, "must be lower case"},
		{"core's own", []db.MigrationSet{set("slashobserve_")}, `inside the core's "slashobserve_"`},
		{"inside core's", []db.MigrationSet{set("slashobserve_ee_")}, "inside the core's"},
		{"the same twice", []db.MigrationSet{set("ee_"), set("ee_")}, `"ee_" overlaps "ee_"`},
		{"nested", []db.MigrationSet{set("ee_"), set("ee_audit_")}, `"ee_audit_" overlaps "ee_"`},
		{"nested the other way", []db.MigrationSet{set("ee_audit_"), set("ee_")}, `"ee_" overlaps "ee_audit_"`},
		{"no files", []db.MigrationSet{{Prefix: "ee_"}}, `"ee_" has no files`},
	} {
		err := db.ValidateMigrationSets(tc.sets)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestASetWhosePrefixCoreTablesAlreadyUseIsRefusedBeforeItRuns(t *testing.T) {
	t.Parallel()
	empty := dbtest.NewUnmigrated(t)
	files := fstest.MapFS{"00001_notes.sql": {Data: []byte("-- +goose Up\nCREATE TABLE agent_notes (id int);\n")}}
	d := open(t, db.Config{URL: empty.URL(), MigrationSets: []db.MigrationSet{{Prefix: "agent_", Files: files}}})
	_, err := d.Migrate(t.Context())
	if !errors.Is(err, db.ErrPrefixInUse) {
		t.Fatalf("Migrate = %v, want ErrPrefixInUse", err)
	}
	if set, ok := db.FailedMigrationSet(err); !ok || set != "agent_" {
		t.Errorf("FailedMigrationSet = %q, %v", set, ok)
	}
	var tables int
	if err := empty.SQLDB(t).QueryRowContext(t.Context(), `SELECT count(*) FROM pg_tables WHERE tablename IN ('agent_notes', 'agent_migrations')`).Scan(&tables); err != nil || tables != 0 {
		t.Fatalf("the refused set left %d tables, %v", tables, err)
	}
}
