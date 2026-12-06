package auth

import (
	"errors"
	"net/http"
	"net/http/httptest"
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
	w.d.Exec(t, `INSERT INTO user_invites (workspace_id, email, role, created_by_kind, created_by_id, created_by_name)
		SELECT $1, 'Pat@example.com', 'editor', 'user', id, 'root' FROM users WHERE email = 'root@example.com'`, w.payments.ID)
	w.signIn("pat@example.com")
	if got := w.memberships(); got != "pat@example.com@payments:editor:manual root@example.com@default:admin:first_user" {
		t.Errorf("memberships = %s, want pat in payments by the invite", got)
	}
	if got := w.one(`SELECT count(*)::text FROM user_invites`); got != "0" {
		t.Errorf("%s invites left, want the accepted one gone", got)
	}
}

func TestInSingleModeOnlyAFirstSignInAcceptsAnInvite(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.signIn("root@example.com")
	e.signIn("pat@example.com")
	e.d.Exec(t, `INSERT INTO user_invites (workspace_id, email, role, created_by_kind, created_by_id, created_by_name)
		SELECT $1, 'pat@example.com', 'viewer', 'user', id, 'root' FROM users WHERE email = 'root@example.com'`, workspace.Default().ID)
	e.signIn("pat@example.com")
	if got := e.one(`SELECT m.role || ':' || m.role_source FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE u.email = 'pat@example.com'`); got != "editor:default" {
		t.Errorf("pat = %s, want the role of the first sign-in kept as before", got)
	}
	if got := e.one(`SELECT count(*)::text FROM user_invites`); got != "1" {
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

func TestAMultiRequestServesTheWorkspaceItsKeyOrSessionBelongsTo(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t, RolePolicy{GroupRoles: []GroupRole{{Group: "pay", Role: RoleViewer, Workspace: "payments"}}})
	root := w.signIn("root@example.com")
	pat := w.signIn("pat@example.com", func(c map[string]any) { c["groups"] = []any{"pay"} })
	token, hash, _ := opaquetoken.New("sok_")
	account := w.one(`INSERT INTO service_accounts (name, role, workspace_id) VALUES ('ci', 'viewer', $1) RETURNING id`, w.payments.ID)
	w.d.Exec(t, `INSERT INTO service_account_keys (service_account_id, name, display_prefix, token_hash, workspace_id) VALUES ($1, 'k', 'sok_', $2, $3)`, account, hash, w.payments.ID)
	unknown, _, _ := opaquetoken.New("sok_")
	person, personHash, _ := opaquetoken.New(cliTokenPrefix)
	w.d.Exec(t, `INSERT INTO sessions (token_hash, user_id, expires_at, kind) SELECT $1, id, now() + interval '1 hour', 'cli' FROM users WHERE email = 'pat@example.com'`, personHash)
	unknownPerson, _, _ := opaquetoken.New(cliTokenPrefix)
	pick := func(cookie *http.Cookie, header string) workspace.Workspace {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/me", nil)
		if cookie != nil {
			c.Request.AddCookie(cookie)
		}
		if header != "" {
			c.Request.Header.Set("Authorization", header)
		}
		return w.svc.Pick(c)
	}
	first := workspace.Default()
	for _, c := range []struct {
		name   string
		cookie *http.Cookie
		header string
		want   workspace.Workspace
	}{
		{"no credentials", nil, "", first},
		{"a member of the first workspace", root, "", first},
		{"a member of payments only", pat, "", w.payments},
		{"a payments key", nil, "Bearer " + token, w.payments},
		{"an unknown key", nil, "Bearer " + unknown, first},
		{"a person token of payments only", nil, "Bearer " + person, w.payments},
		{"an unknown person token", nil, "Bearer " + unknownPerson, first},
		{"a browser session as a Bearer", nil, "Bearer " + pat.Value, first},
	} {
		if got := pick(c.cookie, c.header); got != c.want {
			t.Errorf("%s: picked %v, want %v", c.name, got.ID, c.want.ID)
		}
	}
	for range keyMissesPerAddressPerMinute {
		pick(nil, "Bearer "+unknown)
	}
	if got := pick(nil, "Bearer "+token); got != first {
		t.Errorf("an address that spent its key misses on unknown keys still walks to %v", got.ID)
	}
	if got := pick(nil, "Bearer "+person); got != w.payments {
		t.Errorf("a person token after the key misses are spent picked %v", got.ID)
	}
	if signIn := w.do(req{path: "/api/v1/auth/login"}); signIn.Header().Get("Location") == "/login?error=too_many_sign_ins" {
		t.Error("key misses spent the address's sign-in limit")
	}
}
