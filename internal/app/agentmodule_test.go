package app

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/slashobserve/slashobserve/internal/a2adispatch"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/drafthttp"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/scheduler"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

type paths func(api auth.Routes)

func (p paths) Register(api auth.Routes) { p(api) }

type noMetrics struct{}

func (noMetrics) JobRegistered(string, []string) {}
func (noMetrics) JobStarted(string)              {}
func (noMetrics) JobFinished(string, string)     {}

func requestRoute(t *testing.T, h interface{ Register(auth.Routes) }, method, path string) (int, string) {
	t.Helper()
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(auth.WithPrincipal(c.Request.Context(), auth.Principal{Kind: auth.KindUser, ID: "u", Role: auth.RoleAdmin}))
	})
	h.Register(auth.NewRoutes(engine.Group("/api/v1")))
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), method, "/api/v1"+path, nil))
	return rec.Code, rec.Body.String()
}

func TestModuleRoutesAnswerAgentOffOnlyWhenTheModuleIsOff(t *testing.T) {
	t.Parallel()
	module := paths(func(api auth.Routes) {
		api.GET("/model-providers", auth.RoleViewer, func(c *gin.Context) { c.String(http.StatusOK, "providers") })
		api.POST("/saved-agents/draft", auth.RoleViewer, func(c *gin.Context) { c.String(http.StatusOK, "draft") })
		api.GET("/model-providers/:id", auth.RoleViewer, func(c *gin.Context) { c.String(http.StatusOK, "one") })
	})
	for _, tc := range []struct {
		name         string
		on           bool
		method, path string
		status       int
		body         string
	}{
		{"on list", true, http.MethodGet, "/model-providers", http.StatusOK, "providers"},
		{"on draft", true, http.MethodPost, "/saved-agents/draft", http.StatusOK, "draft"},
		{"off list", false, http.MethodGet, "/model-providers", http.StatusNotFound, `"code":"agent_off"`},
		{"off draft", false, http.MethodPost, "/saved-agents/draft", http.StatusNotFound, `"code":"agent_off"`},
		{"off one", false, http.MethodGet, "/model-providers/abc", http.StatusNotFound, `"code":"agent_off"`},
	} {
		status, body := requestRoute(t, agentModule{on: tc.on}.routes(module), tc.method, tc.path)
		if status != tc.status || !strings.Contains(body, tc.body) {
			t.Errorf("%s: %d %s", tc.name, status, body)
		}
	}
}

func TestOnlyTheModelListOfTheObserveRoutesAnswersAgentOff(t *testing.T) {
	t.Parallel()
	observe := paths(func(api auth.Routes) {
		api.GET("/models", auth.RoleViewer, func(c *gin.Context) { c.String(http.StatusOK, "models") })
		api.GET("/observe", auth.RoleViewer, func(c *gin.Context) { c.String(http.StatusOK, "runs") })
		api.POST("/observe", auth.RoleViewer, func(c *gin.Context) { c.String(http.StatusOK, "started") })
	})
	for _, tc := range []struct {
		name         string
		on           bool
		method, path string
		status       int
		body         string
	}{
		{"on models", true, http.MethodGet, "/models", http.StatusOK, "models"},
		{"off models", false, http.MethodGet, "/models", http.StatusNotFound, `"code":"agent_off"`},
		{"off list runs", false, http.MethodGet, "/observe", http.StatusOK, "runs"},
		{"off start run", false, http.MethodPost, "/observe", http.StatusOK, "started"},
	} {
		status, body := requestRoute(t, agentModule{on: tc.on}.modelListRoute(observe), tc.method, tc.path)
		if status != tc.status || !strings.Contains(body, tc.body) {
			t.Errorf("%s: %d %s", tc.name, status, body)
		}
	}
}

func TestTheModuleOffNeitherChecksTheModelNorTurnsTheAgentOn(t *testing.T) {
	t.Parallel()
	cfg := config.Config{LLM: config.LLM{Provider: config.LLMProviderAnthropic, Model: "unpriced"}, Workspace: config.WorkspaceSettings{AgentRunMaxCostUSD: 5}}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	if _, err := (agentModule{on: true}).checkModel(cfg, logger); err == nil {
		t.Fatal("on: an unpriced model under a cost limit passed")
	}
	configured, err := agentModule{}.checkModel(cfg, logger)
	if configured || err != nil || !strings.Contains(logs.String(), "the built-in agent is off") {
		t.Errorf("off: configured = %v, err = %v, log = %s", configured, err, logs.String())
	}

	observe, opts := agentModule{}.withBuiltInAgent(cfg.LLM, nil, revisions.ObserveOptions{}, nil)
	if observe.Provider != "" || len(opts) != 0 {
		t.Errorf("off: observe %+v, %d options", observe, len(opts))
	}
	observe, opts = agentModule{on: true}.withBuiltInAgent(cfg.LLM, nil, revisions.ObserveOptions{}, nil)
	if observe.Provider != config.LLMProviderAnthropic || len(opts) != 2 {
		t.Errorf("on: observe %+v, %d options", observe, len(opts))
	}
}

func TestTheTriggerJobIsRegisteredOnlyWhenTheModuleIsOn(t *testing.T) {
	t.Parallel()
	for _, on := range []bool{true, false} {
		jobs := scheduler.New(slog.New(slog.DiscardHandler), nil, noMetrics{}, "test")
		agentModule{on: on}.registerTriggerJob(jobs, workspace.NewServed(), func(context.Context) error { return nil })
		if got := jobs.Registered("saved_agent_triggers"); got != on {
			t.Errorf("module on = %v, job registered = %v", on, got)
		}
	}
}

func TestThePushRouteIsMountedOnlyWhenTheModuleIsOn(t *testing.T) {
	t.Parallel()
	for _, on := range []bool{true, false} {
		mounts := agentModule{on: on}.pushMounts(t.Context(), nil, workspace.NewServed())
		if mounted := len(mounts) == 1 && mounts[0].Path == a2adispatch.PushRoute; mounted != on || !on && len(mounts) != 0 {
			t.Errorf("module on = %v, mounts %+v", on, mounts)
		}
	}
}

func TestTheA2APushJobIsRegisteredOnlyWhenTheModuleIsOn(t *testing.T) {
	t.Parallel()
	for _, on := range []bool{true, false} {
		jobs := scheduler.New(slog.New(slog.DiscardHandler), nil, noMetrics{}, "test")
		agentModule{on: on}.registerA2APushJob(jobs, workspace.NewServed(), func(context.Context) error { return nil })
		if got := jobs.Registered(a2aPushJob); got != on {
			t.Errorf("module on = %v, job registered = %v", on, got)
		}
	}
}

func TestTheModuleIsOnWhenTheConfigSaysSo(t *testing.T) {
	t.Parallel()
	if !newAgentModule(config.Config{BuiltinAgent: true}).on || newAgentModule(config.Config{}).on {
		t.Error("the module does not follow Config.BuiltinAgent")
	}
}

func TestModuleRoutesAndTheCapabilityFollowTheWorkspaceWhileTheInstallIsOn(t *testing.T) {
	t.Parallel()
	module := paths(func(api auth.Routes) {
		api.GET("/model-providers", auth.RoleViewer, func(c *gin.Context) { c.String(http.StatusOK, "providers") })
		api.GET("/models", auth.RoleViewer, func(c *gin.Context) { c.String(http.StatusOK, "models") })
	})
	for _, tc := range []struct {
		name          string
		on, workspace bool
		enabled       bool
		status        int
	}{
		{"on in both", true, true, true, http.StatusOK},
		{"workspace off", true, false, false, http.StatusNotFound},
		{"install off", false, true, false, http.StatusNotFound},
	} {
		m := agentModule{on: tc.on, workspaceOn: func(context.Context) bool { return tc.workspace }}
		if got := m.enabled(t.Context()); got != tc.enabled {
			t.Errorf("%s: enabled = %v", tc.name, got)
		}
		if status, body := requestRoute(t, m.routes(module), http.MethodGet, "/model-providers"); status != tc.status || (tc.status == http.StatusNotFound && !strings.Contains(body, `"code":"agent_off"`)) {
			t.Errorf("%s: providers %d %s", tc.name, status, body)
		}
		if status, _ := requestRoute(t, m.modelListRoute(module), http.MethodGet, "/models"); status != tc.status {
			t.Errorf("%s: models %d", tc.name, status)
		}
	}
}

func TestEditingADraftAnswersAgentOffWhileApplyingItStillWorks(t *testing.T) {
	t.Parallel()
	drafts := drafthttp.NewHandler(nil, slog.New(slog.DiscardHandler))
	const editPath = "/saved-agents/drafts/00000000-0000-0000-0000-0000000000d1"
	if status, body := requestRoute(t, agentModule{on: false}.routes(drafts), http.MethodPatch, editPath); status != http.StatusNotFound || !strings.Contains(body, `"code":"agent_off"`) {
		t.Errorf("off edit: %d %s", status, body)
	}
	if status, body := requestRoute(t, agentModule{on: false}.routes(drafts), http.MethodPost, "/saved-agents/draft"); status != http.StatusNotFound || !strings.Contains(body, `"code":"agent_off"`) {
		t.Errorf("off draft: %d %s", status, body)
	}
	apply := drafthttp.NewApplyHandler(nil, slog.New(slog.DiscardHandler))
	if status, body := requestRoute(t, apply, http.MethodPost, "/saved-agents/a1/apply-draft"); status == http.StatusNotFound && strings.Contains(body, "agent_off") {
		t.Errorf("apply-draft is refused as agent_off: %d %s", status, body)
	}
}
