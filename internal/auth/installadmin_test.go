package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestInstallAdminsComeFromAdminEmailsTheFirstUserOrAManualGrant(t *testing.T) {
	t.Parallel()
	listed := RolePolicy{AdminEmails: []string{"boss@example.com"}}
	for _, c := range []struct {
		name   string
		in     InstallAdminInputs
		policy RolePolicy
		want   RoleSource
	}{
		{"listed and verified", InstallAdminInputs{Email: "Boss@example.com", EmailTrusted: true}, listed, SourceAdminEmails},
		{"listed but unverified", InstallAdminInputs{Email: "boss@example.com"}, listed, ""},
		{"listed over manual", InstallAdminInputs{Email: "boss@example.com", EmailTrusted: true, Current: SourceManual}, listed, SourceAdminEmails},
		{"first user without a list", InstallAdminInputs{Email: "a@example.com", FirstUser: true}, RolePolicy{}, SourceFirstUser},
		{"first user with a list", InstallAdminInputs{Email: "a@example.com", FirstUser: true}, listed, ""},
		{"manual is kept", InstallAdminInputs{Email: "a@example.com", Current: SourceManual}, listed, SourceManual},
		{"dropped from the list", InstallAdminInputs{Email: "a@example.com", EmailTrusted: true, Current: SourceAdminEmails}, listed, ""},
		{"nobody", InstallAdminInputs{Email: "a@example.com", EmailTrusted: true}, RolePolicy{}, ""},
	} {
		if got := ResolveInstallAdmin(c.in, c.policy); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestTheInstallAdminFloorReadsTheFlagNotTheWorkspaceRole(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	for _, c := range []struct {
		p    Principal
		want int
	}{
		{Principal{Kind: KindUser, InstallAdmin: true}, http.StatusOK},
		{Principal{Kind: KindUser, Role: RoleViewer, InstallAdmin: true}, http.StatusOK},
		{Principal{Kind: KindUser, Role: RoleAdmin}, http.StatusForbidden},
	} {
		r := gin.New()
		r.GET("/", func(ctx *gin.Context) {
			ctx.Request = ctx.Request.WithContext(WithPrincipal(ctx.Request.Context(), c.p))
		}, RequireRole(RoleInstallAdmin), func(ctx *gin.Context) { ctx.Status(http.StatusOK) })
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		if w.Code != c.want {
			t.Errorf("%+v = %d, want %d", c.p, w.Code, c.want)
		}
		if w.Code == http.StatusForbidden {
			var body map[string]string
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body["needed_role"] != "admin" || body["code"] != "forbidden_role" {
				t.Errorf("refusal = %s", w.Body)
			}
		}
	}
}

func TestSignInRecordsInstallAdminsAndOnlyMultiModeReadsTheRecord(t *testing.T) {
	t.Parallel()
	for _, multi := range []bool{false, true} {
		e := newEnv(t, func(c *Config, _ *fakeIssuer) {
			c.Multi = multi
			c.RolePolicy = RolePolicy{AdminEmails: []string{"boss@example.com"}}
		})
		boss := e.signIn("boss@example.com")
		pat := e.signIn("pat@example.com")
		if got := e.one(`SELECT string_agg(email || ':' || coalesce(install_admin_source, '-'), ' ' ORDER BY email) FROM users`); got != "boss@example.com:admin_emails pat@example.com:-" {
			t.Errorf("multi=%v install Admins = %s", multi, got)
		}
		e.d.Exec(t, `UPDATE workspace_members SET role = 'admin' WHERE user_id = (SELECT id FROM users WHERE email = 'pat@example.com')`)
		e.d.Exec(t, `DELETE FROM workspace_members WHERE user_id = (SELECT id FROM users WHERE email = 'boss@example.com')`)
		installAdmin := func(cookie *http.Cookie) any {
			return decode(t, e.do(req{path: "/api/v1/me", cookies: []*http.Cookie{cookie}}))["install_admin"]
		}
		wantBoss, wantPat := any(nil), any(true)
		if multi {
			wantBoss, wantPat = true, nil
		}
		if got := installAdmin(boss); got != wantBoss {
			t.Errorf("multi=%v boss, listed and no longer a member, install_admin = %v, want %v", multi, got, wantBoss)
		}
		if got := installAdmin(pat); got != wantPat {
			t.Errorf("multi=%v pat, a workspace Admin by hand, install_admin = %v, want %v", multi, got, wantPat)
		}

		e.svc.cfg.RolePolicy = RolePolicy{AdminEmails: []string{"other@example.com"}}
		if err := e.svc.ReconcileRoles(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := e.one(`SELECT coalesce(install_admin_source, '-') FROM users WHERE email = 'boss@example.com'`); got != "-" {
			t.Errorf("multi=%v boss is still an install Admin by %s after leaving the list", multi, got)
		}
	}
}
