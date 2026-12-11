package auth

import (
	"context"
	"net/http"
	"testing"
)

func TestMeReportsWhetherTheBuiltInAgentIsOn(t *testing.T) {
	t.Parallel()
	for _, on := range []bool{true, false} {
		e := newEnv(t, func(c *Config, _ *fakeIssuer) { c.BuiltinAgent = func(context.Context) bool { return on } })
		root := e.signIn("root@example.com")
		w := e.do(req{path: "/api/v1/me", cookies: []*http.Cookie{root}})
		if w.Code != http.StatusOK {
			t.Fatalf("on=%v /me = %d %s", on, w.Code, w.Body)
		}
		body := decode(t, w)
		if body["builtin_agent"] != on || body["studio"] != on {
			t.Errorf("on=%v /me builtin_agent = %v, studio = %v", on, body["builtin_agent"], body["studio"])
		}
		if body["role"] != "admin" || body["email"] != "root@example.com" {
			t.Errorf("on=%v /me lost the principal fields: %v", on, body)
		}
	}
}
