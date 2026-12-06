package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/mcpauth"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestACredentialOfAnotherWorkspaceIsRefusedOnANamedPath(t *testing.T) {
	t.Parallel()
	named := workspace.Name{Slug: "payments", Workspace: workspace.Workspace{ID: uuid.New()}}
	other := workspace.Workspace{ID: uuid.New()}
	inNamed := workspace.WithNamed(t.Context(), named)
	for _, c := range []struct {
		name string
		in   bool
		cred Credential
		want bool
	}{
		{"a key on a named path", true, Credential{}, true},
		{"a token of the named workspace", true, Credential{Workspace: &named.Workspace}, true},
		{"a token of another workspace", true, Credential{Workspace: &other}, false},
		{"a token of another workspace on bare /mcp", false, Credential{Workspace: &other}, true},
	} {
		ctx := t.Context()
		if c.in {
			ctx = inNamed
		}
		if got := ofNamedWorkspace(ctx, c.cred); got != c.want {
			t.Errorf("%s = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestTheChallengeNamesTheMetadataOfThePathTheRequestCameIn(t *testing.T) {
	t.Parallel()
	public := &url.URL{Scheme: "https", Host: "so.example"}
	h := &handler{metadataURL: mcpauth.New(mcpauth.Config{PublicURL: public, Served: workspace.NewServed(workspace.Default())}, nil, nil).ResourceMetadataURL}
	named := workspace.WithNamed(t.Context(), workspace.Name{Slug: "payments", Workspace: workspace.Workspace{ID: uuid.New()}})
	for _, c := range []struct {
		name string
		ctx  context.Context
		want string
	}{
		{"bare /mcp", t.Context(), `Bearer realm="slashobserve", resource_metadata="https://so.example/.well-known/oauth-protected-resource/mcp"`},
		{"a workspace's /mcp", named, `Bearer realm="slashobserve", resource_metadata="https://so.example/.well-known/oauth-protected-resource/w/payments/mcp"`},
	} {
		rec := httptest.NewRecorder()
		h.unauthenticated(rec, httptest.NewRequestWithContext(c.ctx, http.MethodPost, "/mcp", nil), "authentication required", false)
		if got := rec.Header().Get("WWW-Authenticate"); rec.Code != http.StatusUnauthorized || got != c.want {
			t.Errorf("%s = %d %s", c.name, rec.Code, got)
		}
	}
}
