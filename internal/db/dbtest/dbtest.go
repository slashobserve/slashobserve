package dbtest

import (
	"context"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/tctest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const (
	image        = "postgres:18.6-alpine3.23@sha256:885cf05d376c7cf27afef02073e6bdac3841252537f16e244fd1c1e6a7c99fb1"
	adminDB      = "postgres"
	templateDB   = "slashobserve_template"
	setupTimeout = 2 * time.Minute
)

var (
	baseURL string
	skipped bool
	counter atomic.Int64

	onDemand     bool
	onDemandOnce sync.Once
	stopOnDemand func()
	onDemandErr  error
)

// Main starts one Postgres container for the test binary and migrates a template database that every
// New call copies; use it as `os.Exit(dbtest.Main(m))` in TestMain. Under -short nothing starts and New skips.
func Main(m *testing.M) int {
	flag.Parse()
	if testing.Short() {
		skipped = true
		return m.Run()
	}
	stop, err := startContainer()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer stop()
	return m.Run()
}

// MainOnDemand is Main for a package whose tests mostly need no database: the container starts when the first
// test asks for a database and is removed when the binary ends, so the other tests run without Docker.
func MainOnDemand(m *testing.M) int {
	flag.Parse()
	if testing.Short() {
		skipped = true
		return m.Run()
	}
	onDemand = true
	defer func() {
		if stopOnDemand != nil {
			stopOnDemand()
		}
	}()
	return m.Run()
}

func ensureStarted(t testing.TB) {
	t.Helper()
	onDemandOnce.Do(func() { stopOnDemand, onDemandErr = startContainer() })
	if onDemandErr != nil {
		t.Fatal(onDemandErr)
	}
}

func startContainer() (func(), error) {
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	container, err := tctest.Retry(ctx, func() (*tcpostgres.PostgresContainer, error) {
		return tcpostgres.Run(ctx, image,
			tcpostgres.WithDatabase(adminDB),
			tcpostgres.WithUsername("slashobserve"),
			tcpostgres.WithPassword("slashobserve"),
			tcpostgres.BasicWaitStrategies(),
		)
	})
	stop := func() { _ = testcontainers.TerminateContainer(container) }
	if err != nil {
		stop()
		return nil, fmt.Errorf("start postgres: %w", err)
	}
	if baseURL, err = container.ConnectionString(ctx, "sslmode=disable"); err != nil {
		stop()
		return nil, fmt.Errorf("postgres connection string: %w", err)
	}
	if err = migrateTemplate(ctx); err != nil {
		stop()
		return nil, fmt.Errorf("migrate the template database: %w", err)
	}
	return stop, nil
}

func migrateTemplate(ctx context.Context) error {
	if err := adminExec(ctx, "CREATE DATABASE "+templateDB); err != nil {
		return err
	}
	d, err := db.Open(ctx, db.Config{URL: urlFor(templateDB)}, quietLogger())
	if err != nil {
		return err
	}
	defer d.Close()
	_, err = d.Migrate(ctx)
	return err
}

type Database struct {
	*db.DB
	name  string
	login string
}

func New(t testing.TB) *Database {
	t.Helper()
	return NewWithLogger(t, quietLogger())
}

func NewWithLogger(t testing.TB, logger *slog.Logger) *Database {
	t.Helper()
	return create(t, logger, " TEMPLATE "+templateDB)
}

type Template struct {
	prepare func(ctx context.Context, d *db.DB) error
	once    sync.Once
	name    string
	err     error
}

func NewTemplate(prepare func(ctx context.Context, d *db.DB) error) *Template {
	return &Template{prepare: prepare}
}

func (tpl *Template) New(t testing.TB) *Database {
	t.Helper()
	if skipped {
		t.Skip("Postgres tests are skipped with -short")
	}
	if onDemand {
		ensureStarted(t)
	}
	tpl.once.Do(func() { tpl.name, tpl.err = buildTemplate(tpl.prepare) })
	if tpl.err != nil {
		t.Fatalf("prepare the template database: %v", tpl.err)
	}
	return create(t, quietLogger(), " TEMPLATE "+tpl.name)
}

func (d *Database) UngrantedRelations(t testing.TB) []string {
	t.Helper()
	names, err := d.DB.UngrantedRelations(t.Context(), d.AppRole())
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func buildTemplate(prepare func(ctx context.Context, d *db.DB) error) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), setupTimeout)
	defer cancel()
	name := fmt.Sprintf("template_%d", counter.Add(1))
	if err := adminExec(ctx, "CREATE DATABASE "+name); err != nil {
		return "", err
	}
	d, err := db.Open(ctx, db.Config{URL: urlFor(name), TestWorkspace: workspace.Default()}, quietLogger())
	if err != nil {
		return "", err
	}
	defer d.Close()
	return name, prepare(ctx, d)
}

func NewUnmigrated(t testing.TB) *Database {
	t.Helper()
	return create(t, quietLogger(), "")
}

func NewAtVersion(t testing.TB, version int64) *Database {
	t.Helper()
	d := NewUnmigrated(t)
	if err := d.MigrateTo(t.Context(), version); err != nil {
		t.Fatalf("migrate to version %d: %v", version, err)
	}
	return d
}

func create(t testing.TB, logger *slog.Logger, options string) *Database {
	t.Helper()
	d := createAs(t, logger, "", options)
	if options != "" {
		if err := d.EnsureAppRole(t.Context()); err != nil {
			t.Fatalf("ensure the app role: %v", err)
		}
	}
	return d
}

func createAs(t testing.TB, logger *slog.Logger, login, options string) *Database {
	t.Helper()
	if skipped {
		t.Skip("Postgres tests are skipped with -short")
	}
	if onDemand {
		ensureStarted(t)
	}
	ctx := context.Background()
	name := fmt.Sprintf("test_%d", counter.Add(1))
	if err := adminExec(ctx, "CREATE DATABASE "+name+options); err != nil {
		t.Fatalf("create database: %v", err)
	}
	database := &Database{name: name, login: login}
	d, err := db.Open(ctx, db.Config{URL: database.URL(), TestWorkspace: workspace.Default()}, logger)
	if err != nil {
		t.Fatalf("open database: %v", err)
	}
	t.Cleanup(func() {
		d.Close()
		if err := adminExec(context.Background(), "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop database: %v", err)
		}
		if err := adminExec(ctx, "DROP ROLE IF EXISTS "+database.AppRole()); err != nil {
			t.Errorf("drop app role: %v", err)
		}
	})
	database.DB = d
	return database
}

func (d *Database) AppRole() string {
	return db.AppRole(d.name)
}

type LoginRights int

const (
	AdminGrantsTheAppRole LoginRights = iota
	LoginCreatesRoles
	NoAppRole
)

var (
	loginsMu sync.Mutex
	logins   = map[string]bool{}
)

// A login belongs to the whole Postgres container, so a login that creates roles and one that does not need different names.
func NewOwnedByLogin(t testing.TB, logger *slog.Logger, login string, rights LoginRights) *Database {
	t.Helper()
	if skipped {
		t.Skip("Postgres tests are skipped with -short")
	}
	if onDemand {
		ensureStarted(t)
	}
	if err := createLogin(t.Context(), login, rights == LoginCreatesRoles); err != nil {
		t.Fatalf("create login %s: %v", login, err)
	}
	d := createAs(t, logger, login, " OWNER "+pgx.Identifier{login}.Sanitize())
	if rights == AdminGrantsTheAppRole {
		if err := adminExec(t.Context(), "CREATE ROLE "+d.AppRole()+" NOLOGIN"); err != nil {
			t.Fatalf("create the app role: %v", err)
		}
		if err := adminExec(t.Context(), "GRANT "+d.AppRole()+" TO "+pgx.Identifier{login}.Sanitize()); err != nil {
			t.Fatalf("grant the app role: %v", err)
		}
	}
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatalf("migrate as %s: %v", login, err)
	}
	return d
}

func createLogin(ctx context.Context, login string, createsRoles bool) error {
	loginsMu.Lock()
	defer loginsMu.Unlock()
	if was, ok := logins[login]; ok {
		if was != createsRoles {
			return fmt.Errorf("login %s was created with createsRoles=%v", login, was)
		}
		return nil
	}
	attributes := " NOCREATEROLE"
	if createsRoles {
		attributes = " CREATEROLE"
	}
	if err := adminExec(ctx, "CREATE ROLE "+pgx.Identifier{login}.Sanitize()+" LOGIN NOSUPERUSER"+attributes+" PASSWORD '"+login+"'"); err != nil {
		return err
	}
	logins[login] = createsRoles
	return nil
}

func (d *Database) URL() string {
	u, err := url.Parse(urlFor(d.name))
	if err != nil {
		panic(err)
	}
	if d.login != "" {
		u.User = url.UserPassword(d.login, d.login)
	}
	return u.String()
}

func (d *Database) Exec(t testing.TB, sql string, args ...any) {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), urlFor(d.name))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	if _, err := conn.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

func RequireMirrorAgrees(t testing.TB, d *Database) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	conn, err := pgx.Connect(ctx, urlFor(d.name))
	if err != nil {
		t.Errorf("connect to check the thread mirror: %v", err)
		return
	}
	defer func() { _ = conn.Close(ctx) }()
	rows, err := conn.Query(ctx, `SELECT p FROM conversation_mirror_problems() p ORDER BY p`)
	if err != nil {
		t.Errorf("check the thread mirror: %v", err)
		return
	}
	problems, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Errorf("read the thread mirror problems: %v", err)
		return
	}
	for _, p := range problems {
		t.Errorf("thread mirror disagrees: %s", p)
	}
	rows, err = conn.Query(ctx, chatMirrorProblems)
	if err != nil {
		t.Errorf("check the chat mirror: %v", err)
		return
	}
	problems, err = pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Errorf("read the chat mirror problems: %v", err)
		return
	}
	for _, p := range problems {
		t.Errorf("chat mirror disagrees: %s", p)
	}
}

const chatMirrorProblems = `
SELECT format('chat %s: %s', c.id, CASE
    WHEN x.id IS NULL THEN 'no chat_rows row'
    WHEN x.owner_kind <> c.owner_kind OR x.owner_id IS DISTINCT FROM c.owner_id THEN 'owner'
    WHEN x.title IS DISTINCT FROM c.title THEN 'title'
    WHEN x.dashboard_id IS DISTINCT FROM c.dashboard_id THEN 'dashboard'
    WHEN x.observation_id IS DISTINCT FROM c.observation_id THEN 'observation'
    WHEN x.scope IS DISTINCT FROM c.scope THEN 'scope'
    WHEN x.last_turn_at < c.last_turn_at THEN 'last turn'
    WHEN c.owner_kind <> 'user' AND (x.archived_at IS NULL) <> (c.archived_at IS NULL) THEN 'archived'
    END)
FROM chats c
LEFT JOIN chat_rows x ON x.workspace_id = c.workspace_id AND x.id = c.id
WHERE (x.id IS NULL AND (c.owner_kind = 'user' OR EXISTS (SELECT 1 FROM service_accounts s WHERE s.workspace_id = c.workspace_id AND s.id = c.owner_id)))
   OR (x.id IS NOT NULL AND (x.owner_kind <> c.owner_kind OR x.owner_id IS DISTINCT FROM c.owner_id OR x.title IS DISTINCT FROM c.title
     OR x.dashboard_id IS DISTINCT FROM c.dashboard_id OR x.observation_id IS DISTINCT FROM c.observation_id OR x.scope IS DISTINCT FROM c.scope
     OR x.last_turn_at < c.last_turn_at OR (c.owner_kind <> 'user' AND (x.archived_at IS NULL) <> (c.archived_at IS NULL))))
UNION ALL
SELECT format('chat_rows %s: no chats row', x.id)
FROM chat_rows x
WHERE NOT EXISTS (SELECT 1 FROM chats c WHERE c.workspace_id = x.workspace_id AND c.id = x.id)
ORDER BY 1`

func (d *Database) SQLDB(t testing.TB) *sql.DB {
	t.Helper()
	cfg, err := pgx.ParseConfig(urlFor(d.name))
	if err != nil {
		t.Fatalf("parse database url: %v", err)
	}
	sqlDB := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = sqlDB.Close() })
	return sqlDB
}

func adminExec(ctx context.Context, sql string) error {
	conn, err := pgx.Connect(ctx, urlFor(adminDB))
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, sql)
	return err
}

func urlFor(database string) string {
	u, err := url.Parse(baseURL)
	if err != nil {
		panic(err)
	}
	u.Path = "/" + database
	return u.String()
}

func quietLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

type AuditEvent struct {
	Action     string
	Outcome    string
	Reason     string
	ActorKind  string
	ActorID    string
	Initiator  string
	Origin     string
	TargetKind string
	TargetID   string
	Data       map[string]any
}

func (d *Database) AuditEvents(t testing.TB, action string) []AuditEvent {
	t.Helper()
	rows, err := d.SQLDB(t).QueryContext(context.Background(), `
		SELECT action, outcome, coalesce(reason, ''), actor_kind, coalesce(actor_id::text, ''), initiator, origin,
		       coalesce(target_kind, ''), coalesce(target_id, ''),
		       data::text
		FROM audit_events WHERE action = $1 ORDER BY occurred_at, seq`, action)
	if err != nil {
		t.Fatalf("read audit events: %v", err)
	}
	defer func() { _ = rows.Close() }()
	var out []AuditEvent
	for rows.Next() {
		var e AuditEvent
		var data string
		if err := rows.Scan(&e.Action, &e.Outcome, &e.Reason, &e.ActorKind, &e.ActorID, &e.Initiator, &e.Origin, &e.TargetKind, &e.TargetID, &data); err != nil {
			t.Fatalf("scan audit event: %v", err)
		}
		if err := json.Unmarshal([]byte(data), &e.Data); err != nil {
			t.Fatalf("decode audit event data: %v", err)
		}
		if len(e.Data) == 0 {
			e.Data = nil
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read audit events: %v", err)
	}
	return out
}
