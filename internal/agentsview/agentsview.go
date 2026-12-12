package agentsview

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/clientgone"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/grantmode"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/presence"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/workspacesettings"
)

const (
	scopeWorkspace = "workspace"
	scopeYou       = "you"
	sessionMessage = "the agents overview shows a person's own connected agents; service-account keys cannot read it"
	anonymousName  = "MCP"

	runtimeSidecar = "sidecar"

	defaultListLimit = 50
)

type Observe struct {
	Enabled  func(context.Context) bool
	ModuleOn func(context.Context) bool
	Provider string
	Model    string
}

type Handler struct {
	db      *db.DB
	observe Observe
	logger  *slog.Logger
	reads   *audit.Repeats

	settings *workspacesettings.Store
}

type statsJSON struct {
	Runs                   int      `json:"runs"`
	Failed                 int      `json:"failed"`
	CostUSD                *float64 `json:"cost_usd"`
	UnpricedRuns           int      `json:"unpriced_runs"`
	MedianQueueWaitSeconds *float64 `json:"median_queue_wait_seconds"`
}

type observeJSON struct {
	Enabled   bool      `json:"enabled"`
	Provider  *string   `json:"provider"`
	Model     *string   `json:"model"`
	Runtime   string    `json:"runtime"`
	Scope     string    `json:"scope"`
	Last7Days statsJSON `json:"last_7_days"`
}

type connectedJSON struct {
	GrantID     string    `json:"grant_id"`
	ClientName  string    `json:"client_name"`
	Mode        string    `json:"mode"`
	Present     bool      `json:"present"`
	Presence    string    `json:"presence"`
	LastSeenAt  *string   `json:"last_seen_at"`
	ConnectedAt string    `json:"connected_at"`
	Writes7d    int       `json:"writes_7d"`
	Last7Days   statsJSON `json:"last_7_days"`
}

type serviceAccountJSON struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Present    bool       `json:"present"`
	Presence   string     `json:"presence"`
	LastSeenAt *string    `json:"last_seen_at"`
	Last7Days  *statsJSON `json:"last_7_days"`
}

type overviewJSON struct {
	ObserveAgent   *observeJSON `json:"observe_agent"`
	DefaultAgentID *string      `json:"default_agent_id"`
	Listing
}

type connectedListJSON struct {
	Connected []connectedJSON `json:"connected"`
	httpapi.Page
}

type serviceAccountListJSON struct {
	ServiceAccounts []serviceAccountJSON `json:"service_accounts"`
	httpapi.Page
}

func NewHandler(database *db.DB, observe Observe, logger *slog.Logger) *Handler {
	return &Handler{db: database, observe: observe, logger: logger, reads: audit.NewRepeats(), settings: workspacesettings.New(database, logger, nil)}
}

func (h *Handler) Register(api auth.Routes) {
	api.GET("/agents", auth.RoleViewer, h.list)
	api.GET("/agents/connected", auth.RoleViewer, requireSession, h.listConnected)
	api.GET("/agents/service-accounts", auth.RoleViewer, requireSession, h.listServiceAccounts)
	api.GET("/agents/runs", auth.RoleViewer, requireSession, h.runs)
	api.GET("/agents/working", auth.RoleViewer, requireSession, h.working)
}

func requireSession(c *gin.Context) {
	if httpapi.Caller(c).Kind != auth.KindUser {
		httpapi.AbortError(c, http.StatusForbidden, "user_session_required", sessionMessage)
		return
	}
	c.Next()
}

func (h *Handler) list(c *gin.Context) {
	filter, window, ok := parseListQuery(c)
	if !ok {
		return
	}
	caller := httpapi.Caller(c)
	ctx := c.Request.Context()
	if !h.chooseFor(c, caller, &filter) {
		return
	}
	body, err := h.overview(ctx, caller, filter, window)
	if err != nil {
		if clientgone.Handle(c, h.logger, "list agents", err) {
			return
		}
		h.logger.ErrorContext(ctx, "list agents", logattrs.Failure("internal", err, slog.String("actor_id", caller.ID))...)
		httpapi.AbortError(c, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	c.JSON(http.StatusOK, body)
}

func (h *Handler) chooseFor(c *gin.Context, caller auth.Principal, f *Filter) bool {
	rawSubject, hasSubject := c.GetQuery("subject")
	rawPurpose, hasPurpose := c.GetQuery("purpose")
	if !hasPurpose {
		if hasSubject {
			httpapi.AbortText(c, http.StatusBadRequest, "invalid_request", ErrSubjectAlone)
			return false
		}
		return true
	}
	var subject *Subject
	if hasSubject {
		parsed, err := ParseSubject(rawSubject)
		if err != nil {
			httpapi.AbortText(c, http.StatusBadRequest, "invalid_request", err)
			return false
		}
		subject = &parsed
	}
	ctx := c.Request.Context()
	choice, err := h.Choice(ctx, caller, subject, Purpose(rawPurpose))
	switch {
	case errors.Is(err, ErrBadPurpose):
		httpapi.AbortText(c, http.StatusBadRequest, "invalid_request", err)
		return false
	case errors.Is(err, ErrNoSubject):
		httpapi.AbortError(c, http.StatusNotFound, "not_found", "subject not found")
		return false
	case err != nil:
		if clientgone.Handle(c, h.logger, "choose agents", err) {
			return false
		}
		h.logger.ErrorContext(ctx, "choose agents", logattrs.Failure("internal", err, slog.String("actor_id", caller.ID))...)
		httpapi.AbortError(c, http.StatusInternalServerError, "internal", "internal error")
		return false
	}
	f.Choice = &choice
	return true
}

func parseListQuery(c *gin.Context) (Filter, httpapi.OffsetPage, bool) {
	f := Filter{Kind: c.Query("kind"), State: c.Query("state")}
	if raw, present := c.GetQuery("q"); present {
		q, err := revisions.CheckQuery(raw)
		if err != nil {
			httpapi.AbortText(c, http.StatusBadRequest, "invalid_request", err)
			return f, httpapi.OffsetPage{}, false
		}
		f.Query = q
	}
	if !f.valid() {
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", "kind must be one of "+strings.Join(Kinds, ", ")+" and state one of "+strings.Join(States, ", "))
		return f, httpapi.OffsetPage{}, false
	}
	if raw := c.Query("owner"); raw != "" {
		owner, err := db.ParseUUID(raw)
		if err != nil {
			httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", "owner must be a uuid")
			return f, httpapi.OffsetPage{}, false
		}
		f.Owner = owner
	}
	window, ok := httpapi.OffsetPageParams(c, defaultListLimit)
	return f, window, ok
}

func (h *Handler) overview(ctx context.Context, caller auth.Principal, filter Filter, window httpapi.OffsetPage) (overviewJSON, error) {
	var out overviewJSON
	var err error
	if caller.Kind == auth.KindUser {
		if out.ObserveAgent, err = h.observeAgent(ctx, caller); err != nil {
			return overviewJSON{}, err
		}
	}
	if out.Listing, err = h.List(ctx, caller, filter, window); err != nil {
		return overviewJSON{}, err
	}
	if out.DefaultAgentID, err = h.defaultAgent(ctx, filter.Choice); err != nil {
		return overviewJSON{}, err
	}
	return out, nil
}

func (h *Handler) observeAgent(ctx context.Context, caller auth.Principal) (*observeJSON, error) {
	userID, err := db.ParseUUID(caller.ID)
	if err != nil {
		return nil, fmt.Errorf("caller id: %w", err)
	}
	observeScope := dbsqlc.AgentRunStatsParams{AssignedKind: "builtin", RequestedBy: userID}
	out := &observeJSON{
		Enabled:  h.observe.Enabled != nil && h.observe.Enabled(ctx),
		Provider: httpapi.OptionalString(h.observe.Provider),
		Model:    httpapi.OptionalString(h.observe.Model),
		Runtime:  runtimeSidecar,
		Scope:    scopeYou,
	}
	if caller.Role.AtLeast(auth.RoleAdmin) {
		observeScope.RequestedBy = pgtype.UUID{}
		out.Scope = scopeWorkspace
	}
	if out.Last7Days, err = h.stats(ctx, observeScope); err != nil {
		return nil, err
	}
	return out, nil
}

func (h *Handler) listConnected(c *gin.Context) {
	window, ok := httpapi.OffsetPageParams(c, httpapi.MaxPageLimit)
	if !ok {
		return
	}
	caller := httpapi.Caller(c)
	ctx := c.Request.Context()
	body, err := h.connected(ctx, caller, window)
	if err != nil {
		if clientgone.Handle(c, h.logger, "list connected agents", err) {
			return
		}
		h.logger.ErrorContext(ctx, "list connected agents", logattrs.Failure("internal", err, slog.String("actor_id", caller.ID))...)
		httpapi.AbortError(c, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	c.JSON(http.StatusOK, body)
}

func (h *Handler) connected(ctx context.Context, caller auth.Principal, window httpapi.OffsetPage) (connectedListJSON, error) {
	userID, err := db.ParseUUID(caller.ID)
	if err != nil {
		return connectedListJSON{}, fmt.Errorf("caller id: %w", err)
	}
	q := h.db.Queries()
	limit, offset := window.SQL()
	grants, err := q.ConnectedGrantsOf(ctx, dbsqlc.ConnectedGrantsOfParams{UserID: userID, Lim: limit, RowOffset: offset})
	if err != nil {
		return connectedListJSON{}, fmt.Errorf("list connected grants: %w", err)
	}
	total, err := q.CountUserOAuthGrants(ctx, dbsqlc.CountUserOAuthGrantsParams{UserID: userID})
	if err != nil {
		return connectedListJSON{}, fmt.Errorf("count connected grants: %w", err)
	}
	out := connectedListJSON{Connected: []connectedJSON{}, Page: window.Page(int(total))}
	for _, g := range grants {
		stats, err := h.stats(ctx, dbsqlc.AgentRunStatsParams{AssignedKind: "grant", AssignedID: g.ID})
		if err != nil {
			return connectedListJSON{}, err
		}
		state, seen := presenceOf(g.WorkerSeenAt, g.WorkerWorking, g.CheckedAt)
		out.Connected = append(out.Connected, connectedJSON{
			GrantID:     g.ID.String(),
			ClientName:  cmp.Or(actor.ClientName(g.ClientName.String), anonymousName),
			Mode:        string(grantmode.Parse(g.Mode)),
			Present:     state != presence.Offline,
			Presence:    string(state),
			LastSeenAt:  seen,
			ConnectedAt: httpapi.FormatTime(g.CreatedAt.Time),
			Writes7d:    int(g.Writes7d),
			Last7Days:   stats,
		})
	}
	return out, nil
}

func (h *Handler) listServiceAccounts(c *gin.Context) {
	window, ok := httpapi.OffsetPageParams(c, httpapi.MaxPageLimit)
	if !ok {
		return
	}
	caller := httpapi.Caller(c)
	ctx := c.Request.Context()
	body, err := h.serviceAccounts(ctx, caller, window)
	if err != nil {
		if clientgone.Handle(c, h.logger, "list run-taking service accounts", err) {
			return
		}
		h.logger.ErrorContext(ctx, "list run-taking service accounts", logattrs.Failure("internal", err, slog.String("actor_id", caller.ID))...)
		httpapi.AbortError(c, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	c.JSON(http.StatusOK, body)
}

func (h *Handler) serviceAccounts(ctx context.Context, caller auth.Principal, window httpapi.OffsetPage) (serviceAccountListJSON, error) {
	q := h.db.Queries()
	limit, offset := window.SQL()
	accounts, err := q.RunTakingServiceAccounts(ctx, dbsqlc.RunTakingServiceAccountsParams{Lim: limit, RowOffset: offset})
	if err != nil {
		return serviceAccountListJSON{}, fmt.Errorf("list run-taking service accounts: %w", err)
	}
	total, err := q.CountRunTakingServiceAccounts(ctx)
	if err != nil {
		return serviceAccountListJSON{}, fmt.Errorf("count run-taking service accounts: %w", err)
	}
	admin := caller.Role.AtLeast(auth.RoleAdmin)
	out := serviceAccountListJSON{ServiceAccounts: []serviceAccountJSON{}, Page: window.Page(int(total))}
	for _, a := range accounts {
		state, seen := presenceOf(a.WorkerSeenAt, a.WorkerWorking, a.CheckedAt)
		item := serviceAccountJSON{ID: a.ID.String(), Name: a.Name, Present: state != presence.Offline, Presence: string(state), LastSeenAt: seen}
		if admin {
			stats, err := h.stats(ctx, dbsqlc.AgentRunStatsParams{AssignedKind: "service_account", AssignedID: a.ID})
			if err != nil {
				return serviceAccountListJSON{}, err
			}
			item.Last7Days = &stats
		}
		out.ServiceAccounts = append(out.ServiceAccounts, item)
	}
	return out, nil
}

func (h *Handler) stats(ctx context.Context, params dbsqlc.AgentRunStatsParams) (statsJSON, error) {
	row, err := h.db.Queries().AgentRunStats(ctx, params)
	if err != nil {
		return statsJSON{}, fmt.Errorf("read run stats: %w", err)
	}
	out := statsJSON{Runs: int(row.Runs), Failed: int(row.Failed), UnpricedRuns: int(row.Unpriced)}
	if row.Priced > 0 || row.Unpriced == 0 {
		out.CostUSD = &row.CostUsd
	}
	if row.Started > 0 {
		out.MedianQueueWaitSeconds = &row.MedianQueueWaitSeconds
	}
	return out, nil
}

func presenceOf(seenAt pgtype.Timestamptz, working bool, checkedAt pgtype.Timestamptz) (presence.State, *string) {
	state := presence.Of(seenAt.Time, seenAt.Valid, working, checkedAt.Time)
	if !seenAt.Valid {
		return state, nil
	}
	seen := httpapi.FormatTime(seenAt.Time)
	return state, &seen
}
