package workspaces

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func init() { gin.SetMode(gin.TestMode) }

const first = "00000000-0000-0000-0000-000000000001"

func TestAllowedActionsKeepTheFirstWorkspaceActive(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		state State
		first bool
		want  []Action
	}{
		{StateActive, false, []Action{ActionRename, ActionSuspend, ActionDelete}},
		{StateSuspended, false, []Action{ActionRename, ActionResume, ActionDelete}},
		{StateDeleting, false, []Action{}},
		{StateActive, true, []Action{ActionRename}},
	} {
		if got := AllowedActions(c.state, c.first); !slices.Equal(got, c.want) || got == nil {
			t.Errorf("AllowedActions(%s, first=%v) = %#v, want %v", c.state, c.first, got, c.want)
		}
	}
}

type api struct {
	env
	router      *gin.Engine
	root        string
	authService *auth.Service
}

func newAPI(t *testing.T) api {
	t.Helper()
	e := newEnv(t)
	authService, err := auth.New(auth.Config{PublicURL: &url.URL{Scheme: "http", Host: "so.test"}, IssuerURL: "http://idp.test", Multi: true}, e.d.Queries(), e.svc.logger)
	if err != nil {
		t.Fatal(err)
	}
	authService.RecordChanges(e.d.DB, activity.AuthChanges{})
	a := api{env: e, authService: authService}
	a.root = a.person("root")
	e.d.Exec(t, `UPDATE users SET install_admin_source = 'manual' WHERE id = $1`, a.root)
	caller := auth.Principal{Kind: auth.KindUser, ID: a.root, Name: "root", InstallAdmin: true}
	a.router = gin.New()
	g := a.router.Group("/api/v1", func(c *gin.Context) {
		c.Request = c.Request.WithContext(auth.WithPrincipal(c.Request.Context(), caller))
		c.Next()
	})
	NewHandler(e.svc, authService, e.d.DB, e.svc.logger).Register(auth.NewRoutes(g))
	return a
}

func (a api) person(name string) string {
	a.t.Helper()
	return a.one(`WITH u AS (INSERT INTO users (oidc_issuer, oidc_subject, email, name, role) VALUES ('https://idp', $1, $1 || '@example.com', $1, 'viewer') RETURNING id), m AS (INSERT INTO workspace_members (workspace_id, user_id, role) SELECT $2, id, 'viewer' FROM u) SELECT id::text FROM u`, name, first)
}

func (a api) do(method, path, body string) (int, map[string]any) {
	a.t.Helper()
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(a.t.Context(), method, "/api/v1"+path, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	a.router.ServeHTTP(w, r)
	var out map[string]any
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			a.t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
		}
	}
	return w.Code, out
}

func (a api) expect(method, path, body string, status int, code string) map[string]any {
	a.t.Helper()
	got, out := a.do(method, path, body)
	var wantCode any
	if code != "" {
		wantCode = code
	}
	if got != status || out["code"] != wantCode {
		a.t.Fatalf("%s %s %s = %d %v, want %d %s", method, path, body, got, out, status, code)
	}
	return out
}

func TestInstallAdminsCreateRenameSuspendAndDeleteWorkspaces(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	created := a.expect(http.MethodPost, "/workspaces", `{"slug":"payments","name":" Payments "}`, http.StatusCreated, "")
	if created["slug"] != "payments" || created["name"] != "Payments" || created["state"] != "active" || created["first"] != false || created["member_count"] != 0.0 {
		t.Errorf("created = %v", created)
	}
	id := created["id"].(string)
	a.expect(http.MethodPost, "/workspaces", `{"slug":"payments","name":"Again"}`, http.StatusConflict, "slug_taken")
	a.expect(http.MethodPost, "/workspaces", `{"slug":"Pay","name":"Pay"}`, http.StatusBadRequest, "invalid_request")

	_, listed := a.do(http.MethodGet, "/workspaces", "")
	all := listed["workspaces"].([]any)
	if len(all) != 2 || all[0].(map[string]any)["first"] != true || all[1].(map[string]any)["id"] != id {
		t.Fatalf("listed = %v", listed)
	}
	if got := all[0].(map[string]any)["allowed_actions"]; !equalJSON(got, []string{"rename"}) {
		t.Errorf("the first workspace allows %v", got)
	}

	changed := a.expect(http.MethodPatch, "/workspaces/"+id, `{"name":"Pay","state":"suspended"}`, http.StatusOK, "")
	if changed["name"] != "Pay" || changed["state"] != "suspended" || !equalJSON(changed["allowed_actions"], []string{"rename", "resume", "delete"}) {
		t.Errorf("changed = %v", changed)
	}
	a.expect(http.MethodPatch, "/workspaces/"+id, `{"state":"suspended"}`, http.StatusOK, "")
	a.expect(http.MethodPatch, "/workspaces/"+id, `{"state":"deleting"}`, http.StatusBadRequest, "invalid_request")
	a.expect(http.MethodPatch, "/workspaces/"+id, `{"state":"active"}`, http.StatusOK, "")

	a.expect(http.MethodPatch, "/workspaces/"+first, `{"state":"suspended"}`, http.StatusConflict, "first_workspace")
	if renamed := a.expect(http.MethodPatch, "/workspaces/"+first, `{"name":"Main"}`, http.StatusOK, ""); renamed["name"] != "Main" || renamed["state"] != "active" {
		t.Errorf("renamed first = %v", renamed)
	}
	a.expect(http.MethodDelete, "/workspaces/"+first, "", http.StatusConflict, "first_workspace")

	if deleted := a.expect(http.MethodDelete, "/workspaces/"+id, "", http.StatusOK, ""); deleted["state"] != "deleting" || !equalJSON(deleted["allowed_actions"], []string{}) {
		t.Errorf("deleted = %v", deleted)
	}
	a.expect(http.MethodDelete, "/workspaces/"+id, "", http.StatusConflict, "invalid_transition")
	a.expect(http.MethodPatch, "/workspaces/"+id, `{"name":"Late"}`, http.StatusConflict, "invalid_transition")
	a.expect(http.MethodPatch, "/workspaces/"+uuid.NewString(), `{"name":"Nobody"}`, http.StatusNotFound, "not_found")
	if got := a.one(`SELECT name FROM workspaces WHERE id = $1`, id); got != "Pay" {
		t.Errorf("a deleting workspace was renamed to %s", got)
	}
}

func TestRemovingAMemberTakesTheirTeamsFolderGrantsAndConnectionsInThatWorkspaceOnly(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, err := a.svc.Create(t.Context(), admin, "payments", "Payments")
	if err != nil {
		t.Fatal(err)
	}
	pay := w.ID.String()
	pat := a.person("pat")
	members := "/workspaces/" + pay + "/members/"

	added := a.expect(http.MethodPut, members+pat, `{"role":"editor"}`, http.StatusOK, "")
	if added["role"] != "editor" || added["role_source"] != "manual" || added["role_locked"] != false {
		t.Errorf("added = %v", added)
	}
	a.expect(http.MethodPut, members+pat, `{"role":"viewer"}`, http.StatusOK, "")
	a.expect(http.MethodPut, members+pat, `{"role":"owner"}`, http.StatusBadRequest, "invalid_request")
	a.expect(http.MethodPut, members+uuid.NewString(), `{"role":"viewer"}`, http.StatusNotFound, "not_found")
	for action, want := range map[string]string{"member.add": "editor", "member.set_role": "viewer"} {
		events := a.d.AuditEvents(t, action)
		if len(events) != 1 || events[0].TargetID != pay || events[0].Data["user_id"] != pat || events[0].Data["role"] != want {
			t.Errorf("%s events = %+v", action, events)
		}
	}

	for _, ws := range []string{first, pay} {
		team := a.one(`INSERT INTO teams (workspace_id, name, created_by_name) VALUES ($1, 'oncall', 'root') RETURNING id::text`, ws)
		a.d.Exec(t, `INSERT INTO team_members (workspace_id, team_id, user_id) VALUES ($1, $2, $3)`, ws, team, pat)
		folder := a.one(`INSERT INTO folders (workspace_id, title) VALUES ($1, 'Shared') RETURNING id::text`, ws)
		a.d.Exec(t, `INSERT INTO folder_permissions (workspace_id, folder_id, user_id, level) VALUES ($1, $2, $3, 'edit')`, ws, folder, pat)
		client := a.one(`INSERT INTO oauth_clients (name, redirect_uris) VALUES ($1, '{http://127.0.0.1/cb}') RETURNING id::text`, "agent-"+ws)
		a.d.Exec(t, `INSERT INTO oauth_grants (workspace_id, client_id, user_id, resource, expires_at) VALUES ($1, $2, $3, 'https://so/mcp', now() + interval '1 day')`, ws, client, pat)
	}

	a.expect(http.MethodDelete, members+pat, "", http.StatusNoContent, "")
	held := func(ws string) string {
		return a.one(`SELECT (SELECT count(*) FROM workspace_members WHERE workspace_id = $1 AND user_id = $2) || ':' ||
			(SELECT count(*) FROM team_members WHERE workspace_id = $1 AND user_id = $2) || ':' ||
			(SELECT count(*) FROM folder_permissions WHERE workspace_id = $1 AND user_id = $2) || ':' ||
			(SELECT count(*) FROM oauth_grants WHERE workspace_id = $1 AND user_id = $2 AND revoked_at IS NULL)`, ws, pat)
	}
	if got := held(pay); got != "0:0:0:0" {
		t.Errorf("in the workspace pat keeps membership:teams:folders:grants %s", got)
	}
	if got := held(first); got != "1:1:1:1" {
		t.Errorf("in the first workspace pat keeps %s, want everything", got)
	}
	removed := a.d.AuditEvents(t, "member.remove")
	if len(removed) != 1 || removed[0].Data["from_role"] != "viewer" || removed[0].Data["teams"] != 1.0 || removed[0].Data["grants"] != 1.0 || removed[0].Data["folder_grants"] != 1.0 {
		t.Errorf("member.remove events = %+v", removed)
	}
	a.expect(http.MethodDelete, members+pat, "", http.StatusNotFound, "not_found")

	sam := a.person("sam")
	a.d.Exec(t, `INSERT INTO workspace_members (workspace_id, user_id, role, role_source) VALUES ($1, $2, 'admin', 'admin_emails')`, pay, sam)
	a.expect(http.MethodPut, members+sam, `{"role":"viewer"}`, http.StatusConflict, "role_locked")
	a.expect(http.MethodDelete, members+sam, "", http.StatusConflict, "role_locked")

	a.expect(http.MethodPut, members+pat, `{"role":"viewer"}`, http.StatusOK, "")
	_, page := a.do(http.MethodGet, "/workspaces/"+pay+"/members?limit=1", "")
	next, _ := page["next_cursor"].(string)
	if got := page["members"].([]any); len(got) != 1 || got[0].(map[string]any)["id"] != sam || next == "" || page["total_count"] != 2.0 {
		t.Fatalf("first page = %v", page)
	}
	_, page = a.do(http.MethodGet, "/workspaces/"+pay+"/members?limit=1&cursor="+url.QueryEscape(next), "")
	if got := page["members"].([]any); len(got) != 1 || got[0].(map[string]any)["id"] != pat || page["next_cursor"] != nil || page["total_count"] != 2.0 {
		t.Errorf("second page = %v", page)
	}
	_, page = a.do(http.MethodGet, "/workspaces/"+pay+"/members?limit=1&offset=1", "")
	if got := page["members"].([]any); len(got) != 1 || got[0].(map[string]any)["id"] != pat || page["next_cursor"] != nil || page["total_count"] != 2.0 {
		t.Errorf("an offset page = %v", page)
	}
	a.expect(http.MethodGet, "/workspaces/"+pay+"/members?offset=1&cursor="+url.QueryEscape(next), "", http.StatusBadRequest, "invalid_request")

	a.expect(http.MethodDelete, "/workspaces/"+pay, "", http.StatusOK, "")
	a.expect(http.MethodPut, members+pat, `{"role":"editor"}`, http.StatusConflict, "workspace_deleting")
	a.expect(http.MethodGet, "/workspaces/"+uuid.NewString()+"/members", "", http.StatusNotFound, "not_found")
}

func TestMemberChangesKeepAWorkspaceAdminAndShowInThatWorkspace(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, err := a.svc.Create(t.Context(), admin, "payments", "Payments")
	if err != nil {
		t.Fatal(err)
	}
	pay := w.ID.String()
	pat, sam := a.person("pat"), a.person("sam")
	members := "/workspaces/" + pay + "/members/"

	a.expect(http.MethodPut, members+pat, `{"role":"admin"}`, http.StatusOK, "")
	a.expect(http.MethodPut, members+pat, `{"role":"viewer"}`, http.StatusConflict, "last_admin")
	a.expect(http.MethodDelete, members+pat, "", http.StatusConflict, "last_admin")
	a.expect(http.MethodPut, members+sam, `{"role":"admin"}`, http.StatusOK, "")
	a.expect(http.MethodPut, members+pat, `{"role":"viewer"}`, http.StatusOK, "")
	a.expect(http.MethodDelete, members+sam, "", http.StatusConflict, "last_admin")
	a.expect(http.MethodDelete, members+pat, "", http.StatusNoContent, "")

	inside := func(sql string) string {
		return a.one(`SELECT coalesce(string_agg(x, ' ' ORDER BY seq), '') FROM (`+sql+`) r`, pay)
	}
	if got := inside(`SELECT seq, concat(data->>'from_role', '>', data->>'to_role') AS x FROM activity WHERE workspace_id = $1 AND type = 'user.role_changed'`); got != ">admin >admin admin>viewer viewer>" {
		t.Errorf("activity in the workspace = %q", got)
	}
	if got := inside(`SELECT seq, concat(data->>'from_role', '>', data->>'to_role') AS x FROM audit_events WHERE workspace_id = $1 AND action = 'user.role_change'`); got != ">admin >admin admin>viewer viewer>" {
		t.Errorf("audit in the workspace = %q", got)
	}
	if got := len(a.d.AuditEvents(t, "member.add")) + len(a.d.AuditEvents(t, "member.set_role")) + len(a.d.AuditEvents(t, "member.remove")); got != 4 {
		t.Errorf("member events = %d, want 4", got)
	}

	a.expect(http.MethodDelete, "/workspaces/"+pay, "", http.StatusOK, "")
	a.expect(http.MethodPut, members+pat, `{"role":"viewer"}`, http.StatusConflict, "workspace_deleting")
	a.expect(http.MethodDelete, members+sam, "", http.StatusConflict, "workspace_deleting")
	if got := a.one(`SELECT role FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`, pay, sam); got != "admin" {
		t.Errorf("sam's role in the deleting workspace = %s", got)
	}
}

func TestAWorkspaceAdminRemovesAMemberFromTheirOwnWorkspaceOnly(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, err := a.svc.Create(t.Context(), admin, "payments", "Payments")
	if err != nil {
		t.Fatal(err)
	}
	pay := w.ID.String()
	pat, sam, kim := a.person("pat"), a.person("sam"), a.person("kim")
	members := "/workspaces/" + pay + "/members/"
	a.expect(http.MethodPut, members+pat, `{"role":"admin"}`, http.StatusOK, "")
	a.expect(http.MethodPut, members+sam, `{"role":"viewer"}`, http.StatusOK, "")

	in := func(caller auth.Principal) api {
		router := gin.New()
		g := router.Group("/api/v1", func(c *gin.Context) {
			ctx := workspace.With(auth.WithPrincipal(c.Request.Context(), caller), w)
			c.Request = c.Request.WithContext(ctx)
			c.Next()
		})
		NewHandler(a.svc, a.authService, a.d.DB, a.svc.logger).Register(auth.NewRoutes(g))
		return api{env: a.env, router: router, root: a.root, authService: a.authService}
	}
	patAdmin := in(auth.Principal{Kind: auth.KindUser, ID: pat, Name: "pat", Role: auth.RoleAdmin})
	samViewer := in(auth.Principal{Kind: auth.KindUser, ID: sam, Name: "sam", Role: auth.RoleViewer})
	adminKey := in(auth.Principal{Kind: auth.KindServiceAccount, ID: uuid.NewString(), Name: "ci", Role: auth.RoleAdmin})

	samViewer.expect(http.MethodDelete, "/users/"+pat+"/membership", "", http.StatusForbidden, "forbidden_role")
	adminKey.expect(http.MethodDelete, "/users/"+sam+"/membership", "", http.StatusForbidden, "forbidden")
	patAdmin.expect(http.MethodDelete, "/users/"+kim+"/membership", "", http.StatusNotFound, "not_found")
	patAdmin.expect(http.MethodDelete, "/users/"+pat+"/membership", "", http.StatusConflict, "last_admin")
	patAdmin.expect(http.MethodDelete, "/users/"+sam+"/membership", "", http.StatusNoContent, "")

	if got := a.one(`SELECT (SELECT count(*) FROM workspace_members WHERE workspace_id = $1 AND user_id = $3) || ':' || (SELECT count(*) FROM workspace_members WHERE workspace_id = $2 AND user_id = $3)`, pay, first, sam); got != "0:1" {
		t.Errorf("sam's memberships in payments:first = %s, want 0:1", got)
	}
	removed := a.d.AuditEvents(t, "member.remove")
	if len(removed) != 1 || removed[0].TargetKind != "workspace" || removed[0].TargetID != pay || removed[0].Data["user_id"] != sam || removed[0].Data["from_role"] != "viewer" {
		t.Errorf("member.remove events = %+v", removed)
	}

	locked := a.person("lee")
	a.d.Exec(t, `INSERT INTO workspace_members (workspace_id, user_id, role, role_source) VALUES ($1, $2, 'viewer', 'admin_emails')`, pay, locked)
	patAdmin.expect(http.MethodDelete, "/users/"+locked+"/membership", "", http.StatusConflict, "role_locked")

	a.expect(http.MethodDelete, "/workspaces/"+pay, "", http.StatusOK, "")
	patAdmin.expect(http.MethodDelete, "/users/"+locked+"/membership", "", http.StatusConflict, "workspace_deleting")
}

func TestARefusedMembershipRemovalIsRecordedAgainstTheRequestWorkspace(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	w, err := a.svc.Create(t.Context(), admin, "payments", "Payments")
	if err != nil {
		t.Fatal(err)
	}
	pay := w.ID.String()
	pat, sam := a.person("pat"), a.person("sam")
	members := "/workspaces/" + pay + "/members/"
	a.expect(http.MethodPut, members+pat, `{"role":"admin"}`, http.StatusOK, "")
	a.expect(http.MethodPut, members+sam, `{"role":"viewer"}`, http.StatusOK, "")

	rec := audit.New(audit.Config{DB: a.d.DB, Multi: true})
	mw, err := rec.Middleware()
	if err != nil {
		t.Fatal(err)
	}
	as := func(caller auth.Principal) api {
		router := gin.New()
		router.Use(mw)
		g := router.Group("/api/v1", func(c *gin.Context) {
			c.Request = c.Request.WithContext(workspace.With(auth.WithPrincipal(c.Request.Context(), caller), w))
			c.Next()
		})
		NewHandler(a.svc, a.authService, a.d.DB, a.svc.logger).Register(auth.NewRoutes(g))
		return api{env: a.env, router: router, root: a.root, authService: a.authService}
	}
	as(auth.Principal{Kind: auth.KindUser, ID: sam, Name: "sam", Role: auth.RoleViewer}).expect(http.MethodDelete, "/users/"+pat+"/membership", "", http.StatusForbidden, "forbidden_role")
	as(auth.Principal{Kind: auth.KindUser, ID: pat, Name: "pat", Role: auth.RoleAdmin}).expect(http.MethodDelete, "/users/"+pat+"/membership", "", http.StatusConflict, "last_admin")
	stopped, stop := context.WithCancel(context.Background())
	stop()
	rec.Run(stopped)

	got := a.one(`SELECT coalesce(string_agg(concat_ws(':', outcome, reason, target_kind, target_id), ' ' ORDER BY outcome), '') FROM audit_events WHERE scope = 'install' AND action = 'member.remove'`)
	if want := "denied:forbidden_role:workspace:" + pay + " failed:last_admin:workspace:" + pay; got != want {
		t.Errorf("member.remove in the install trail = %q, want %q", got, want)
	}
}

func TestInstallAdminGrantsAreManualAndTheLastInstallAdminStays(t *testing.T) {
	t.Parallel()
	a := newAPI(t)
	pat := a.person("pat")
	boss := a.person("boss")
	a.d.Exec(t, `UPDATE users SET install_admin_source = 'admin_emails' WHERE id = $1`, boss)

	a.expect(http.MethodPut, "/install-admins/"+pat, "", http.StatusNoContent, "")
	a.expect(http.MethodPut, "/install-admins/"+pat, "", http.StatusNoContent, "")
	if got := a.one(`SELECT install_admin_source FROM users WHERE id = $1`, pat); got != "manual" {
		t.Errorf("granted source = %s", got)
	}
	a.expect(http.MethodDelete, "/install-admins/"+boss, "", http.StatusConflict, "role_locked")
	a.expect(http.MethodDelete, "/install-admins/"+pat, "", http.StatusNoContent, "")
	a.expect(http.MethodDelete, "/install-admins/"+pat, "", http.StatusNoContent, "")
	a.expect(http.MethodPut, "/install-admins/"+uuid.NewString(), "", http.StatusNotFound, "not_found")
	if got := len(a.d.AuditEvents(t, "install_admin.grant")) + len(a.d.AuditEvents(t, "install_admin.revoke")); got != 2 {
		t.Errorf("%d install Admin events, want one grant and one revoke", got)
	}

	a.d.Exec(t, `UPDATE users SET install_admin_source = NULL WHERE id = $1`, boss)
	a.expect(http.MethodDelete, "/install-admins/"+a.root, "", http.StatusConflict, "last_admin")

	_, listed := a.do(http.MethodGet, "/install/users?limit=250", "")
	if listed["total_count"] != float64(len(listed["users"].([]any))) {
		t.Errorf("total_count = %v for %d users", listed["total_count"], len(listed["users"].([]any)))
	}
	_, offsetPage := a.do(http.MethodGet, "/install/users?limit=1&offset=1", "")
	if len(offsetPage["users"].([]any)) != 1 || offsetPage["total_count"] != listed["total_count"] {
		t.Errorf("an offset page = %v", offsetPage)
	}
	a.expect(http.MethodGet, "/install/users?limit=251", "", http.StatusBadRequest, "invalid_request")
	byName := map[string]map[string]any{}
	for _, u := range listed["users"].([]any) {
		byName[u.(map[string]any)["name"].(string)] = u.(map[string]any)
	}
	if root := byName["root"]; root["install_admin"] != true || root["install_admin_source"] != "manual" || root["workspace_count"] != 1.0 || root["state"] != "active" {
		t.Errorf("root = %v", root)
	}
	if pat := byName["pat"]; pat["install_admin"] != false || pat["install_admin_source"] != nil {
		t.Errorf("pat = %v", pat)
	}
}

func equalJSON(got any, want []string) bool {
	list, ok := got.([]any)
	return ok && slices.EqualFunc(list, want, func(v any, w string) bool { return v == w })
}
