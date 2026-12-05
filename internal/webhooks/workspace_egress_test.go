package webhooks

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	stored "github.com/slashobserve/slashobserve/internal/egress/allowlist"
	"github.com/slashobserve/slashobserve/internal/egress/egresstest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

// The test client dials loopback, which the sending dialer refuses after the allowlist check, so this code means the check passed.
const passedTheAllowlist = "blocked_address"

func TestAWebhookPassesTheAllowlistOnlyForADomainItsOwnWorkspaceAllows(t *testing.T) {
	e := newEnv(t)
	other := workspace.Workspace{ID: uuid.New()}
	e.d.Exec(t, `INSERT INTO workspaces (id, slug, name) VALUES ($1, 'b', 'B')`, other.ID)
	e.d.Exec(t, `INSERT INTO outbound_domains (workspace_id, domain, created_by_name) VALUES ($1, 'hooks.example.com', 'Ada')`, workspace.DefaultID)

	store := stored.New(e.d.DB, stored.Lock{}, e.logger)
	sender := egresstest.NewClient(t, store, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }), "hooks.example.com")
	svc := NewService(Deps{DB: e.d.DB, Activity: e.store, Principals: e.people, Domains: allowlist{}, Sender: sender, Key: testKey, Logger: e.logger})

	inA, inB := workspace.With(t.Context(), workspace.Default()), workspace.With(t.Context(), other)
	for _, ctx := range []struct {
		name string
		ctx  context.Context
	}{{"A", inA}, {"B", inB}} {
		created, err := svc.Create(ctx.ctx, e.admin, Input{Name: "hook " + ctx.name, URL: hookURL, Format: "generic", EventTypes: []string{"run.succeeded"}})
		if err != nil {
			t.Fatalf("create in %s: %v", ctx.name, err)
		}
		got, err := svc.Test(ctx.ctx, uuidOf(t, created.Webhook.ID))
		if err != nil {
			t.Fatalf("test in %s: %v", ctx.name, err)
		}
		want := passedTheAllowlist
		if ctx.name == "B" {
			want = "domain_not_allowed"
		}
		if got.Outcome != "failed" || got.ErrorCode != want {
			t.Errorf("workspace %s delivery = %s %q, want failed %q", ctx.name, got.Outcome, got.ErrorCode, want)
		}
	}
}
