package auth

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestLoginRefusesAnAddressPastItsLimitBeforeStoringAState(t *testing.T) {
	issuer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "http://" + r.Host
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer":                 base,
			"authorization_endpoint": base + "/auth",
			"token_endpoint":         base + "/token",
			"jwks_uri":               base + "/keys",
		})
	}))
	t.Cleanup(issuer.Close)
	s, err := New(Config{PublicURL: mustURL(t, "http://localhost:8080"), IssuerURL: issuer.URL}, nil, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	engine := gin.New()
	s.Mount(engine.Group("/api/v1"))
	for range loginsPerAddressPerMinute {
		s.loginLimit.Allow("192.0.2.1")
	}
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/login", nil)
	req.RemoteAddr = "192.0.2.1:4000"
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	if got := rec.Header().Get("Location"); rec.Code != http.StatusFound || !strings.HasSuffix(got, "error=too_many_sign_ins") {
		t.Fatalf("login past the limit = %d to %q", rec.Code, got)
	}
}

func TestLoginAddressFollowsTheTrustedProxy(t *testing.T) {
	engine := gin.New()
	engine.ForwardedByClientIP = true
	engine.RemoteIPHeaders = []string{"X-Forwarded-For"}
	if err := engine.SetTrustedProxies([]string{"10.0.0.0/8"}); err != nil {
		t.Fatal(err)
	}
	var got string
	engine.GET("/", func(c *gin.Context) { got = loginAddress(c) })
	cases := []struct{ remote, forwarded, want string }{
		{"10.0.0.5:4000", "198.51.100.9", "198.51.100.9"},
		{"203.0.113.4:4000", "198.51.100.9", "203.0.113.4"},
		{"10.0.0.5:4000", "2001:db8:5:6::9", "2001:db8:5:6::/64"},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = c.remote
		req.Header.Set("X-Forwarded-For", c.forwarded)
		engine.ServeHTTP(httptest.NewRecorder(), req)
		if got != c.want {
			t.Errorf("from %s forwarding %s = %q, want %q", c.remote, c.forwarded, got, c.want)
		}
	}
}
