package app

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/llm/catalogue"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/scheduler"
	"github.com/slashobserve/slashobserve/internal/server"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const codeAgentOff = "agent_off"

type agentModule struct{ on bool }

func newAgentModule(cfg config.Config) agentModule { return agentModule{on: cfg.BuiltinAgent} }

func (m agentModule) checkModel(cfg config.Config, logger *slog.Logger) (bool, error) {
	if !m.on {
		logger.Info("the built-in agent is off")
		return false, nil
	}
	return checkModel(cfg, logger)
}

func (m agentModule) withBuiltInAgent(cfg config.LLM, models catalogue.Source, observe revisions.ObserveOptions, opts []revisions.Option) (revisions.ObserveOptions, []revisions.Option) {
	if !m.on {
		return observe, opts
	}
	return withBuiltInAgent(cfg, models, observe, opts)
}

func (m agentModule) registerTriggerJob(jobs *scheduler.Scheduler, served workspace.Set, evaluate func(context.Context) error) {
	if m.on {
		jobs.Register("saved_agent_triggers", time.Minute, scheduler.PerWorkspace(served, evaluate))
	}
}

func (m agentModule) routes(h server.Registrar) server.Registrar {
	if m.on {
		return h
	}
	return refusedRoutes{h, refuseAgentOff}
}

func (m agentModule) modelListRoute(h server.Registrar) server.Registrar {
	if m.on {
		return h
	}
	return refusedRoutes{h, refuseModelList}
}

type refusedRoutes struct {
	server.Registrar
	refuse gin.HandlerFunc
}

func (r refusedRoutes) Register(api auth.Routes) {
	r.Registrar.Register(api.Group("", r.refuse))
}

func refuseAgentOff(c *gin.Context) {
	httpapi.AbortError(c, http.StatusNotFound, codeAgentOff, "the built-in agent is off on this server")
}

func refuseModelList(c *gin.Context) {
	if c.Request.Method == http.MethodGet && strings.HasSuffix(c.FullPath(), "/models") {
		refuseAgentOff(c)
	}
}
