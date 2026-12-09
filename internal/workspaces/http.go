package workspaces

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/clientgone"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const (
	maxBodyBytes     = 1 << 10
	defaultListLimit = 100
)

var (
	errDeleting           = errors.New("the workspace is being deleted")
	errLastWorkspaceAdmin = errors.New("this is the workspace's last active Admin; make someone else an Admin first")
)

type Handler struct {
	service *Service
	auth    *auth.Service
	db      *db.DB
	logger  *slog.Logger
}

func NewHandler(service *Service, authService *auth.Service, database *db.DB, logger *slog.Logger) *Handler {
	return &Handler{service: service, auth: authService, db: database, logger: logger}
}

func (h *Handler) Register(api auth.Routes) {
	g := api.Group("/workspaces")
	g.GET("", auth.RoleInstallAdmin, h.list)
	g.POST("", auth.RoleInstallAdmin, h.create)
	g.PATCH("/:id", auth.RoleInstallAdmin, h.update)
	g.DELETE("/:id", auth.RoleInstallAdmin, h.delete)
	g.GET("/:id/members", auth.RoleInstallAdmin, h.listMembers)
	g.PUT("/:id/members/:user_id", auth.RoleInstallAdmin, h.setMember)
	g.DELETE("/:id/members/:user_id", auth.RoleInstallAdmin, h.removeMember)
	api.PUT("/install-admins/:user_id", auth.RoleInstallAdmin, h.grantInstallAdmin)
	api.DELETE("/install-admins/:user_id", auth.RoleInstallAdmin, h.revokeInstallAdmin)
	api.GET("/install/users", auth.RoleInstallAdmin, h.listInstallUsers)
	api.DELETE("/users/:id/membership", auth.RoleAdmin, auth.RequireUser, h.removeMembership)
}

type workspaceJSON struct {
	ID             string   `json:"id"`
	Slug           string   `json:"slug"`
	Name           string   `json:"name"`
	State          State    `json:"state"`
	First          bool     `json:"first"`
	MemberCount    int      `json:"member_count"`
	CreatedAt      string   `json:"created_at"`
	StateChangedAt string   `json:"state_changed_at"`
	AllowedActions []Action `json:"allowed_actions"`
}

type workspaceListJSON struct {
	Workspaces []workspaceJSON `json:"workspaces"`
	httpapi.Page
}

func newWorkspaceJSON(row dbsqlc.ListWorkspacesForAdminRow) workspaceJSON {
	first := workspace.Workspace{ID: row.ID.Bytes} == workspace.Default()
	return workspaceJSON{
		ID:             row.ID.String(),
		Slug:           row.Slug,
		Name:           row.Name,
		State:          State(row.State),
		First:          first,
		MemberCount:    int(row.MemberCount),
		CreatedAt:      httpapi.FormatTime(row.CreatedAt.Time),
		StateChangedAt: httpapi.FormatTime(row.StateChangedAt.Time),
		AllowedActions: AllowedActions(State(row.State), first),
	}
}

func AllowedActions(state State, first bool) []Action {
	allowed := Machine.Allowed(state, func(who lifecycle.Who) bool { return who == lifecycle.InstallAdmin })
	if first {
		allowed = slices.DeleteFunc(allowed, func(a Action) bool { return a == ActionSuspend || a == ActionDelete })
	}
	if allowed == nil {
		return []Action{}
	}
	return allowed
}

func (h *Handler) list(c *gin.Context) {
	window, ok := httpapi.OffsetPageParams(c, httpapi.MaxPageLimit)
	if !ok {
		return
	}
	rows, total, err := h.service.Page(c.Request.Context(), window)
	if err != nil {
		h.fail(c, "list workspaces", err)
		return
	}
	out := workspaceListJSON{Workspaces: make([]workspaceJSON, 0, len(rows)), Page: window.Page(total)}
	for _, row := range rows {
		out.Workspaces = append(out.Workspaces, newWorkspaceJSON(row))
	}
	c.JSON(http.StatusOK, out)
}

type createRequest struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func (h *Handler) create(c *gin.Context) {
	var req createRequest
	if !httpapi.DecodeBody(c, &req, maxBodyBytes) {
		return
	}
	w, err := h.service.Create(c.Request.Context(), httpapi.Caller(c), req.Slug, req.Name)
	if !h.answered(c, err, "create a workspace") {
		h.respond(c, http.StatusCreated, w.ID)
	}
}

type updateRequest struct {
	Name  *string `json:"name"`
	State *State  `json:"state"`
}

func (h *Handler) update(c *gin.Context) {
	id, ok := workspaceParam(c)
	if !ok {
		return
	}
	var req updateRequest
	if !httpapi.DecodeBody(c, &req, maxBodyBytes) {
		return
	}
	if req.State != nil && *req.State != StateActive && *req.State != StateSuspended {
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", ErrInvalidState.Error())
		return
	}
	err := h.service.Update(c.Request.Context(), httpapi.Caller(c), id, Change(req))
	if !h.answered(c, err, "update a workspace") {
		h.respond(c, http.StatusOK, id)
	}
}

func (h *Handler) delete(c *gin.Context) {
	id, ok := workspaceParam(c)
	if !ok {
		return
	}
	err := h.service.Delete(c.Request.Context(), httpapi.Caller(c), id)
	if !h.answered(c, err, "delete a workspace") {
		h.respond(c, http.StatusOK, id)
	}
}

func (h *Handler) respond(c *gin.Context, status int, id uuid.UUID) {
	row, err := h.service.Get(c.Request.Context(), id)
	if err != nil {
		h.answered(c, err, "read a workspace")
		return
	}
	c.JSON(status, newWorkspaceJSON(row))
}

func (h *Handler) answered(c *gin.Context, err error, action string) bool {
	var refused *lifecycle.Refusal
	var locked *auth.RoleLockedError
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrInvalidSlug), errors.Is(err, ErrInvalidName):
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", err.Error())
	case errors.Is(err, ErrNotFound):
		httpapi.AbortError(c, http.StatusNotFound, "not_found", "workspace not found")
	case errors.Is(err, auth.ErrNoUser):
		httpapi.AbortError(c, http.StatusNotFound, "not_found", "user not found")
	case errors.Is(err, ErrSlugTaken):
		httpapi.AbortError(c, http.StatusConflict, "slug_taken", err.Error())
	case errors.Is(err, ErrFirstWorkspace):
		httpapi.AbortError(c, http.StatusConflict, "first_workspace", err.Error())
	case errors.Is(err, errDeleting):
		httpapi.AbortError(c, http.StatusConflict, "workspace_deleting", err.Error())
	case errors.Is(err, errLastWorkspaceAdmin):
		httpapi.AbortError(c, http.StatusConflict, "last_admin", err.Error())
	case errors.As(err, &locked):
		httpapi.AbortError(c, http.StatusConflict, "role_locked", lockedMessage(locked.Source))
	case errors.Is(err, auth.ErrLastAdmin):
		httpapi.AbortError(c, http.StatusConflict, "last_admin", "at least one install Admin must remain")
	case errors.As(err, &refused):
		lifecycle.AbortRefusal(c, refused)
	default:
		h.fail(c, action, err)
	}
	return true
}

func lockedMessage(source auth.RoleSource) string {
	switch source {
	case auth.SourceAdminEmails:
		return "this comes from SLASHOBSERVE_ADMIN_EMAILS and cannot be changed here"
	case auth.SourceFirstUser:
		return "this comes from being the first person to sign in and cannot be changed here"
	}
	return "this role comes from an identity provider group and cannot be changed here"
}

func workspaceParam(c *gin.Context) (uuid.UUID, bool) {
	id, ok := httpapi.UUIDParam(c, "id")
	return uuid.UUID(id.Bytes), ok
}

func (h *Handler) fail(c *gin.Context, action string, err error) {
	if clientgone.Handle(c, h.logger, action, err) {
		return
	}
	h.logger.ErrorContext(c.Request.Context(), action, logattrs.Failure("internal", err, slog.String("actor_id", httpapi.Caller(c).ID))...)
	httpapi.AbortError(c, http.StatusInternalServerError, "internal", "internal error")
}

type memberJSON struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Email        string  `json:"email"`
	Role         string  `json:"role"`
	RoleSource   string  `json:"role_source"`
	RoleGroup    *string `json:"role_group"`
	RoleLocked   bool    `json:"role_locked"`
	State        string  `json:"state"`
	InstallAdmin bool    `json:"install_admin"`
	JoinedAt     string  `json:"joined_at"`
}

type memberListJSON struct {
	Members []memberJSON `json:"members"`
	httpapi.Page
}

func newMemberJSON(row dbsqlc.ListWorkspaceMembersRow) memberJSON {
	m := memberJSON{
		ID:           row.ID.String(),
		Name:         row.Name,
		Email:        row.Email,
		Role:         row.Role,
		RoleSource:   row.RoleSource,
		RoleLocked:   auth.RoleSource(row.RoleSource).Locked(),
		State:        personState(row.DeactivatedAt),
		InstallAdmin: row.InstallAdminSource.Valid,
		JoinedAt:     httpapi.FormatTime(row.CreatedAt.Time),
	}
	if row.RoleGroup.Valid {
		m.RoleGroup = &row.RoleGroup.String
	}
	return m
}

func personState(deactivatedAt pgtype.Timestamptz) string {
	if deactivatedAt.Valid {
		return "deactivated"
	}
	return "active"
}

type target struct {
	ctx  context.Context
	slug string
}

func (h *Handler) inWorkspace(c *gin.Context) (target, bool) {
	id, ok := workspaceParam(c)
	if !ok {
		return target{}, false
	}
	row, err := h.service.Get(c.Request.Context(), id)
	if h.answered(c, err, "read a workspace") {
		return target{}, false
	}
	return target{ctx: workspace.With(c.Request.Context(), workspace.Workspace{ID: id}), slug: row.Slug}, true
}

func (h *Handler) changeMembers(in target, fn func(*dbsqlc.Queries) error) error {
	err := h.db.InTx(in.ctx, func(q *dbsqlc.Queries) error {
		state, err := q.LockOwnWorkspaceState(in.ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if State(state) == StateDeleting {
			return errDeleting
		}
		return fn(q)
	})
	if errors.Is(err, auth.ErrLastAdmin) {
		return errLastWorkspaceAdmin
	}
	return err
}

func (h *Handler) listMembers(c *gin.Context) {
	page, ok := httpapi.PageParams(c, defaultListLimit)
	if !ok {
		return
	}
	after, ok := httpapi.DecodeTimeCursor(page.Cursor)
	if !ok {
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", "invalid cursor")
		return
	}
	in, ok := h.inWorkspace(c)
	if !ok {
		return
	}
	ctx := in.ctx
	params := dbsqlc.ListWorkspaceMembersParams{RowLimit: httpapi.Int32(page.Limit + 1), RowOffset: httpapi.Int32(page.Offset)}
	if after != nil {
		params.CursorCreatedAt = pgtype.Timestamptz{Time: after.Time, Valid: true}
		params.CursorID = after.ID
	}
	var rows []dbsqlc.ListWorkspaceMembersRow
	var total int32
	err := h.db.InTx(ctx, func(q *dbsqlc.Queries) (err error) {
		if rows, err = q.ListWorkspaceMembers(ctx, params); err != nil {
			return err
		}
		total, err = q.CountWorkspaceMembers(ctx)
		return err
	})
	if err != nil {
		h.fail(c, "list workspace members", err)
		return
	}
	next := ""
	if len(rows) > page.Limit {
		rows = rows[:page.Limit]
		last := rows[page.Limit-1]
		next = httpapi.EncodeTimeCursor(last.CreatedAt.Time, last.ID.String())
	}
	out := memberListJSON{Members: []memberJSON{}, Page: httpapi.NewPage(next, int(total))}
	for _, row := range rows {
		out.Members = append(out.Members, newMemberJSON(row))
	}
	c.JSON(http.StatusOK, out)
}

type memberRequest struct {
	Role string `json:"role"`
}

func (h *Handler) setMember(c *gin.Context) {
	userID, ok := httpapi.UUIDParam(c, "user_id")
	if !ok {
		return
	}
	var req memberRequest
	if !httpapi.DecodeBody(c, &req, maxBodyBytes) {
		return
	}
	role, ok := auth.ParseRole(req.Role)
	if !ok {
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", "role must be admin, editor, commenter or viewer")
		return
	}
	in, ok := h.inWorkspace(c)
	if !ok {
		return
	}
	ctx, caller := in.ctx, httpapi.Caller(c)
	var member dbsqlc.GetWorkspaceMemberRow
	err := h.changeMembers(in, func(q *dbsqlc.Queries) error {
		change, err := h.auth.SetMember(ctx, q, caller, in.slug, userID, role)
		if err != nil {
			return err
		}
		if member, err = q.GetWorkspaceMember(ctx, userID); err != nil {
			return err
		}
		action := audit.Action("member.set_role")
		if change.Added {
			action = "member.add"
		}
		return recordMember(ctx, q, in, action, userID, change.Name, map[string]any{"role": string(change.To), "from_role": string(change.From)})
	})
	if h.answered(c, err, "set a workspace member") {
		return
	}
	c.JSON(http.StatusOK, newMemberJSON(dbsqlc.ListWorkspaceMembersRow(member)))
}

func (h *Handler) removeMember(c *gin.Context) {
	h.remove(c, "user_id", h.inWorkspace)
}

func (h *Handler) removeMembership(c *gin.Context) {
	h.remove(c, "id", h.requestWorkspace)
}

func (h *Handler) requestWorkspace(c *gin.Context) (target, bool) {
	ctx := c.Request.Context()
	w, _ := workspace.From(ctx)
	row, err := h.service.Get(ctx, w.ID)
	if h.answered(c, err, "read a workspace") {
		return target{}, false
	}
	return target{ctx: ctx, slug: row.Slug}, true
}

func (h *Handler) remove(c *gin.Context, userParam string, where func(*gin.Context) (target, bool)) {
	userID, ok := httpapi.UUIDParam(c, userParam)
	if !ok {
		return
	}
	in, ok := where(c)
	if !ok {
		return
	}
	ctx, caller := in.ctx, httpapi.Caller(c)
	err := h.changeMembers(in, func(q *dbsqlc.Queries) error {
		removed, err := h.auth.RemoveMember(ctx, q, caller, userID)
		if err != nil {
			return err
		}
		return recordMember(ctx, q, in, "member.remove", userID, removed.Name, map[string]any{"from_role": string(removed.Role), "teams": removed.Teams, "grants": removed.Grants, "folder_grants": removed.Folders})
	})
	if h.answered(c, err, "remove a workspace member") {
		return
	}
	c.Status(http.StatusNoContent)
}

func recordMember(ctx context.Context, q *dbsqlc.Queries, in target, action audit.Action, userID pgtype.UUID, name string, data map[string]any) error {
	w, _ := workspace.From(ctx)
	data["user_id"], data["user_name"] = userID.String(), name
	return audit.Record(ctx, q, audit.Event{Action: action, Target: audit.Target{Kind: "workspace", ID: w.ID.String(), Name: in.slug}, Data: data})
}

func (h *Handler) grantInstallAdmin(c *gin.Context) {
	h.installAdmin(c, "install_admin.grant", h.auth.GrantInstallAdmin)
}

func (h *Handler) revokeInstallAdmin(c *gin.Context) {
	h.installAdmin(c, "install_admin.revoke", h.auth.RevokeInstallAdmin)
}

func (h *Handler) installAdmin(c *gin.Context, action audit.Action, change func(context.Context, *dbsqlc.Queries, pgtype.UUID) (string, bool, error)) {
	userID, ok := httpapi.UUIDParam(c, "user_id")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	err := h.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) error {
		name, changed, err := change(ctx, q, userID)
		if err != nil || !changed {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Action: action, Target: audit.Target{Kind: "user", ID: userID.String(), Name: name}, Data: map[string]any{"user_id": userID.String(), "user_name": name}})
	})
	if h.answered(c, err, string(action)) {
		return
	}
	c.Status(http.StatusNoContent)
}

type installUserJSON struct {
	ID                 string  `json:"id"`
	Name               string  `json:"name"`
	Email              string  `json:"email"`
	State              string  `json:"state"`
	InstallAdmin       bool    `json:"install_admin"`
	InstallAdminSource *string `json:"install_admin_source"`
	WorkspaceCount     int     `json:"workspace_count"`
	CreatedAt          string  `json:"created_at"`
}

type installUserListJSON struct {
	Users []installUserJSON `json:"users"`
	httpapi.Page
}

func (h *Handler) listInstallUsers(c *gin.Context) {
	page, ok := httpapi.PageParams(c, defaultListLimit)
	if !ok {
		return
	}
	after, ok := httpapi.DecodeTimeCursor(page.Cursor)
	if !ok {
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", "invalid cursor")
		return
	}
	params := dbsqlc.ListInstallUsersParams{RowLimit: httpapi.Int32(page.Limit + 1), RowOffset: httpapi.Int32(page.Offset)}
	if after != nil {
		params.CursorCreatedAt = pgtype.Timestamptz{Time: after.Time, Valid: true}
		params.CursorID = after.ID
	}
	ctx := c.Request.Context()
	var rows []dbsqlc.ListInstallUsersRow
	var total int32
	err := h.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		if rows, err = q.ListInstallUsers(ctx, params); err != nil {
			return err
		}
		total, err = q.CountInstallUsers(ctx)
		return err
	})
	if err != nil {
		h.fail(c, "list install users", err)
		return
	}
	next := ""
	if len(rows) > page.Limit {
		rows = rows[:page.Limit]
		last := rows[page.Limit-1]
		next = httpapi.EncodeTimeCursor(last.CreatedAt.Time, last.ID.String())
	}
	out := installUserListJSON{Users: []installUserJSON{}, Page: httpapi.NewPage(next, int(total))}
	for _, row := range rows {
		u := installUserJSON{
			ID:             row.ID.String(),
			Name:           row.Name,
			Email:          row.Email,
			State:          personState(row.DeactivatedAt),
			InstallAdmin:   row.InstallAdminSource.Valid,
			WorkspaceCount: int(row.WorkspaceCount),
			CreatedAt:      httpapi.FormatTime(row.CreatedAt.Time),
		}
		if row.InstallAdminSource.Valid {
			u.InstallAdminSource = &row.InstallAdminSource.String
		}
		out.Users = append(out.Users, u)
	}
	c.JSON(http.StatusOK, out)
}
