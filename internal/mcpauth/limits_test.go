package mcpauth

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"testing"

	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/ratelimit"
)

func halve(total int) int { return (total + 1) / 2 }

func TestShareAppliesToTheOverallLimitsAndNotToTheCallerLimits(t *testing.T) {
	s := New(Config{PublicURL: &url.URL{Scheme: "http", Host: "observe.test:8080"}, Share: halve}, nil, nil)
	gates := map[string]struct {
		gate              ratelimit.Gate
		total, perAddress int
	}{
		"register":  {s.registerLimit, registerPerMinute, registerPerAddressPerHour},
		"authorize": {s.authorizeLimit, authorizePerMinute, authorizePerAddressPerMinute},
		"token":     {s.tokenLimit, tokenPerMinute, tokenPerAddressPerMinute},
		"revoke":    {s.revokeLimit, revokePerMinute, revokePerAddressPerMinute},
	}
	for name, g := range gates {
		if got, want := g.gate.Total.Limit(), halve(g.total); got != want {
			t.Errorf("%s allows %d in all, want %d", name, got, want)
		}
		if got := g.gate.PerClient.Limit(); got != g.perAddress {
			t.Errorf("%s allows %d per address, want %d", name, got, g.perAddress)
		}
	}
	if got := s.tokenClient.Limit(); got != tokenPerClientPerMinute {
		t.Errorf("token allows %d per client, want %d", got, tokenPerClientPerMinute)
	}
}

func TestOneAddressCannotSpendAnOverallLimit(t *testing.T) {
	s := New(Config{PublicURL: &url.URL{Scheme: "http", Host: "observe.test:8080"}}, nil, nil)
	for name, g := range map[string]ratelimit.Gate{"register": s.registerLimit, "authorize": s.authorizeLimit, "token": s.tokenLimit, "revoke": s.revokeLimit} {
		for range g.Total.Limit() {
			g.Allow("192.0.2.1")
		}
		if refused := g.Allow("192.0.2.2"); refused != nil {
			t.Errorf("%s refused a second address after one address used its whole limit", name)
		}
	}
}

func TestClientAddressReadsTheAuditScopeThenTheConnection(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/oauth/token", nil)
	r.RemoteAddr = "198.51.100.4:5555"
	if got := clientAddress(r); got != "198.51.100.4" {
		t.Fatalf("without a scope = %q, want the connection's address", got)
	}
	scoped := r.WithContext(audit.Open(r.Context(), audit.Scope{IP: netip.MustParseAddr("2001:db8:7:8::1")}))
	if got := clientAddress(scoped); got != "2001:db8:7:8::/64" {
		t.Fatalf("with a scope = %q, want the scope's network", got)
	}
	r.RemoteAddr = "not an address"
	if clientAddress(r) != ratelimit.ClientKey(netip.Addr{}) {
		t.Fatal("an unreadable address has no fixed key")
	}
}
