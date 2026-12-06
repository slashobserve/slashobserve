package workspace_test

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestASlugIsLowercaseLettersDigitsAndSingleHyphens(t *testing.T) {
	t.Parallel()
	for slug, want := range map[string]bool{
		"default": true, "team-2": true, "a": true, strings.Repeat("a", 63): true,
		"": false, "Team": false, "-a": false, "a-": false, "a--b": false, "a_b": false, "a:b": false, "a/b": false, strings.Repeat("a", 64): false,
	} {
		if got := workspace.ValidSlug(slug); got != want {
			t.Errorf("ValidSlug(%q) = %v, want %v", slug, got, want)
		}
	}
}
