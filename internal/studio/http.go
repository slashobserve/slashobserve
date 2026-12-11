package studio

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/clientgone"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/forbidden"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

const (
	defaultLimit = 20
	maxBodyBytes = 256 << 10
)

type ownerJSON struct {
	Kind auth.PrincipalKind `json:"kind"`
	ID   string             `json:"id"`
	Name string             `json:"name"`
}

type personJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type tellJSON struct {
	Users []personJSON `json:"users"`
	Teams []personJSON `json:"teams"`
}

type runJSON struct {
	ID          string          `json:"id"`
	State       revisions.State `json:"state"`
	CreatedAt   string          `json:"created_at"`
	FinishedAt  *string         `json:"finished_at"`
	FailureCode *string         `json:"failure_code"`
}

type AgentJSON struct {
	ID             string     `json:"id"`
	Name           string     `json:"name"`
	Owner          ownerJSON  `json:"owner"`
	Instructions   string     `json:"instructions"`
	DatasourceUIDs []string   `json:"datasource_uids"`
	FolderIDs      []string   `json:"folder_ids"`
	Tools          []string   `json:"tools"`
	Tell           tellJSON   `json:"tell"`
	Model          *string    `json:"model"`
	Effort         *string    `json:"effort"`
	Activation     string     `json:"activation"`
	CostCapUSD     float64    `json:"cost_cap_usd"`
	MonthlyCapUSD  float64    `json:"monthly_cap_usd"`
	SpentUSD       float64    `json:"spent_this_month_usd"`
	State          State      `json:"state"`
	StateReason    *string    `json:"state_reason"`
	StateChangedAt string     `json:"state_changed_at"`
	ObservationID  *string    `json:"observation_id"`
	Version        int        `json:"version"`
	AllowedActions []Action   `json:"allowed_actions"`
	Runs           *[]runJSON `json:"runs"`
	CreatedAt      string     `json:"created_at"`
	UpdatedAt      string     `json:"updated_at"`
}

type listJSON struct {
	SavedAgents []AgentJSON `json:"saved_agents"`
	httpapi.Page
}

type startedJSON struct {
	RunID string          `json:"run_id"`
	State revisions.State `json:"state"`
}

type toolJSON struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type toolsJSON struct {
	Tools []toolJSON `json:"tools"`
}

func peopleJSON(in []Person) []personJSON {
	out := make([]personJSON, len(in))
	for i, p := range in {
		out[i] = personJSON(p)
	}
	return out
}

func JSONOf(a Agent) AgentJSON {
	out := AgentJSON{
		ID:             a.ID,
		Name:           a.Name,
		Owner:          ownerJSON{Kind: a.Owner.Kind, ID: a.Owner.ID, Name: a.Owner.Name},
		Instructions:   a.Instructions,
		DatasourceUIDs: nonNil(a.DatasourceUIDs),
		FolderIDs:      nonNil(a.FolderIDs),
		Tools:          nonNil(a.Tools),
		Tell:           tellJSON{Users: peopleJSON(a.Tell.Users), Teams: peopleJSON(a.Tell.Teams)},
		Model:          a.Model,
		Effort:         a.Effort,
		Activation:     a.Activation,
		CostCapUSD:     a.CostCapUSD,
		MonthlyCapUSD:  a.MonthlyCapUSD,
		SpentUSD:       a.SpentUSD,
		State:          a.State,
		StateReason:    httpapi.OptionalString(a.StateReason),
		StateChangedAt: httpapi.FormatTime(a.StateChangedAt),
		ObservationID:  httpapi.OptionalString(a.ObservationID),
		Version:        a.Version,
		AllowedActions: a.AllowedActions,
		CreatedAt:      httpapi.FormatTime(a.CreatedAt),
		UpdatedAt:      httpapi.FormatTime(a.UpdatedAt),
	}
	if out.AllowedActions == nil {
		out.AllowedActions = []Action{}
	}
	if a.Runs != nil {
		runs := make([]runJSON, len(a.Runs))
		for i, r := range a.Runs {
			runs[i] = runJSON{ID: r.ID, State: r.State, CreatedAt: httpapi.FormatTime(r.CreatedAt), FinishedAt: httpapi.FormatOptionalTime(r.FinishedAt), FailureCode: httpapi.OptionalString(r.FailureCode)}
		}
		out.Runs = &runs
	}
	return out
}

func nonNil[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}

type createRequest struct {
	Name           string           `json:"name"`
	Instructions   string           `json:"instructions"`
	DatasourceUIDs []string         `json:"datasource_uids"`
	FolderIDs      []string         `json:"folder_ids"`
	Tools          []string         `json:"tools"`
	TellUserIDs    []string         `json:"tell_user_ids"`
	TellTeamIDs    []string         `json:"tell_team_ids"`
	Model          *string          `json:"model"`
	Effort         *string          `json:"effort"`
	CostCapUSD     *float64         `json:"cost_cap_usd"`
	MonthlyCapUSD  *float64         `json:"monthly_cap_usd"`
	Triggers       []TriggerRequest `json:"triggers"`
	BuildNew       bool             `json:"build_new"`
}

type updateRequest struct {
	Name           *string   `json:"name"`
	Instructions   *string   `json:"instructions"`
	DatasourceUIDs *[]string `json:"datasource_uids"`
	FolderIDs      *[]string `json:"folder_ids"`
	Tools          *[]string `json:"tools"`
	TellUserIDs    *[]string `json:"tell_user_ids"`
	TellTeamIDs    *[]string `json:"tell_team_ids"`
	Model          *string   `json:"model"`
	Effort         *string   `json:"effort"`
	CostCapUSD     *float64  `json:"cost_cap_usd"`
	MonthlyCapUSD  *float64  `json:"monthly_cap_usd"`
}

type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func (h *Handler) Register(api auth.Routes) {
	api.GET("/saved-agents", auth.RoleViewer, h.list)
	api.POST("/saved-agents", auth.RoleEditor, h.create)
	api.POST("/saved-agents/pause-all", auth.RoleAdmin, h.pauseAll)
	api.POST("/saved-agents/resume-all", auth.RoleAdmin, h.resumeAll)
	api.GET("/saved-agent-tools", auth.RoleViewer, h.catalogue)
	api.GET("/saved-agents/:id", auth.RoleViewer, h.get)
	api.PATCH("/saved-agents/:id", auth.RoleViewer, h.update)
	api.DELETE("/saved-agents/:id", auth.RoleViewer, h.remove)
	api.POST("/saved-agents/:id/pause", auth.RoleViewer, h.pause)
	api.POST("/saved-agents/:id/resume", auth.RoleViewer, h.resume)
	api.POST("/saved-agents/:id/run", auth.RoleViewer, h.run)
	api.GET("/saved-agents/:id/versions", auth.RoleViewer, h.versions)
	h.registerTriggers(api)
}

func uuids(c *gin.Context, field string, raw []string) ([]pgtype.UUID, bool) {
	out := make([]pgtype.UUID, len(raw))
	for i, s := range raw {
		id, err := db.ParseUUID(s)
		if err != nil {
			httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", field+" must hold UUIDs")
			return nil, false
		}
		out[i] = id
	}
	return out, true
}

func optionalUUIDs(c *gin.Context, field string, raw *[]string) (*[]pgtype.UUID, bool) {
	if raw == nil {
		return nil, true
	}
	ids, ok := uuids(c, field, *raw)
	return &ids, ok
}

func (h *Handler) list(c *gin.Context) {
	page, ok := httpapi.PageParams(c, defaultLimit)
	if !ok {
		return
	}
	filter := ListFilter{State: State(c.Query("state"))}
	listing, err := h.service.List(c.Request.Context(), httpapi.Caller(c), filter, page)
	if err != nil {
		h.fail(c, "list saved agents", err)
		return
	}
	body := listJSON{SavedAgents: make([]AgentJSON, len(listing.Agents)), Page: httpapi.NewPage(listing.NextCursor, listing.Total)}
	for i, a := range listing.Agents {
		body.SavedAgents[i] = JSONOf(a)
	}
	c.JSON(http.StatusOK, body)
}

func (h *Handler) catalogue(c *gin.Context) {
	var agent *pgtype.UUID
	if raw := c.Query("agent_id"); raw != "" {
		id, err := db.ParseUUID(raw)
		if err != nil {
			httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", "agent_id must be a UUID")
			return
		}
		agent = &id
	}
	found, err := h.service.Catalogue(c.Request.Context(), httpapi.Caller(c), agent)
	if err != nil {
		h.fail(c, "list tools for a saved agent", err)
		return
	}
	body := toolsJSON{Tools: make([]toolJSON, len(found))}
	for i, t := range found {
		body.Tools[i] = toolJSON(t)
	}
	c.JSON(http.StatusOK, body)
}

func (h *Handler) create(c *gin.Context) {
	var req createRequest
	if !httpapi.DecodeBody(c, &req, maxBodyBytes) {
		return
	}
	folderIDs, ok := uuids(c, "folder_ids", req.FolderIDs)
	if !ok {
		return
	}
	tellUsers, ok := uuids(c, "tell_user_ids", req.TellUserIDs)
	if !ok {
		return
	}
	tellTeams, ok := uuids(c, "tell_team_ids", req.TellTeamIDs)
	if !ok {
		return
	}
	triggers := make([]TriggerInput, len(req.Triggers))
	for i, t := range req.Triggers {
		triggers[i] = t.Input()
	}
	saved, err := h.service.Create(c.Request.Context(), httpapi.Caller(c), Input{
		Name: req.Name, Instructions: req.Instructions, DatasourceUIDs: req.DatasourceUIDs, FolderIDs: folderIDs,
		Tools: req.Tools, TellUserIDs: tellUsers, TellTeamIDs: tellTeams, Model: req.Model, Effort: req.Effort, CostCapUSD: req.CostCapUSD, MonthlyCapUSD: req.MonthlyCapUSD,
		Triggers: triggers, BuildNew: req.BuildNew,
	})
	if err != nil {
		h.fail(c, "create saved agent", err)
		return
	}
	c.Header("Location", "/api/v1/saved-agents/"+saved.ID)
	c.JSON(http.StatusCreated, JSONOf(saved))
}

func (h *Handler) get(c *gin.Context) {
	id, ok := httpapi.UUIDParam(c, "id")
	if !ok {
		return
	}
	saved, err := h.service.Get(c.Request.Context(), httpapi.Caller(c), id)
	if err != nil {
		h.fail(c, "read saved agent", err)
		return
	}
	c.JSON(http.StatusOK, JSONOf(saved))
}

func (h *Handler) update(c *gin.Context) {
	id, ok := httpapi.UUIDParam(c, "id")
	if !ok {
		return
	}
	var req updateRequest
	if !httpapi.DecodeBody(c, &req, maxBodyBytes) {
		return
	}
	folderIDs, ok := optionalUUIDs(c, "folder_ids", req.FolderIDs)
	if !ok {
		return
	}
	tellUsers, ok := optionalUUIDs(c, "tell_user_ids", req.TellUserIDs)
	if !ok {
		return
	}
	tellTeams, ok := optionalUUIDs(c, "tell_team_ids", req.TellTeamIDs)
	if !ok {
		return
	}
	saved, err := h.service.Update(c.Request.Context(), httpapi.Caller(c), id, Patch{
		Name: req.Name, Instructions: req.Instructions, DatasourceUIDs: req.DatasourceUIDs, FolderIDs: folderIDs,
		Tools: req.Tools, TellUserIDs: tellUsers, TellTeamIDs: tellTeams, Model: req.Model, Effort: req.Effort, CostCapUSD: req.CostCapUSD, MonthlyCapUSD: req.MonthlyCapUSD,
	})
	if err != nil {
		h.fail(c, "update saved agent", err)
		return
	}
	c.JSON(http.StatusOK, JSONOf(saved))
}

type movedJSON struct {
	Changed int `json:"changed"`
}

func (h *Handler) pauseAll(c *gin.Context) {
	h.moveAll(c, "pause all saved agents", h.service.PauseAll)
}

func (h *Handler) resumeAll(c *gin.Context) {
	h.moveAll(c, "resume all saved agents", h.service.ResumeAll)
}

func (h *Handler) moveAll(c *gin.Context, action string, do func(context.Context, auth.Principal) (int, error)) {
	changed, err := do(c.Request.Context(), httpapi.Caller(c))
	if err != nil {
		h.fail(c, action, err)
		return
	}
	c.JSON(http.StatusOK, movedJSON{Changed: changed})
}

func (h *Handler) pause(c *gin.Context) { h.move(c, "pause saved agent", h.service.Pause) }

func (h *Handler) resume(c *gin.Context) { h.move(c, "resume saved agent", h.service.Resume) }

func (h *Handler) move(c *gin.Context, action string, do func(context.Context, auth.Principal, pgtype.UUID) (Agent, error)) {
	id, ok := httpapi.UUIDParam(c, "id")
	if !ok {
		return
	}
	saved, err := do(c.Request.Context(), httpapi.Caller(c), id)
	if err != nil {
		h.fail(c, action, err)
		return
	}
	c.JSON(http.StatusOK, JSONOf(saved))
}

func (h *Handler) remove(c *gin.Context) {
	id, ok := httpapi.UUIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.service.Delete(c.Request.Context(), httpapi.Caller(c), id); err != nil {
		h.fail(c, "delete saved agent", err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) run(c *gin.Context) {
	id, ok := httpapi.UUIDParam(c, "id")
	if !ok {
		return
	}
	started, err := h.service.RunNow(c.Request.Context(), httpapi.Caller(c), id)
	if err != nil {
		h.fail(c, "run saved agent", err)
		return
	}
	c.Header("Location", "/api/v1/observe/"+started.RunID)
	c.JSON(http.StatusAccepted, startedJSON(started))
}

func (h *Handler) fail(c *gin.Context, action string, err error) {
	if clientgone.Handle(c, h.logger, action, err) {
		return
	}
	var invalid *InvalidInputError
	var refusal *lifecycle.Refusal
	switch {
	case errors.Is(err, ErrNotFound):
		httpapi.AbortError(c, http.StatusNotFound, "not_found", ErrNotFound.Error())
	case errors.Is(err, ErrTriggerNotFound):
		httpapi.AbortError(c, http.StatusNotFound, "not_found", ErrTriggerNotFound.Error())
	case errors.Is(err, ErrInvalidCursor):
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", "cursor or state is not valid")
	case errors.Is(err, ErrNothingChanged):
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", ErrNothingChanged.Error())
	case errors.As(err, &refusal):
		lifecycle.AbortRefusal(c, refusal)
	case errors.Is(err, folders.ErrForbidden), errors.Is(err, revisions.ErrForbidden):
		c.AbortWithStatusJSON(http.StatusForbidden, forbidden.BodyOf(err))
	case errors.As(err, &invalid) && (invalid.Code == CodeStopped || invalid.Code == CodeBudgetSpent || invalid.Code == ReasonBuiltinAgentOff):
		httpapi.AbortText(c, http.StatusConflict, invalid.Code, invalid)
	case errors.As(err, &invalid):
		httpapi.AbortText(c, http.StatusUnprocessableEntity, invalid.Code, invalid)
	default:
		reply := revisions.StartReplyFor(err)
		if reply.Status != http.StatusInternalServerError {
			httpapi.AbortError(c, reply.Status, reply.Code, reply.Message)
			return
		}
		principal := httpapi.Caller(c)
		attrs := []any{slog.String("principal_kind", string(principal.Kind)), slog.String("principal_id", principal.ID)}
		if id, parseErr := db.ParseUUID(c.Param("id")); parseErr == nil {
			attrs = append(attrs, slog.String("saved_agent_id", id.String()))
		}
		h.logger.ErrorContext(c.Request.Context(), action, logattrs.Failure("internal", err, attrs...)...)
		httpapi.AbortError(c, http.StatusInternalServerError, "internal", "internal error")
	}
}
