package workspaces

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/logtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

type admits struct {
	mu    sync.Mutex
	calls []string
	fail  map[string]int
}

func (a *admits) admit(_ context.Context, _ workspace.Workspace, slug string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, slug)
	if a.fail[slug] > 0 {
		a.fail[slug]--
		return errors.New("provisioning files unreadable")
	}
	return nil
}

func slugsOf(set *workspace.Served) []string {
	var out []string
	for _, w := range set.All() {
		out = append(out, set.Slug(w))
	}
	slices.Sort(out)
	return out
}

func TestTheWatcherServesActiveWorkspacesOnceAdmittedAndPrunesSuspendedOnes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	logger, logs := logtest.New()
	sets := bootSets()
	served, kept := sets.Served, sets.Kept
	a := &admits{fail: map[string]int{"broken": 1}}
	newlyServed := 0
	w := NewWatcher(e.d.DB, sets, a.admit, func(context.Context) { newlyServed++ }, logger)
	ids := map[string]workspace.Workspace{}
	for _, slug := range []string{"payments", "broken", "paused"} {
		ws, err := e.svc.Create(t.Context(), admin, slug, slug)
		if err != nil {
			t.Fatal(err)
		}
		ids[slug] = ws
	}
	if err := e.svc.Suspend(t.Context(), admin, ids["paused"].ID); err != nil {
		t.Fatal(err)
	}

	w.refresh(t.Context())
	if got, want := slugsOf(served), []string{"default", "payments"}; !slices.Equal(got, want) {
		t.Errorf("served %v, want %v: a workspace whose admit failed is not served", got, want)
	}
	if got, want := slugsOf(kept), []string{"broken", "default", "paused", "payments"}; !slices.Equal(got, want) {
		t.Errorf("kept %v, want %v", got, want)
	}
	logs.AssertSafeFailure(t, logs.Find(t, "workspace not admitted"), "workspace_admit_failed")

	w.refresh(t.Context())
	if got, want := slugsOf(served), []string{"broken", "default", "payments"}; !slices.Equal(got, want) {
		t.Errorf("served %v after a retry, want %v", got, want)
	}
	if got, want := sorted(a.calls), []string{"broken", "broken", "payments"}; !slices.Equal(got, want) {
		t.Errorf("admitted %v, want each workspace once and the failed one again", got)
	}

	if err := e.svc.Delete(t.Context(), admin, ids["payments"].ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Resume(t.Context(), admin, ids["paused"].ID); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Suspend(t.Context(), admin, ids["broken"].ID); err != nil {
		t.Fatal(err)
	}
	w.refresh(t.Context())
	if got, want := slugsOf(served), []string{"default", "paused"}; !slices.Equal(got, want) {
		t.Errorf("served %v, want %v", got, want)
	}
	if got, want := slugsOf(kept), []string{"broken", "default", "paused"}; !slices.Equal(got, want) {
		t.Errorf("kept %v, want %v: a deleting workspace is left to the purge", got, want)
	}
	if got, want := slugsOf(sets.Known), []string{"broken", "default", "paused", "payments"}; !slices.Equal(got, want) {
		t.Errorf("known %v, want %v: a deleting workspace still owns its folder", got, want)
	}
	if newlyServed != 3 {
		t.Errorf("told of %d newly served workspaces, want 3", newlyServed)
	}
}

func bootSets() Sets {
	sets := NewSets()
	for _, set := range []*workspace.Served{sets.Served, sets.Kept, sets.Known} {
		set.Serve(workspace.Default(), "default")
	}
	return sets
}

func sorted(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

func TestTheWatcherPicksUpAWorkspaceCreatedElsewhereWithoutWaitingForThePoll(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	logger, _ := logtest.New()
	warm, err := e.svc.Create(t.Context(), admin, "warm", "Warm")
	if err != nil {
		t.Fatal(err)
	}
	sets := bootSets()
	a := &admits{fail: map[string]int{"warm": 1}}
	w := NewWatcher(e.d.DB, sets, a.admit, nil, logger)
	w.every = time.Hour
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		w.Run(ctx)
	}()
	defer func() {
		cancel()
		<-done
	}()
	waitServed := func(ws workspace.Workspace) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for !sets.Served.Serves(ws) {
			if time.Now().After(deadline) {
				t.Fatalf("served %v, want %v", slugsOf(sets.Served), ws.ID)
			}
			<-time.After(10 * time.Millisecond)
		}
	}
	waitServed(warm)
	created, err := e.svc.Create(t.Context(), admin, "payments", "Payments")
	if err != nil {
		t.Fatal(err)
	}
	waitServed(created)
}
