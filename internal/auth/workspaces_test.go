package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/opaquetoken"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

type twoWorkspaces struct {
	*env
	log      *changeLog
	payments workspace.Workspace
}

func newTwoWorkspaces(t *testing.T, policy RolePolicy) twoWorkspaces {
	t.Helper()
	payments := workspace.Workspace{ID: uuid.New()}
	served := workspace.NewServed()
	served.Serve(workspace.Default(), "default")
	served.Serve(payments, "payments")
	e := newEnv(t, func(c *Config, _ *fakeIssuer) {
		c.Multi = true
		c.Served = served
		c.RolePolicy = policy
	})
	e.d.Exec(t, `INSERT INTO workspaces (id, slug, name) VALUES ($1, 'payments', 'Payments')`, payments.ID)
	log := &changeLog{}
	e.svc.RecordChanges(e.d.DB, log)
	return twoWorkspaces{env: e, log: log, payments: payments}
}

func (w twoWorkspaces) memberships() string {
	w.t.Helper()
	return w.one(`SELECT coalesce(string_agg(u.email || '@' || ws.slug || ':' || m.role || ':' || m.role_source, ' ' ORDER BY u.email, ws.slug), '')
		FROM workspace_members m JOIN users u ON u.id = m.user_id JOIN workspaces ws ON ws.id = m.workspace_id`)
}

func TestReconcilingRolesLeavesARemovedMemberRemoved(t *testing.T) {
	t.Parallel()
	for _, multi := range []bool{false, true} {
		e := newEnv(t, func(c *Config, _ *fakeIssuer) { c.Multi = multi })
		e.signIn("root@example.com")
		e.signIn("pat@example.com")
		e.d.Exec(t, `DELETE FROM workspace_members WHERE user_id = (SELECT id FROM users WHERE email = 'pat@example.com')`)
		if err := e.svc.ReconcileRoles(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := e.one(`SELECT count(*)::text FROM workspace_members WHERE user_id = (SELECT id FROM users WHERE email = 'pat@example.com')`); got != "0" {
			t.Errorf("multi=%v reconcile brought back %s membership rows for a removed member", multi, got)
		}
	}
}

func TestMultiSignInJoinsOnlyWhereThePolicyOrAnInvitePlacesThePerson(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{GroupRoles: []GroupRole{{Group: "pay", Role: RoleAdmin, Workspace: "payments"}, {Group: "ops", Role: RoleCommenter}}})
	w.signIn("root@example.com")
	w.signIn("pat@example.com")
	w.signIn("grp@example.com", func(c map[string]any) { c["groups"] = []any{"pay"} })
	w.signIn("ops@example.com", func(c map[string]any) { c["groups"] = []any{"ops"} })
	if got := w.memberships(); got != "grp@example.com@payments:admin:group ops@example.com@default:commenter:group root@example.com@default:admin:first_user" {
		t.Errorf("memberships = %s, want the first user an Admin of the first workspace only, the group mappings honoured per workspace and nobody joined by default", got)
	}
	if got := w.one(`SELECT string_agg(email || ':' || coalesce(install_admin_source, '-'), ' ' ORDER BY email) FROM users`); got != "grp@example.com:- ops@example.com:- pat@example.com:- root@example.com:first_user" {
		t.Errorf("install Admins = %s", got)
	}

	w.signIn("pat@example.com")
	if got := w.one(`SELECT count(*)::text FROM workspace_members WHERE user_id = (SELECT id FROM users WHERE email = 'pat@example.com')`); got != "0" {
		t.Errorf("a second sign-in gave pat %s memberships, want none", got)
	}
}

func TestAMultiGroupMembershipThatLapsesEndsTheMembership(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{GroupRoles: []GroupRole{{Group: "pay", Role: RoleViewer, Workspace: "payments"}}})
	w.signIn("root@example.com")
	w.signIn("grp@example.com")
	w.signIn("grp@example.com", func(c map[string]any) { c["groups"] = []any{"pay"} })
	if got := w.memberships(); got != "grp@example.com@payments:viewer:group root@example.com@default:admin:first_user" {
		t.Fatalf("memberships after the group was granted = %s", got)
	}
	w.signIn("grp@example.com")
	if got := w.memberships(); got != "root@example.com@default:admin:first_user" {
		t.Errorf("memberships after the group lapsed = %s, want grp's payments membership gone", got)
	}
	if len(w.log.roles) != 2 || w.log.roles[0].From != "" || w.log.roles[0].To != RoleViewer || w.log.roles[1].From != RoleViewer || w.log.roles[1].To != "" {
		t.Errorf("role changes = %+v, want a join from no role to viewer, then viewer to no role", w.log.roles)
	}
}

func TestAnExistingPersonAcceptsAPendingInviteAtSignIn(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{})
	w.signIn("root@example.com")
	w.signIn("pat@example.com")
	w.d.Exec(t, `INSERT INTO workspace_members (workspace_id, state, email, role, invited_by_kind, invited_by_id, invited_by_name)
		SELECT $1, 'invited', 'Pat@example.com', 'editor', 'user', id, 'root' FROM users WHERE email = 'root@example.com'`, w.payments.ID)
	w.signIn("pat@example.com")
	if got := w.memberships(); got != "pat@example.com@payments:editor:manual root@example.com@default:admin:first_user" {
		t.Errorf("memberships = %s, want pat in payments by the invite", got)
	}
	if got := w.one(`SELECT count(*)::text FROM workspace_members WHERE state = 'invited'`); got != "0" {
		t.Errorf("%s invites left, want the accepted one gone", got)
	}
}

func TestInSingleModeOnlyAFirstSignInAcceptsAnInvite(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.signIn("root@example.com")
	e.signIn("pat@example.com")
	e.d.Exec(t, `INSERT INTO workspace_members (workspace_id, state, email, role, invited_by_kind, invited_by_id, invited_by_name)
		SELECT $1, 'invited', 'pat@example.com', 'viewer', 'user', id, 'root' FROM users WHERE email = 'root@example.com'`, workspace.Default().ID)
	e.signIn("pat@example.com")
	if got := e.one(`SELECT m.role || ':' || m.role_source FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE u.email = 'pat@example.com'`); got != "editor:default" {
		t.Errorf("pat = %s, want the role of the first sign-in kept as before", got)
	}
	if got := e.one(`SELECT count(*)::text FROM workspace_members WHERE state = 'invited'`); got != "1" {
		t.Errorf("%s invites left, want the invite of an existing person left pending", got)
	}
}

func TestOneWorkspaceFailingToSettleStillSignsThePersonIn(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{GroupRoles: []GroupRole{{Group: "pay", Role: RoleEditor, Workspace: "payments"}, {Group: "pay", Role: RoleViewer}}})
	w.signIn("root@example.com")
	w.d.Exec(t, `CREATE FUNCTION refuse_payments() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.workspace_id <> '00000000-0000-0000-0000-000000000001' THEN RAISE EXCEPTION 'no payments'; END IF; RETURN NEW; END $$`)
	w.d.Exec(t, `CREATE TRIGGER refuse_payments BEFORE INSERT ON workspace_members FOR EACH ROW EXECUTE FUNCTION refuse_payments()`)
	session := w.signIn("grp@example.com", func(c map[string]any) { c["groups"] = []any{"pay"} })
	if code := w.do(req{path: "/api/v1/me", cookies: []*http.Cookie{session}}).Code; code != http.StatusOK {
		t.Errorf("/me after a partial settle = %d", code)
	}
	if got := w.memberships(); got != "grp@example.com@default:viewer:group root@example.com@default:admin:first_user" {
		t.Errorf("memberships = %s, want the first workspace settled though payments failed", got)
	}
	w.logs.AssertSafeFailure(t, w.logs.Find(t, "workspace membership not settled at sign-in"), "membership_settle_failed")

	w.d.Exec(t, `DROP TRIGGER refuse_payments ON workspace_members`)
	w.signIn("grp@example.com", func(c map[string]any) { c["groups"] = []any{"pay"} })
	if got := w.memberships(); got != "grp@example.com@default:viewer:group grp@example.com@payments:editor:group root@example.com@default:admin:first_user" {
		t.Errorf("memberships after the next sign-in = %s, want payments repaired", got)
	}
}

func TestAJoinIsRecordedFromNoRoleRatherThanAPlaceholder(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *Config, _ *fakeIssuer) {
		c.RolePolicy = RolePolicy{GroupRoles: []GroupRole{{Group: "readers", Role: RoleViewer}}}
	})
	log := &changeLog{}
	e.svc.RecordChanges(e.d.DB, log)
	e.signIn("root@example.com")
	e.signIn("pat@example.com")
	e.d.Exec(t, `DELETE FROM workspace_members WHERE user_id = (SELECT id FROM users WHERE email = 'pat@example.com')`)
	e.signIn("pat@example.com", func(c map[string]any) { c["groups"] = []any{"readers"} })
	if len(log.roles) != 1 || log.roles[0].From != "" || log.roles[0].To != RoleViewer {
		t.Errorf("role changes = %+v, want one from no role to viewer", log.roles)
	}
}

func TestInMultiModeTheLastActiveInstallAdminIsNotDeactivated(t *testing.T) {
	t.Parallel()
	e := newEnv(t, func(c *Config, _ *fakeIssuer) {
		c.Multi = true
		c.RolePolicy = RolePolicy{AdminEmails: []string{"a@example.com", "b@example.com"}}
	})
	e.signIn("a@example.com")
	e.signIn("b@example.com")
	e.signIn("c@example.com")
	e.d.Exec(t, `INSERT INTO workspace_members (workspace_id, user_id, role) SELECT '00000000-0000-0000-0000-000000000001', id, 'admin' FROM users WHERE email = 'c@example.com'`)
	e.d.Exec(t, `UPDATE users SET deactivated_at = now() WHERE email = 'b@example.com'`)
	var a pgtype.UUID
	if err := a.Scan(e.one(`SELECT id::text FROM users WHERE email = 'a@example.com'`)); err != nil {
		t.Fatal(err)
	}
	b := Principal{Kind: KindUser, ID: e.one(`SELECT id::text FROM users WHERE email = 'b@example.com'`), Name: "b", InstallAdmin: true}
	deactivate := func() error {
		return e.d.InOwnerTx(t.Context(), func(q *dbsqlc.Queries) error {
			_, err := e.svc.Deactivate(t.Context(), q, b, a)
			return err
		})
	}
	if err := deactivate(); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("deactivating the last active install Admin = %v, want ErrLastAdmin", err)
	}
	e.d.Exec(t, `UPDATE users SET install_admin_source = 'manual' WHERE email = 'c@example.com'`)
	if err := deactivate(); err != nil {
		t.Errorf("deactivating once another install Admin is active = %v", err)
	}
}

func TestAnUnnamedMultiRequestRunsInItsKeysWorkspaceOrNowhere(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{})
	token, hash, _ := opaquetoken.New("sok_")
	account := w.one(`INSERT INTO service_accounts (name, role, workspace_id) VALUES ('ci', 'viewer', $1) RETURNING id`, w.payments.ID)
	w.d.Exec(t, `INSERT INTO service_account_keys (service_account_id, name, display_prefix, token_hash, workspace_id) VALUES ($1, 'k', 'sok_', $2, $3)`, account, hash, w.payments.ID)
	unknown, _, _ := opaquetoken.New("sok_")
	w.signIn("pat@example.com")
	person, personHash, _ := opaquetoken.New(cliTokenPrefix)
	w.d.Exec(t, `INSERT INTO sessions (token_hash, user_id, expires_at, kind) SELECT $1, id, now() + interval '1 hour', 'cli' FROM users WHERE email = 'pat@example.com'`, personHash)
	pick := func(header string) workspace.Workspace {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/me", nil)
		if header != "" {
			c.Request.Header.Set("Authorization", header)
		}
		return w.svc.KeyWorkspace(c)
	}
	nowhere := workspace.Nowhere()
	for _, c := range []struct {
		name   string
		header string
		want   workspace.Workspace
	}{
		{"no credentials", "", nowhere},
		{"a payments key", "Bearer " + token, w.payments},
		{"an unknown key", "Bearer " + unknown, nowhere},
		{"a person token", "Bearer " + person, nowhere},
	} {
		if got := pick(c.header); got != c.want {
			t.Errorf("%s: picked %v, want %v", c.name, got.ID, c.want.ID)
		}
	}
	for range keyMissesPerAddressPerMinute {
		pick("Bearer " + unknown)
	}
	if got := pick("Bearer " + token); got != nowhere {
		t.Errorf("an address that spent its key misses on unknown keys still walks to %v", got.ID)
	}
	if signIn := w.do(req{path: "/api/v1/auth/login"}); signIn.Header().Get("Location") == "/login?error=too_many_sign_ins" {
		t.Error("key misses spent the address's sign-in limit")
	}
}

func TestAPersonsHomeSkipsASuspendedMembership(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{GroupRoles: []GroupRole{{Group: "pay", Role: RoleViewer, Workspace: "payments"}}})
	root := w.signIn("root@example.com")
	pat := w.signIn("pat@example.com", func(c map[string]any) { c["groups"] = []any{"pay"} })
	home := func(cookie *http.Cookie) string {
		r := httptest.NewRequestWithContext(workspace.With(t.Context(), workspace.Nowhere()), http.MethodGet, "/d/x", nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		slug, found := w.svc.Home(r)
		if found == (slug == "") {
			t.Errorf("Home = %q %v", slug, found)
		}
		return slug
	}
	if got := home(nil); got != "" {
		t.Errorf("no session has home %q", got)
	}
	if got := home(root); got != "default" {
		t.Errorf("a member of the first workspace has home %q", got)
	}
	if got := home(pat); got != "payments" {
		t.Errorf("a member of payments only has home %q", got)
	}
	w.d.Exec(t, `UPDATE workspaces SET state = 'suspended' WHERE id = $1`, w.payments.ID)
	if got := home(pat); got != "" {
		t.Errorf("a member of a suspended workspace only has home %q", got)
	}
}

func TestANamedWorkspaceIsNotFoundForAPersonWhoIsNotAMember(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{GroupRoles: []GroupRole{{Group: "pay", Role: RoleViewer, Workspace: "payments"}}})
	root := w.signIn("root@example.com")
	pat := w.signIn("pat@example.com", func(c map[string]any) { c["groups"] = []any{"pay"} })
	payments := &workspace.Name{Slug: "payments", Workspace: w.payments}
	unknown := &workspace.Name{Slug: "no-such", Workspace: workspace.Nowhere()}
	var bodies []string
	for _, named := range []*workspace.Name{payments, unknown} {
		for _, r := range []req{{path: "/api/v1/me"}, {path: "/api/v1/instance"}, {path: "/api/v1/probe"}, {method: http.MethodPost, path: "/api/v1/probe"}} {
			r.named, r.cookies = named, []*http.Cookie{root}
			got := w.do(r)
			if got.Code != http.StatusNotFound {
				t.Errorf("%s %s in %s = %d %s, want 404", r.method, r.path, named.Slug, got.Code, got.Body)
			}
			bodies = append(bodies, got.Body.String())
			r.cookies = nil
			if got := w.do(r); got.Code != http.StatusUnauthorized {
				t.Errorf("anonymous %s %s in %s = %d, want 401", r.method, r.path, named.Slug, got.Code)
			}
		}
	}
	for _, body := range bodies[1:] {
		if body != bodies[0] {
			t.Errorf("a refusal body differs: %q and %q", body, bodies[0])
		}
	}
	if got := w.do(req{path: "/api/v1/probe", named: payments, cookies: []*http.Cookie{pat}}); got.Code != http.StatusOK {
		t.Errorf("a member of payments = %d %s", got.Code, got.Body)
	}
	crossSite := w.do(req{method: http.MethodPost, path: "/api/v1/probe", named: unknown, cookies: []*http.Cookie{root}, header: map[string]string{"Sec-Fetch-Site": "cross-site"}})
	if crossSite.Code != http.StatusForbidden || decode(t, crossSite)["code"] != "csrf_rejected" {
		t.Errorf("a cross-site write to an unknown workspace = %d %s, want the CSRF refusal first", crossSite.Code, crossSite.Body)
	}
	w.flush()
	if got := w.one(`SELECT count(*)::text FROM audit_events WHERE action = 'auth.workspace_refused' AND outcome = 'denied' AND reason = 'not_a_member'`); got == "0" {
		t.Error("no refusal was recorded")
	}
}

func TestAKeyUnderAWorkspaceThisServerStoppedServingIsNotFound(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{})
	token, hash, _ := opaquetoken.New("sok_")
	account := w.one(`INSERT INTO service_accounts (name, role, workspace_id) VALUES ('ci', 'viewer', $1) RETURNING id`, w.payments.ID)
	w.d.Exec(t, `INSERT INTO service_account_keys (service_account_id, name, display_prefix, token_hash, workspace_id) VALUES ($1, 'k', 'sok_', $2, $3)`, account, hash, w.payments.ID)
	probe := req{path: "/api/v1/probe", named: &workspace.Name{Slug: "payments", Workspace: w.payments}, header: map[string]string{"Authorization": "Bearer " + token}}
	if got := w.do(probe); got.Code != http.StatusOK {
		t.Fatalf("a payments key under payments = %d %s", got.Code, got.Body)
	}
	w.svc.cfg.Served.Retire(w.payments)
	if got := w.do(probe); got.Code != http.StatusNotFound || decode(t, got)["code"] != "not_found" {
		t.Errorf("a key under a workspace no longer served = %d %s, want 404", got.Code, got.Body)
	}
}

func TestAStreamEndsWhenItsPersonLeavesOrItsWorkspaceIsSuspended(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{GroupRoles: []GroupRole{{Group: "pay", Role: RoleViewer, Workspace: "payments"}}})
	pat := w.signIn("pat@example.com", func(c map[string]any) { c["groups"] = []any{"pay"} })
	payments := workspace.Name{Slug: "payments", Workspace: w.payments}
	still := func() bool {
		r := httptest.NewRequestWithContext(workspace.WithNamed(t.Context(), payments), http.MethodGet, "/api/v1/activity", nil)
		r.AddCookie(pat)
		_, ok, err := w.svc.RequestPrincipal(r)
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}
	if !still() {
		t.Fatal("a member's stream was refused")
	}
	w.svc.cfg.Served.Retire(w.payments)
	if still() {
		t.Error("a stream in a workspace no longer served goes on")
	}
	w.svc.cfg.Served.Serve(w.payments, "payments")
	w.d.Exec(t, `DELETE FROM workspace_members WHERE workspace_id = $1`, w.payments.ID)
	if still() {
		t.Error("a stream goes on after its person left the workspace")
	}
}

func TestOnlyAnActiveMemberIsRememberedInAWorkspace(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{GroupRoles: []GroupRole{{Group: "pay", Role: RoleViewer, Workspace: "payments"}}})
	root := w.signIn("root@example.com")
	pat := w.signIn("pat@example.com", func(c map[string]any) { c["groups"] = []any{"pay"} })
	remembered := func(cookie *http.Cookie) string {
		named := workspace.Name{Slug: "payments", Workspace: w.payments}
		r := httptest.NewRequestWithContext(workspace.With(workspace.WithNamed(t.Context(), named), w.payments), http.MethodGet, "/d/x", nil)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		w.svc.RememberWorkspace(rec, r, "payments")
		return rec.Header().Get("Set-Cookie")
	}
	if got := remembered(pat); !strings.HasPrefix(got, lastWorkspaceCookie+"=payments;") {
		t.Errorf("a member of payments set %q", got)
	}
	for name, cookie := range map[string]*http.Cookie{"signed out": nil, "a non-member": root} {
		if got := remembered(cookie); got != "" {
			t.Errorf("%s set %q", name, got)
		}
	}
	w.d.Exec(t, `UPDATE workspaces SET state = 'suspended' WHERE id = $1`, w.payments.ID)
	if got := remembered(pat); got != "" {
		t.Errorf("a member of a suspended workspace set %q", got)
	}
}

func TestMyWorkspacesListsAPersonsMembershipsAndAKeysOneWorkspace(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{GroupRoles: []GroupRole{{Group: "pay", Role: RoleViewer, Workspace: "payments"}}})
	w.signIn("root@example.com")
	pat := w.signIn("pat@example.com", func(c map[string]any) { c["groups"] = []any{"pay"} })
	got := w.do(req{path: "/api/v1/me/workspaces", cookies: []*http.Cookie{pat}})
	if got.Code != http.StatusOK {
		t.Fatalf("my workspaces = %d %s", got.Code, got.Body)
	}
	if want := `{"ask":[],"workspaces":[{"slug":"payments","name":"Payments","role":"viewer","state":"active","url":"http://so.test/w/payments"}]}`; got.Body.String() != want {
		t.Errorf("my workspaces = %s, want %s", got.Body, want)
	}
	lee := w.signIn("lee@example.com")
	if want := `{"ask":[{"name":"root","email":"root@example.com"}],"workspaces":[]}`; w.do(req{path: "/api/v1/me/workspaces", cookies: []*http.Cookie{lee}}).Body.String() != want {
		t.Errorf("a person without a membership was not given %s", want)
	}
	token, hash, _ := opaquetoken.New("sok_")
	account := w.one(`INSERT INTO service_accounts (name, role, workspace_id) VALUES ('ci', 'editor', $1) RETURNING id`, workspace.DefaultID)
	w.d.Exec(t, `INSERT INTO service_account_keys (service_account_id, name, display_prefix, token_hash, workspace_id) VALUES ($1, 'k', 'sok_', $2, $3)`, account, hash, workspace.DefaultID)
	got = w.do(req{path: "/api/v1/me/workspaces", header: map[string]string{"Authorization": "Bearer " + token}})
	if want := `{"ask":[],"workspaces":[{"slug":"default","name":"Default","role":"editor","state":"active","url":"http://so.test/w/default"}]}`; got.Body.String() != want {
		t.Errorf("a key's workspaces = %d %s, want %s", got.Code, got.Body, want)
	}
}

func TestAPersonTokenUnderAWorkspaceReachesOnlyItsMembershipsAndItsScope(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{GroupRoles: []GroupRole{{Group: "pay", Role: RoleViewer, Workspace: "payments"}}})
	w.signIn("root@example.com")
	w.signIn("pat@example.com", func(c map[string]any) { c["groups"] = []any{"pay"} })
	person, hash, _ := opaquetoken.New(cliTokenPrefix)
	w.d.Exec(t, `INSERT INTO sessions (token_hash, user_id, expires_at, kind) SELECT $1, id, now() + interval '1 hour', 'cli' FROM users WHERE email = 'pat@example.com'`, hash)
	under := func(name workspace.Name, path string) *httptest.ResponseRecorder {
		ctx := workspace.With(workspace.WithNamed(t.Context(), name), name.Workspace)
		r := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		r.Header.Set("Authorization", "Bearer "+person)
		rec := httptest.NewRecorder()
		w.router.ServeHTTP(rec, r)
		return rec
	}
	first := workspace.Name{Slug: "default", Workspace: workspace.Default()}
	payments := workspace.Name{Slug: "payments", Workspace: w.payments}
	seen := func() string {
		return w.one(`SELECT (last_seen_at > now() - interval '1 hour')::text FROM users WHERE email = 'pat@example.com'`)
	}
	w.d.Exec(t, `UPDATE users SET last_seen_at = now() - interval '1 day' WHERE email = 'pat@example.com'`)
	if got := under(first, "/api/v1/me"); got.Code != http.StatusNotFound || decode(t, got)["code"] != "not_found" {
		t.Errorf("a person token under a workspace its person is not in = %d %s, want 404", got.Code, got.Body)
	}
	if got := seen(); got != "false" {
		t.Errorf("a refused person token marked its person seen: %s", got)
	}
	if got := under(payments, "/api/v1/me"); got.Code != http.StatusOK || decode(t, got)["role"] != string(RoleViewer) {
		t.Errorf("a person token under its person's workspace reads /me as %d %s", got.Code, got.Body)
	}
	if got := seen(); got != "true" {
		t.Errorf("an admitted person token left its person unseen: %s", got)
	}
	if got := under(payments, "/api/v1/probe"); got.Code != http.StatusForbidden || decode(t, got)["code"] != CodePersonTokenScope {
		t.Errorf("a person token under its person's workspace reaches a Viewer route: %d %s", got.Code, got.Body)
	}
}
