package workspaces

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
	"github.com/slashobserve/slashobserve/internal/logtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

type keys struct{ destroyed []workspace.Workspace }

func (k *keys) Destroy(ctx context.Context) error {
	w, _ := workspace.From(ctx)
	k.destroyed = append(k.destroyed, w)
	return nil
}

type env struct {
	t    *testing.T
	d    *dbtest.Database
	raw  *sql.DB
	keys *keys
	svc  *Service
	logs *logtest.Capture
}

var admin = auth.Principal{Kind: auth.KindUser, ID: uuid.NewString(), Name: "root", InstallAdmin: true}

func newEnv(t *testing.T) env {
	t.Helper()
	d := dbtest.New(t)
	k := &keys{}
	logger, logs := logtest.New()
	return env{t: t, d: d, raw: d.SQLDB(t), keys: k, svc: New(d.DB, k, logger), logs: logs}
}

func (e env) one(sql string, args ...any) string {
	e.t.Helper()
	var out string
	if err := e.raw.QueryRowContext(e.t.Context(), sql, args...).Scan(&out); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return out
}

func (e env) counts(w uuid.UUID) map[string]string {
	e.t.Helper()
	tables, err := e.d.WorkspaceTables(e.t.Context())
	if err != nil {
		e.t.Fatal(err)
	}
	out := map[string]string{}
	for _, table := range tables {
		out[table] = e.one(`SELECT count(*)::text FROM `+table+` WHERE workspace_id = $1`, w)
	}
	return out
}

func TestTheWorkspaceMachineIsWellFormed(t *testing.T) {
	t.Parallel()
	if err := Machine.Check(); err != nil {
		t.Fatal(err)
	}
}

func TestANewWorkspaceStartsWithWhatAFreshFirstWorkspaceHasAndItsSettings(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	fresh := e.counts(workspace.Default().ID)
	e.d.Exec(t, `INSERT INTO workspace_settings (workspace_id, key, value, source) VALUES ('00000000-0000-0000-0000-000000000001', 'run_limit', '5', 'environment'), ('00000000-0000-0000-0000-000000000001', 'theme', 'dark', 'workspace')`)
	w, err := e.svc.Create(t.Context(), admin, "payments", "  Payments  ")
	if err != nil {
		t.Fatal(err)
	}
	if got := e.one(`SELECT slug || ':' || name || ':' || state FROM workspaces WHERE id = $1`, w.ID); got != "payments:Payments:active" {
		t.Errorf("workspace = %s", got)
	}
	if got := e.one(`SELECT string_agg(key || '=' || value || ':' || source, ' ' ORDER BY key) FROM workspace_settings WHERE workspace_id = $1`, w.ID); got != "run_limit=5:environment theme=dark:workspace" {
		t.Errorf("settings = %s, want the first workspace's rows with their sources", got)
	}
	created := e.counts(w.ID)
	for table, n := range fresh {
		want := n
		if table == "workspace_settings" {
			want = e.one(`SELECT ($1::int + 2)::text`, n)
		}
		if created[table] != want {
			t.Errorf("%s holds %s rows of the new workspace, want %s as a freshly migrated first workspace has", table, created[table], want)
		}
	}
	if got := e.one(`SELECT title || ':' || general::text FROM folders WHERE workspace_id = $1`, w.ID); got != "General:true" {
		t.Errorf("folder = %s", got)
	}
	if got := e.one(`SELECT count(*)::text FROM agents WHERE workspace_id = $1 AND builtin AND owner_id IS NULL AND name = 'Observer'`, w.ID); got != "1" {
		t.Errorf("%s Observer rows in the new workspace, want 1", got)
	}
}

func TestANewWorkspaceDoesNotInheritTheFirstWorkspacesInternalKeys(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.d.Exec(t, `INSERT INTO workspace_settings (workspace_id, key, value, source) VALUES ('00000000-0000-0000-0000-000000000001', 'model_list.environment', '{"hidden": ["m"]}', 'workspace'), ('00000000-0000-0000-0000-000000000001', 'starter_import', '{"folder_id": "x"}', 'workspace'), ('00000000-0000-0000-0000-000000000001', 'theme', 'dark', 'workspace')`)
	w, err := e.svc.Create(t.Context(), admin, "payments", "Payments")
	if err != nil {
		t.Fatal(err)
	}
	if got := e.one(`SELECT string_agg(key, ' ' ORDER BY key) FROM workspace_settings WHERE workspace_id = $1`, w.ID); got != "theme" {
		t.Errorf("the new workspace holds %s, want only the setting", got)
	}
}

func TestACreatedWorkspaceIsSetUpInItsOwnWorkspaceAndASetupFailureDoesNotUndoIt(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	var seen []uuid.UUID
	e.svc.OnCreated(func(ctx context.Context) error {
		w, ok := workspace.From(ctx)
		if !ok {
			t.Error("the setup context has no workspace")
		}
		seen = append(seen, w.ID)
		return errors.New("secret detail")
	})
	w, err := e.svc.Create(t.Context(), admin, "payments", "Payments")
	if err != nil {
		t.Fatalf("a failing setup failed the creation: %v", err)
	}
	if len(seen) != 1 || seen[0] != w.ID {
		t.Errorf("setup ran for %v, want the new workspace %v", seen, w.ID)
	}
	if got := e.one(`SELECT count(*)::text FROM workspaces WHERE id = $1`, w.ID); got != "1" {
		t.Errorf("the workspace was undone: %s rows", got)
	}
	r := e.logs.Find(t, "could not set up the new workspace's starter content; the next start tries again")
	e.logs.AssertSafeFailure(t, r, "workspace_setup_failed", "secret detail")
}

func TestCreatingRefusesABadSlugABadNameAndATakenSlug(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, c := range []struct {
		slug, name string
		want       error
	}{
		{"Pay", "Payments", ErrInvalidSlug},
		{"pay--ments", "Payments", ErrInvalidSlug},
		{"payments", " ", ErrInvalidName},
		{"payments", "a\nb", ErrInvalidName},
		{"default", "Again", ErrSlugTaken},
	} {
		if _, err := e.svc.Create(t.Context(), admin, c.slug, c.name); !errors.Is(err, c.want) {
			t.Errorf("Create(%q, %q) = %v, want %v", c.slug, c.name, err, c.want)
		}
	}
	if got := e.one(`SELECT count(*)::text FROM workspaces`); got != "1" {
		t.Errorf("%s workspaces after refusals, want only the first", got)
	}
}

func TestAWorkspaceIsSuspendedResumedAndDeletedOnlyFromTheRightState(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	w, err := e.svc.Create(t.Context(), admin, "payments", "Payments")
	if err != nil {
		t.Fatal(err)
	}
	state := func() string { return e.one(`SELECT state FROM workspaces WHERE id = $1`, w.ID) }
	var refused *lifecycle.Refusal
	if err := e.svc.Resume(t.Context(), admin, w.ID); !errors.As(err, &refused) || refused.State != "active" {
		t.Errorf("resuming an active workspace = %v", err)
	}
	for _, step := range []struct {
		move func(context.Context, auth.Principal, uuid.UUID) error
		want string
	}{{e.svc.Suspend, "suspended"}, {e.svc.Resume, "active"}, {e.svc.Suspend, "suspended"}, {e.svc.Delete, "deleting"}} {
		if err := step.move(t.Context(), admin, w.ID); err != nil || state() != step.want {
			t.Fatalf("move to %s = %v, state %s", step.want, err, state())
		}
	}
	if err := e.svc.Delete(t.Context(), admin, w.ID); !errors.As(err, &refused) || refused.State != "deleting" {
		t.Errorf("deleting twice = %v", err)
	}
	for _, move := range []func(context.Context, auth.Principal, uuid.UUID) error{e.svc.Suspend, e.svc.Delete} {
		if err := move(t.Context(), admin, workspace.Default().ID); !errors.Is(err, ErrFirstWorkspace) {
			t.Errorf("moving the first workspace = %v", err)
		}
	}
	if err := e.svc.Suspend(t.Context(), admin, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown workspace = %v", err)
	}
}

func TestPurgingADeletedWorkspaceLeavesNoRowOfItButItsAuditEvents(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	w, bystander := workspace.Workspace{ID: uuid.New()}, workspace.Workspace{ID: uuid.New()}
	for slug, ws := range map[string]workspace.Workspace{"payments": w, "bystander": bystander} {
		e.d.Exec(t, `INSERT INTO workspaces (id, slug, name) VALUES ($1, $2, $2)`, ws.ID, slug)
		dbtest.SeedEveryTable(t, e.d, ws.ID)
	}
	first, beside := e.counts(workspace.Default().ID), e.counts(bystander.ID)
	if err := e.svc.Delete(t.Context(), admin, w.ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.PurgeJob()(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := e.one(`SELECT count(*)::text FROM workspaces WHERE id = $1`, w.ID); got != "1" || len(e.keys.destroyed) != 0 {
		t.Fatalf("a workspace deleted just now was purged before every server could stop serving it")
	}
	e.d.Exec(t, `UPDATE workspaces SET state_changed_at = now() - interval '1 hour' WHERE id = $1`, w.ID)
	if err := e.svc.PurgeJob()(t.Context()); err != nil {
		t.Fatal(err)
	}
	for table, n := range e.counts(w.ID) {
		if table == "audit_events" {
			if n == "0" {
				t.Errorf("the purge removed the workspace's audit events, which stay until retention")
			}
			continue
		}
		if n != "0" {
			t.Errorf("%s still holds %s rows of the purged workspace", table, n)
		}
	}
	for name, before := range map[uuid.UUID]map[string]string{workspace.Default().ID: first, bystander.ID: beside} {
		for table, n := range e.counts(name) {
			if before[table] != n {
				t.Errorf("%s of workspace %s went from %s to %s rows", table, name, before[table], n)
			}
		}
	}
	if got := e.one(`SELECT count(*)::text FROM workspaces WHERE id = $1`, w.ID); got != "0" {
		t.Errorf("the workspace row is still there")
	}
	if len(e.keys.destroyed) != 1 || e.keys.destroyed[0] != w {
		t.Errorf("keys destroyed for %v", e.keys.destroyed)
	}
}

func TestAWorkspaceThatCannotBePurgedDoesNotHoldUpTheOthers(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	stuck, next := workspace.Workspace{ID: uuid.New()}, workspace.Workspace{ID: uuid.New()}
	for slug, ws := range map[string]workspace.Workspace{"stuck": stuck, "next": next} {
		e.d.Exec(t, `INSERT INTO workspaces (id, slug, name, state, state_changed_at) VALUES ($1, $2, $2, 'deleting', now() - interval '1 hour')`, ws.ID, slug)
		e.d.Exec(t, `INSERT INTO folders (workspace_id, title) VALUES ($1, 'Kept')`, ws.ID)
	}
	e.d.Exec(t, `CREATE FUNCTION keep_stuck() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF OLD.workspace_id = '`+stuck.ID.String()+`' THEN RAISE EXCEPTION 'held'; END IF; RETURN OLD; END $$`)
	e.d.Exec(t, `CREATE TRIGGER keep_stuck BEFORE DELETE ON folders FOR EACH ROW EXECUTE FUNCTION keep_stuck()`)
	if err := e.svc.PurgeJob()(t.Context()); err == nil {
		t.Error("the job succeeded though a workspace was not purged")
	}
	if got := e.one(`SELECT string_agg(slug, ' ' ORDER BY slug) FROM workspaces WHERE state = 'deleting'`); got != "stuck" {
		t.Errorf("left deleting: %s, want only the stuck workspace", got)
	}
	record := e.logs.Find(t, "workspace not purged")
	e.logs.AssertSafeFailure(t, record, "workspace_purge_failed")
	if record["workspace_slug"] != "stuck" {
		t.Errorf("logged %v", record)
	}
}
