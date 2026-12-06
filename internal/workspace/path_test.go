package workspace_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestAPathNamesAWorkspaceOnlyWithAValidSlugAfterTheWorkspacePrefix(t *testing.T) {
	t.Parallel()
	cases := []struct {
		path, slug, rest string
		ok               bool
	}{
		{"/w/payments/api/v1/dashboards", "payments", "/api/v1/dashboards", true},
		{"/w/payments/", "payments", "/", true},
		{"/w/payments", "payments", "/", true},
		{"/w/a-1/d/x%2Fy", "a-1", "/d/x%2Fy", true},
		{"/api/v1/dashboards", "", "", false},
		{"/w/", "", "", false},
		{"/w//api", "", "", false},
		{"/w/Payments/api", "", "", false},
		{"/w/%70ayments/api", "", "", false},
		{"/w/-a/api", "", "", false},
		{"/wx/a/api", "", "", false},
	}
	for _, tc := range cases {
		slug, rest, ok := workspace.ParsePath(tc.path)
		if slug != tc.slug || rest != tc.rest || ok != tc.ok {
			t.Errorf("ParsePath(%q) = %q %q %v, want %q %q %v", tc.path, slug, rest, ok, tc.slug, tc.rest, tc.ok)
		}
	}
}

func TestANamedContextKeepsThePathsWorkspaceWhenTheWorkspaceIsReplaced(t *testing.T) {
	t.Parallel()
	if _, ok := workspace.Named(t.Context()); ok {
		t.Error("a bare context is named")
	}
	named := workspace.Name{Slug: "payments", Workspace: workspace.Workspace{ID: uuid.New()}}
	ctx := workspace.WithNamed(t.Context(), named)
	if got, ok := workspace.From(ctx); !ok || got != named.Workspace {
		t.Errorf("From = %v %v, want %v", got, ok, named.Workspace)
	}
	ctx = workspace.With(ctx, workspace.Default())
	if got, ok := workspace.Named(ctx); !ok || got != named {
		t.Errorf("Named = %v %v, want %v", got, ok, named)
	}
	if named.Base() != "/w/payments" {
		t.Errorf("Base = %q", named.Base())
	}
}

func TestNowhereIsAWorkspaceNoRowHas(t *testing.T) {
	t.Parallel()
	got, ok := workspace.From(workspace.With(t.Context(), workspace.Nowhere()))
	if !ok || got != workspace.Nowhere() {
		t.Errorf("From(Nowhere) = %v %v", got, ok)
	}
	if workspace.Nowhere() == workspace.Default() {
		t.Error("Nowhere is the first workspace")
	}
}

func TestACredentialIsSearchedForOnlyInTheWorkspaceItsPathNames(t *testing.T) {
	t.Parallel()
	a, b := workspace.Workspace{ID: uuid.New()}, workspace.Workspace{ID: uuid.New()}
	served := workspace.NewServed()
	served.Serve(a, "a")
	served.Serve(b, "b")
	ctx := context.Background()
	if got := served.ToSearch(ctx); len(got) != 2 || !slices.Contains(got, a) || !slices.Contains(got, b) {
		t.Errorf("an unnamed request searches %v, want every served workspace", got)
	}
	if got := served.ToSearch(workspace.WithNamed(ctx, workspace.Name{Slug: "b", Workspace: b})); !slices.Equal(got, []workspace.Workspace{b}) {
		t.Errorf("a request naming b searches %v", got)
	}
	if got := served.ToSearch(workspace.WithNamed(ctx, workspace.Name{Slug: "x", Workspace: workspace.Nowhere()})); got != nil {
		t.Errorf("a request naming an unknown slug searches %v", got)
	}
}
