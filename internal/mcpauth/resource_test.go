package mcpauth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/workspace"
)

func pureServer(t *testing.T) *Server {
	t.Helper()
	u, err := url.Parse(publicURL)
	if err != nil {
		t.Fatal(err)
	}
	return New(Config{PublicURL: u, Served: workspace.NewServed(workspace.Default())}, nil, nil)
}

func named(slug string) context.Context {
	return workspace.WithNamed(context.Background(), workspace.Name{Slug: slug, Workspace: workspace.Workspace{ID: uuid.New()}})
}

func TestTheResourceMetadataURLNamesThePathTheRequestCameIn(t *testing.T) {
	t.Parallel()
	s := pureServer(t)
	if got := s.ResourceMetadataURL(context.Background()); got != "http://so.test/.well-known/oauth-protected-resource/mcp" {
		t.Errorf("at the root = %s", got)
	}
	if got := s.ResourceMetadataURL(named("payments")); got != "http://so.test/.well-known/oauth-protected-resource/w/payments/mcp" {
		t.Errorf("under a base = %s", got)
	}
}

func TestAWorkspacesResourceMetadataIsServedForAnySlugShapeWithoutALookup(t *testing.T) {
	t.Parallel()
	s := pureServer(t)
	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		return rec
	}
	for _, slug := range []string{"payments", "no-such-workspace"} {
		got := decode[map[string]any](t, get("/.well-known/oauth-protected-resource/w/"+slug+"/mcp"), http.StatusOK)
		if got["resource"] != "http://so.test/w/"+slug+"/mcp" || fmt.Sprint(got["authorization_servers"]) != "[http://so.test]" {
			t.Errorf("%s = %v", slug, got)
		}
	}
	for _, path := range []string{"/.well-known/oauth-protected-resource/w/Not_A_Slug/mcp", "/.well-known/oauth-protected-resource/w/payments/other"} {
		if rec := get(path); rec.Code != http.StatusNotFound {
			t.Errorf("%s = %d", path, rec.Code)
		}
	}
}

func TestAResourceIsTheBareMCPURLOrAWorkspacesUnderThePublicURL(t *testing.T) {
	t.Parallel()
	s := pureServer(t)
	for _, c := range []struct {
		raw, slug string
		ours      bool
	}{
		{raw: "http://so.test/mcp", ours: true},
		{raw: "HTTP://SO.test/mcp/", ours: true},
		{raw: "http://so.test/w/payments/mcp", slug: "payments", ours: true},
		{raw: "http://SO.TEST/w/payments/mcp/", slug: "payments", ours: true},
		{raw: "http://so.test/w/Payments/mcp"},
		{raw: "http://so.test/w/payments/x/mcp"},
		{raw: "http://so.test/w//mcp"},
		{raw: "http://so.test/w/payments"},
		{raw: "https://other.example/w/payments/mcp"},
		{raw: "http://so.test/other/mcp"},
	} {
		if slug, ours := s.resourceSlug(c.raw); slug != c.slug || ours != c.ours {
			t.Errorf("%s = %q %v, want %q %v", c.raw, slug, ours, c.slug, c.ours)
		}
	}
}

func TestAuthorizeKeepsTheOneResourceTheClientNamed(t *testing.T) {
	t.Parallel()
	s := pureServer(t)
	query := func(resources ...string) url.Values {
		q := url.Values{"response_type": {"code"}, "state": {state}, "code_challenge": {challengeOf(verifier)}, "code_challenge_method": {"S256"}}
		q["resource"] = resources
		return q
	}
	for _, c := range []struct {
		name      string
		resources []string
		want      string
	}{
		{name: "none", want: "http://so.test/mcp"},
		{name: "the bare URL", resources: []string{"http://so.test/mcp"}, want: "http://so.test/mcp"},
		{name: "a workspace's URL", resources: []string{"http://SO.test/w/payments/mcp/"}, want: "http://so.test/w/payments/mcp"},
		{name: "the same workspace twice", resources: []string{"http://so.test/w/payments/mcp", "http://so.test/w/payments/mcp/"}, want: "http://so.test/w/payments/mcp"},
	} {
		params, bad := s.checkAuthorizeParams(query(c.resources...))
		if bad != nil || params.resource != c.want {
			t.Errorf("%s = %q %v, want %q", c.name, params.resource, bad, c.want)
		}
	}
	for _, resources := range [][]string{
		{"https://other.example/mcp"},
		{"http://so.test/w/payments/mcp", "http://so.test/w/billing/mcp"},
		{"http://so.test/mcp", "http://so.test/w/payments/mcp"},
		{"http://so.test/w/Not_A_Slug/mcp"},
	} {
		if _, bad := s.checkAuthorizeParams(query(resources...)); bad != errInvalidTarget {
			t.Errorf("%v = %v, want invalid_target", resources, bad)
		}
	}
}
