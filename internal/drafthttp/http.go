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

const (
	maxBodyBytes      = 16 << 10
	maxAgentBodyBytes = tools.MaxPreviousBytes + 16<<10
)

type Drafter interface {
	DraftQuery(ctx context.Context, in tools.DraftInput) (tools.Draft, error)
	DraftAgent(ctx context.Context, in tools.AgentDraftInput) (tools.AgentDraftResult, error)
	EditAgentDraft(ctx context.Context, runID string, edit tools.AgentDraftEdit) (tools.AgentDraft, error)
}

type Handler struct {
	drafter Drafter
	logger  *slog.Logger
}

func NewHandler(d Drafter, logger *slog.Logger) *Handler {
	return &Handler{drafter: d, logger: logger}
}

func (h *Handler) Register(api auth.Routes) {
	api.POST("/datasources/:uid/draft-query", auth.RoleViewer, h.draft)
	api.POST("/saved-agents/draft", auth.RoleEditor, h.draftAgent)
	api.PATCH("/saved-agents/drafts/:run_id", auth.RoleEditor, h.editAgentDraft)
}

type draftRequest struct {
	Question string `json:"question"`
	From     string `json:"from"`
	To       string `json:"to"`
	Signal   string `json:"signal"`
}

type cannotTranslateJSON struct {
	Error  string `json:"error"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

var statusByCode = map[string]int{
	"invalid_request":   http.StatusBadRequest,
	"not_found":         http.StatusNotFound,
	"too_many_requests": http.StatusTooManyRequests,
	"agent_busy":        http.StatusTooManyRequests,
	"provider_auth":     http.StatusBadGateway,
	"provider_error":    http.StatusBadGateway,
	"agent_unavailable": http.StatusServiceUnavailable,
	"draft_timeout":     http.StatusGatewayTimeout,
}

func (h *Handler) draft(c *gin.Context) {
	var body draftRequest
	if !httpapi.DecodeBody(c, &body, maxBodyBytes) {
		return
	}
	uid := c.Param("uid")
	draft, err := h.drafter.DraftQuery(c.Request.Context(), tools.DraftInput{DatasourceUID: uid, Question: body.Question, Signal: body.Signal, From: body.From, To: body.To})
	if err != nil {
		h.fail(c, uid, err)
		return
	}
	c.JSON(http.StatusOK, draft)
}

type draftAgentRequest struct {
	Request       string            `json:"request"`
	Previous      *tools.AgentDraft `json:"previous"`
	BuildNew      bool              `json:"build_new"`
	AgentID       string            `json:"agent_id"`
	BaseVersion   *int              `json:"base_version"`
	WindowSeconds *int64            `json:"window_seconds"`
}

func (h *Handler) draftAgent(c *gin.Context) {
	var body draftAgentRequest
	if !httpapi.DecodeBody(c, &body, maxAgentBodyBytes) {
		return
	}
	result, err := h.drafter.DraftAgent(c.Request.Context(), tools.AgentDraftInput{Request: body.Request, Previous: body.Previous, BuildNew: body.BuildNew, AgentID: body.AgentID, BaseVersion: body.BaseVersion, WindowSeconds: body.WindowSeconds})
	if err != nil {
		h.failAgent(c, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) editAgentDraft(c *gin.Context) {
	var edit tools.AgentDraftEdit
	if !httpapi.DecodeBody(c, &edit, maxAgentBodyBytes) {
		return
	}
	draft, err := h.drafter.EditAgentDraft(c.Request.Context(), c.Param("run_id"), edit)
	if err != nil {
		h.failAgent(c, err)
		return
	}
	c.JSON(http.StatusOK, draft)
}

func (h *Handler) failAgent(c *gin.Context, err error) {
	if clientgone.Handle(c, h.logger, "draft agent", err) {
		return
	}
	var cannot *tools.CannotDraft
	var invalid *studio.InvalidInputError
	var refusal *lifecycle.Refusal
	switch {
	case errors.As(err, &cannot):
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, cannotTranslateJSON{Error: cannot.Reason, Code: tools.CodeCannotDraft, Reason: cannot.Reason})
		return
	case errors.Is(err, studio.ErrNotFound):
		httpapi.AbortError(c, http.StatusNotFound, "not_found", studio.ErrNotFound.Error())
		return
	case errors.Is(err, studio.ErrDraftNotFound):
		httpapi.AbortError(c, http.StatusNotFound, "not_found", studio.ErrDraftNotFound.Error())
		return
	case errors.As(err, &refusal):
		lifecycle.AbortRefusal(c, refusal)
		return
	case errors.Is(err, folders.ErrForbidden):
		c.AbortWithStatusJSON(http.StatusForbidden, forbidden.BodyOf(err))
		return
	case errors.As(err, &invalid) && slices.Contains([]string{studio.CodeVersionConflict, studio.CodeDraftChanged}, invalid.Code):
		httpapi.AbortError(c, http.StatusConflict, invalid.Code, invalid.Message)
		return
	case errors.As(err, &invalid):
		httpapi.AbortError(c, http.StatusUnprocessableEntity, invalid.Code, invalid.Message)
		return
	}
	h.fail(c, "saved-agents", err)
}

func (h *Handler) fail(c *gin.Context, uid string, err error) {
	if clientgone.Handle(c, h.logger, "draft query", err) {
		return
	}
	var cannot *tools.CannotTranslate
	if errors.As(err, &cannot) {
		c.AbortWithStatusJSON(http.StatusUnprocessableEntity, cannotTranslateJSON{Error: cannot.Reason, Code: tools.CodeCannotTranslate, Reason: cannot.Reason})
		return
	}
	code, message, ok := tools.DraftFailure(err)
	if !ok {
		h.logger.ErrorContext(c.Request.Context(), "draft query failed", logattrs.Failure("internal", err, slog.String("datasource_uid", uid))...)
		httpapi.AbortError(c, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	status, known := statusByCode[code]
	if !known {
		status = http.StatusBadGateway
	}
	httpapi.AbortError(c, status, code, message)
}
