package auth

import (
	"context"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/ratelimit"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestTheSignInLimitsCountTheInstallNotAWorkspace(t *testing.T) {
	t.Parallel()
	s, err := New(Config{PublicURL: &url.URL{Scheme: "https", Host: "so.test"}, IssuerURL: "https://idp.test"}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	inDefault := workspace.With(context.Background(), workspace.Default())
	elsewhere := []context.Context{
		workspace.With(context.Background(), workspace.Workspace{ID: uuid.New()}),
		workspace.With(context.Background(), workspace.Nowhere()),
		context.Background(),
	}
	for name, limit := range map[string]*ratelimit.Window{"login": s.loginLimit, "key miss": s.keyMissLimit, "cli token": s.cliTokenLimit} {
		for range limit.Limit() {
			limit.Allow(inDefault, "192.0.2.1")
		}
		for _, ctx := range elsewhere {
			if !limit.Spent(ctx, "192.0.2.1") {
				t.Errorf("the %s limit spent in the first workspace is not spent elsewhere", name)
			}
		}
	}
}
