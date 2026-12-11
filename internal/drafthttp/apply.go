package drafthttp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"

	"github.com/slashobserve/slashobserve/internal/agent/tools"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/clientgone"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/forbidden"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/studio"
)

type Applier interface {
	ApplyAgentDraft(ctx context.Context, agentID string, draft tools.AgentDraft) (studio.Agent, error)
}

type ApplyHandler struct {
	applier Applier
	logger  *slog.Logger
}

func NewApplyHandler(a Applier, logger *slog.Logger) *ApplyHandler {
	return &ApplyHandler{applier: a, logger: logger}
}

func (h *ApplyHandler) Register(api auth.Routes) {
	api.POST("/saved-agents/:id/apply-draft", auth.RoleEditor, h.apply)
}

type applyRequest struct {
	Draft *tools.AgentDraft `json:"draft"`
}

var conflictCodes = []string{studio.CodeVersionConflict, studio.CodeStopped, studio.CodeBudgetSpent}

func (h *ApplyHandler) apply(c *gin.Context) {
	var body applyRequest
	if !httpapi.DecodeBody(c, &body, maxAgentBodyBytes) {
		return
	}
	if body.Draft == nil {
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", "draft is required")
		return
	}
	saved, err := h.applier.ApplyAgentDraft(c.Request.Context(), c.Param("id"), *body.Draft)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, studio.JSONOf(saved))
}

func (h *ApplyHandler) fail(c *gin.Context, err error) {
	if clientgone.Handle(c, h.logger, "apply agent draft", err) {
		return
	}
	var invalid *studio.InvalidInputError
	var refusal *lifecycle.Refusal
	switch {
	case errors.Is(err, studio.ErrNotFound):
		httpapi.AbortError(c, http.StatusNotFound, "not_found", studio.ErrNotFound.Error())
	case errors.Is(err, studio.ErrTriggerNotFound):
		httpapi.AbortError(c, http.StatusConflict, studio.CodeVersionConflict, "a trigger the draft removes is gone; draft the change again")
	case errors.Is(err, tools.ErrNotAChange):
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", tools.ErrNotAChange.Error())
	case errors.Is(err, studio.ErrNothingChanged):
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", "the draft changes nothing on this agent")
	case errors.As(err, &refusal):
		lifecycle.AbortRefusal(c, refusal)
	case errors.Is(err, folders.ErrForbidden):
		c.AbortWithStatusJSON(http.StatusForbidden, forbidden.BodyOf(err))
	case errors.As(err, &invalid) && slices.Contains(conflictCodes, invalid.Code):
		httpapi.AbortError(c, http.StatusConflict, invalid.Code, invalid.Message)
	case errors.As(err, &invalid):
		httpapi.AbortError(c, http.StatusUnprocessableEntity, invalid.Code, invalid.Message)
	default:
		h.logger.ErrorContext(c.Request.Context(), "apply agent draft failed", logattrs.Failure("internal", err, slog.String("saved_agent_id", c.Param("id")))...)
		httpapi.AbortError(c, http.StatusInternalServerError, "internal", "internal error")
	}
}
