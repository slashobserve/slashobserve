package claims

import (
	"context"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/links"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

type twoWorkspaces struct {
	*world
	b, unserved workspace.Workspace
}

func newTwoWorkspaces(t *testing.T) twoWorkspaces {
	t.Helper()
	b, unserved := workspace.Workspace{ID: uuid.New()}, workspace.Workspace{ID: uuid.New()}
	w := newWorld(t, func(c *Config) { c.Served = workspace.NewServed(workspace.Default(), b) })
	for _, other := range []workspace.Workspace{b, unserved} {
		w.d.Exec(t, `INSERT INTO workspaces (id, slug, name) VALUES ($1, $2, 'Other')`, other.ID, "w-"+other.ID.String()[:8])
		w.d.Exec(t, `INSERT INTO folders (workspace_id, title, general) VALUES ($1, 'General', true)`, other.ID)
		w.d.Exec(t, `INSERT INTO workspace_members (workspace_id, user_id, role) SELECT $1, user_id, role FROM workspace_members WHERE workspace_id = '00000000-0000-0000-0000-000000000001'`, other.ID)
	}
	return twoWorkspaces{world: w, b: b, unserved: unserved}
}

func (w twoWorkspaces) askIn(ctx context.Context, by auth.Principal, text string) string {
	w.t.Helper()
	started, err := w.runs.Start(ctx, by, prompt(text))
	if err != nil {
		w.t.Fatal(err)
	}
	return started.ID.String()
}

func (w twoWorkspaces) workspaceOf(run string) string {
	w.t.Helper()
	var got string
	if err := w.d.SQLDB(w.t).QueryRowContext(w.t.Context(), `SELECT workspace_id::text FROM agent_requests WHERE id = $1`, run).Scan(&got); err != nil {
		w.t.Fatal(err)
	}
	return got
}

func TestARunQueuedInAnotherWorkspaceIsClaimedAndRunInThatWorkspace(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t)
	ada := w.user("Ada")
	inB := workspace.With(t.Context(), w.b)
	runA, runB := w.askIn(t.Context(), ada, "In the default workspace"), w.askIn(inB, ada, "In workspace B")
	if got := w.workspaceOf(runB); got != w.b.ID.String() {
		t.Fatalf("a run started in workspace B landed in %s", got)
	}
	me := w.svc.BuiltIn()

	offerB, err := w.svc.Claim(inB, me, 0)
	if err != nil || offerB.Run == nil || offerB.Run.ID != runB {
		t.Fatalf("a claim in workspace B offers %+v, %v, want its run %s", offerB.Run, err, runB)
	}
	offerA, err := w.svc.Claim(t.Context(), me, 0)
	if err != nil || offerA.Run == nil || offerA.Run.ID != runA {
		t.Fatalf("a claim in the default workspace offers %+v, %v, want its run %s", offerA.Run, err, runA)
	}
	if again, err := w.svc.Claim(inB, me, 0); err != nil || again.Run != nil {
		t.Errorf("a second claim in workspace B offers %+v, %v, want none", again.Run, err)
	}

	for _, c := range []struct {
		name  string
		token string
		run   string
		in    workspace.Workspace
	}{{"workspace B's run token", offerB.Session.Token, runB, w.b}, {"the default workspace's run token", offerA.Session.Token, runA, workspace.Default()}} {
		access, found, err := w.svc.Authenticate(t.Context(), "Bearer "+c.token)
		if err != nil || !found || access.Request.ID != c.run || access.Workspace != c.in {
			t.Errorf("%s authenticates as run %s in %v, %v, %v, want run %s in %v", c.name, access.Request.ID, access.Workspace, found, err, c.run, c.in)
		}
	}
}

func TestARunTokenOfAWorkspaceThisServerDoesNotServeIsRefusedLikeAnUnknownOne(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t)
	ada := w.user("Ada")
	inUnserved := workspace.With(t.Context(), w.unserved)
	w.askIn(inUnserved, ada, "In a workspace nobody serves here")
	offer, err := w.svc.Claim(inUnserved, w.svc.BuiltIn(), 0)
	if err != nil || offer.Run == nil {
		t.Fatalf("claim = %+v, %v", offer.Run, err)
	}
	if _, found, err := w.svc.Authenticate(t.Context(), "Bearer "+offer.Session.Token); found || err != nil {
		t.Errorf("a token of an unserved workspace authenticates: %v, %v", found, err)
	}
	if _, found, err := w.svc.Authenticate(t.Context(), "Bearer "+tokenPrefix+"unknownunknownunknownunknownunknownunknown"); found || err != nil {
		t.Errorf("an unknown token authenticates: %v, %v", found, err)
	}
}

func TestReleasingTheRunsAClaimerHoldsReachesEveryServedWorkspace(t *testing.T) {
	t.Parallel()
	w := newTwoWorkspaces(t)
	ada := w.user("Ada")
	inB := workspace.With(t.Context(), w.b)
	runA, runB := w.askIn(t.Context(), ada, "In the default workspace"), w.askIn(inB, ada, "In workspace B")
	me := w.svc.BuiltIn()
	if _, err := w.svc.Claim(inB, me, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := w.svc.Claim(t.Context(), me, 0); err != nil {
		t.Fatal(err)
	}
	if err := w.svc.ReleaseHeld(t.Context(), me); err != nil {
		t.Fatal(err)
	}
	for _, run := range []string{runA, runB} {
		var state string
		if err := w.d.SQLDB(t).QueryRowContext(t.Context(), `SELECT state FROM agent_requests WHERE id = $1`, run).Scan(&state); err != nil || state != "queued" {
			t.Errorf("run %s is %s after the claimer's runs were released, %v", run, state, err)
		}
	}
}

func TestAMultiModeRunSessionIsAtItsWorkspacesPathAndItsTokenIsFoundOnlyThere(t *testing.T) {
	t.Parallel()
	b := workspace.Workspace{ID: uuid.New()}
	served := workspace.NewServed()
	served.Serve(workspace.Default(), "default")
	served.Serve(b, "b")
	w := newWorld(t, func(c *Config) {
		c.Served = served
		c.Links = links.NewBase(&url.URL{Scheme: "https", Host: "so.example"}, served, true)
		c.InternalURL = &url.URL{Scheme: "http", Host: "127.0.0.1:8080"}
	})
	w.d.Exec(t, `INSERT INTO workspaces (id, slug, name) VALUES ($1, 'b', 'B')`, b.ID)
	w.d.Exec(t, `INSERT INTO folders (workspace_id, title, general) VALUES ($1, 'General', true)`, b.ID)
	ada := w.user("Ada")
	inB := workspace.With(t.Context(), b)
	if _, err := w.runs.Start(inB, ada, prompt("In workspace B")); err != nil {
		t.Fatal(err)
	}
	offer, err := w.svc.Claim(inB, w.svc.BuiltIn(), 0)
	if err != nil || offer.Run == nil {
		t.Fatalf("claim in B = %+v, %v", offer.Run, err)
	}
	if offer.Session.URL != "http://127.0.0.1:8080/w/b/mcp" {
		t.Errorf("the built-in agent's session URL = %q, want B's path on the internal address", offer.Session.URL)
	}
	header := "Bearer " + offer.Session.Token
	for _, c := range []struct {
		name  string
		ctx   context.Context
		found bool
	}{
		{"bare /mcp", t.Context(), true},
		{"B's path", workspace.WithNamed(t.Context(), workspace.Name{Slug: "b", Workspace: b}), true},
		{"the default workspace's path", workspace.WithNamed(t.Context(), workspace.Name{Slug: "default", Workspace: workspace.Default()}), false},
		{"an unknown path", workspace.WithNamed(t.Context(), workspace.Name{Slug: "x", Workspace: workspace.Nowhere()}), false},
	} {
		access, found, err := w.svc.Authenticate(c.ctx, header)
		if err != nil || found != c.found || (found && access.Workspace != b) {
			t.Errorf("on %s B's run token authenticates %v in %v, %v, want found %v", c.name, found, access.Workspace, err, c.found)
		}
	}
}
