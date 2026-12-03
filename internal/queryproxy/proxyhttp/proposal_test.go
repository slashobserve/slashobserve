package proxyhttp

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/proposals"
	"github.com/slashobserve/slashobserve/pkg/spec"
)

type fakeProposals struct {
	mu    sync.Mutex
	spec  *spec.Dashboard
	err   error
	calls int
}

func (f *fakeProposals) PreviewDashboard(context.Context, auth.Principal, pgtype.UUID) (*spec.Dashboard, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.spec, f.err
}

func (f *fakeProposals) lookups() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func (hn *harness) proposalRouter(p ProposalSpecs) *gin.Engine {
	router := gin.New()
	api := router.Group("/api/v1", func(c *gin.Context) {
		principal := auth.Principal{Kind: auth.PrincipalKind(c.GetHeader("X-Kind")), ID: "alice", Email: "alice@example.com", Name: "alice", Role: auth.RoleViewer}
		signIn(c, principal)
	})
	NewProposalData(hn.h, p).Register(auth.NewRoutes(api))
	return router
}

func TestProposalDataIsForUserSessions(t *testing.T) {
	hn := newHarness(t)
	p := &fakeProposals{spec: testDashboard()}
	router := hn.proposalRouter(p)
	base := "/api/v1/proposals/" + hn.id.String()
	paths := []string{base + "/panels/p_ts/data?" + window, base + "/variables/job/values?" + window}
	for _, path := range paths {
		for _, kind := range []auth.PrincipalKind{auth.KindServiceAccount, ""} {
			expectError(t, findingGet(router, path, kind), http.StatusForbidden, "user_session_required")
		}
	}
	if p.lookups() != 0 || hn.heldSlots() != 0 {
		t.Fatalf("refused calls read the proposal %d times and hold %d slots", p.lookups(), hn.heldSlots())
	}
	for range 2 {
		if body := decodeData(t, findingGet(router, paths[0], auth.KindUser)); body.Meta.Cached {
			t.Fatal("proposal data came from the cache")
		}
	}
	if rec := findingGet(router, paths[1], auth.KindUser); rec.Code != http.StatusOK {
		t.Fatalf("variable values = %d %s", rec.Code, rec.Body)
	}
	if hn.heldSlots() != 0 {
		t.Fatalf("%d slots held after the reads", hn.heldSlots())
	}
}

func TestProposalDataRefusals(t *testing.T) {
	hn := newHarness(t)
	hidden := hn.proposalRouter(&fakeProposals{err: proposals.ErrNotFound})
	visible := hn.proposalRouter(&fakeProposals{spec: testDashboard()})
	base := "/api/v1/proposals/" + hn.id.String()
	cases := []struct {
		name   string
		router *gin.Engine
		path   string
		status int
		code   string
	}{
		{"a hidden proposal", hidden, base + "/panels/p_ts/data?" + window, http.StatusNotFound, "not_found"},
		{"a hidden proposal's variable", hidden, base + "/variables/job/values?" + window, http.StatusNotFound, "not_found"},
		{"an unknown panel", visible, base + "/panels/missing/data?" + window, http.StatusNotFound, "panel_not_found"},
		{"a bad id", visible, "/api/v1/proposals/nope/panels/p_ts/data?" + window, http.StatusBadRequest, "invalid_request"},
		{"query text", visible, base + "/panels/p_ts/data?query=up&" + window, http.StatusForbidden, "query_not_in_spec"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expectError(t, findingGet(c.router, c.path, auth.KindUser), c.status, c.code)
		})
	}
	if hn.heldSlots() != 0 {
		t.Fatalf("%d slots held after the refusals", hn.heldSlots())
	}
}
