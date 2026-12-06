package mcp

import (
	"testing"

	"github.com/google/uuid"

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
