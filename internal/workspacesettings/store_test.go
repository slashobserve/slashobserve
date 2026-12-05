package workspacesettings_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
	"github.com/slashobserve/slashobserve/internal/workspacesettings"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

func loadEnv(t *testing.T, vars map[string]string) config.Config {
	t.Helper()
	base := map[string]string{
		"SLASHOBSERVE_DATABASE_URL": "postgres://db/so",
		"SLASHOBSERVE_PUBLIC_URL":   "http://localhost:8080",
	}
	for k, v := range vars {
		base[k] = v
	}
	cfg, err := config.Load(func(name string) (string, bool) { v, ok := base[name]; return v, ok })
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func newStore(t *testing.T) (*workspacesettings.Store, *dbtest.Database) {
	t.Helper()
	d := dbtest.New(t)
	return workspacesettings.New(d.DB), d
}

func defaultCtx(t *testing.T) context.Context {
	return workspace.With(t.Context(), workspace.Default())
}

func otherWorkspace(t *testing.T, d *dbtest.Database) context.Context {
	t.Helper()
	w := workspace.Workspace{ID: uuid.New()}
	d.Exec(t, `INSERT INTO workspaces (id, slug, name) VALUES ($1, $2, 'B')`, w.ID, "b-"+w.ID.String()[:8])
	return workspace.With(t.Context(), w)
}

func TestAnInstanceWithoutSettingsReadsTodaysDefaults(t *testing.T) {
	store, _ := newStore(t)
	cfg := loadEnv(t, nil)
	if err := store.SeedFromEnvironment(defaultCtx(t), cfg.WorkspaceFromEnv); err != nil {
		t.Fatal(err)
	}
	got, err := store.For(defaultCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	if got != cfg.Workspace {
		t.Errorf("got %+v, want %+v", got, cfg.Workspace)
	}
}

func TestAnUpgradedInstanceReadsItsEnvironmentValues(t *testing.T) {
	store, _ := newStore(t)
	cfg := loadEnv(t, map[string]string{
		"SLASHOBSERVE_ACTIVITY_RETENTION":        "48h",
		"SLASHOBSERVE_AGENT_RUN_TIMEOUT":         "20m",
		"SLASHOBSERVE_AGENT_RUN_MAX_COST_USD":    "2.5",
		"SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD":  "40",
		"SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS": "100",
		"SLASHOBSERVE_AGENT_INVESTIGATION_CALLS": "12",
	})
	for range 2 {
		if err := store.SeedFromEnvironment(defaultCtx(t), cfg.WorkspaceFromEnv); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.For(defaultCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	if got != cfg.Workspace {
		t.Errorf("got %+v, want %+v", got, cfg.Workspace)
	}
	if got.AgentDailyMaxCostUSD != 40 || got.ActivityRetention != 48*time.Hour {
		t.Errorf("the environment's values were not read: %+v", got)
	}
}

func TestChangingASettingOfOneWorkspaceLeavesTheOtherAlone(t *testing.T) {
	store, d := newStore(t)
	a, b := defaultCtx(t), otherWorkspace(t, d)
	if err := store.Set(a, config.KeyAgentDailyMaxCostUSD, "7.5"); err != nil {
		t.Fatal(err)
	}
	gotA, err := store.For(a)
	if err != nil {
		t.Fatal(err)
	}
	gotB, err := store.For(b)
	if err != nil {
		t.Fatal(err)
	}
	if gotA.AgentDailyMaxCostUSD != 7.5 {
		t.Errorf("workspace A daily limit = %v, want 7.5", gotA.AgentDailyMaxCostUSD)
	}
	if gotB != config.DefaultWorkspaceSettings() {
		t.Errorf("workspace B changed: %+v", gotB)
	}
	if err := store.Set(b, config.KeyActivityRetention, "72h"); err != nil {
		t.Fatal(err)
	}
	if again, _ := store.For(a); again.ActivityRetention != config.DefaultWorkspaceSettings().ActivityRetention {
		t.Errorf("workspace A took B's retention: %v", again.ActivityRetention)
	}
}

func TestTheEnvironmentOfTheFirstWorkspaceIsNotAnotherWorkspacesDefault(t *testing.T) {
	store, d := newStore(t)
	cfg := loadEnv(t, map[string]string{"SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD": "40"})
	if err := store.SeedFromEnvironment(defaultCtx(t), cfg.WorkspaceFromEnv); err != nil {
		t.Fatal(err)
	}
	got, err := store.For(otherWorkspace(t, d))
	if err != nil {
		t.Fatal(err)
	}
	if got.AgentDailyMaxCostUSD != 0 {
		t.Errorf("a later workspace read the first one's environment value: %v", got.AgentDailyMaxCostUSD)
	}
}

func TestAnEnvironmentValueWinsAndCannotBeEdited(t *testing.T) {
	store, _ := newStore(t)
	ctx := defaultCtx(t)
	if err := store.Set(ctx, config.KeyAgentRunMaxModelCalls, "50"); err != nil {
		t.Fatal(err)
	}
	cfg := loadEnv(t, map[string]string{"SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS": "200"})
	if err := store.SeedFromEnvironment(ctx, cfg.WorkspaceFromEnv); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.For(ctx); got.AgentRunMaxModelCalls != 200 {
		t.Errorf("the environment did not win: %d", got.AgentRunMaxModelCalls)
	}
	if err := store.Set(ctx, config.KeyAgentRunMaxModelCalls, "60"); !errors.Is(err, workspacesettings.ErrSetByEnvironment) {
		t.Errorf("edit of an environment setting: got %v, want ErrSetByEnvironment", err)
	}
	if got, _ := store.For(ctx); got.AgentRunMaxModelCalls != 200 {
		t.Errorf("a refused edit changed the value: %d", got.AgentRunMaxModelCalls)
	}
}

func TestRemovingAnEnvironmentVariableReturnsTheSettingToItsDefault(t *testing.T) {
	store, _ := newStore(t)
	ctx := defaultCtx(t)
	with := loadEnv(t, map[string]string{"SLASHOBSERVE_AGENT_RUN_MAX_COST_USD": "3", "SLASHOBSERVE_AGENT_RUN_TIMEOUT": "5m"})
	if err := store.SeedFromEnvironment(ctx, with.WorkspaceFromEnv); err != nil {
		t.Fatal(err)
	}
	if err := store.Set(ctx, config.KeyActivityRetention, "96h"); err != nil {
		t.Fatal(err)
	}
	without := loadEnv(t, map[string]string{"SLASHOBSERVE_AGENT_RUN_TIMEOUT": "5m"})
	if err := store.SeedFromEnvironment(ctx, without.WorkspaceFromEnv); err != nil {
		t.Fatal(err)
	}
	got, err := store.For(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got.AgentRunMaxCostUSD != 0 || got.AgentRunTimeout != 5*time.Minute || got.ActivityRetention != 96*time.Hour {
		t.Errorf("got %+v", got)
	}
}

func TestASettingIsValidatedLikeItsEnvironmentVariable(t *testing.T) {
	store, _ := newStore(t)
	ctx := defaultCtx(t)
	if err := store.Set(ctx, config.KeyAgentRunMaxModelCalls, "3"); !errors.Is(err, workspacesettings.ErrInvalidValue) {
		t.Errorf("out of range: got %v, want ErrInvalidValue", err)
	}
	if err := store.Set(ctx, "nope", "1"); !errors.Is(err, config.ErrUnknownWorkspaceSetting) {
		t.Errorf("unknown key: got %v", err)
	}
	if got, _ := store.For(ctx); got != config.DefaultWorkspaceSettings() {
		t.Errorf("a refused value was stored: %+v", got)
	}
}

func TestAStoredKeyThisServerDoesNotKnowIsIgnored(t *testing.T) {
	store, d := newStore(t)
	d.Exec(t, `INSERT INTO workspace_settings (workspace_id, key, value) VALUES ($1, 'from_a_newer_server', '1')`, workspace.DefaultID)
	got, err := store.For(defaultCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	if got != config.DefaultWorkspaceSettings() {
		t.Errorf("got %+v", got)
	}
}

func TestAStoredValueThatDoesNotParseIsAnError(t *testing.T) {
	store, d := newStore(t)
	d.Exec(t, `INSERT INTO workspace_settings (workspace_id, key, value) VALUES ($1, 'agent_run_max_model_calls', 'many')`, workspace.DefaultID)
	if _, err := store.For(defaultCtx(t)); err == nil {
		t.Error("a corrupt value was read as if it were fine")
	}
}
