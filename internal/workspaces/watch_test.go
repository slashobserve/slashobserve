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
	served := workspace.NewServed()
	served.Serve(workspace.Default(), "default")
	kept := workspace.NewServed()
	kept.Serve(workspace.Default(), "default")
	a := &admits{fail: map[string]int{"broken": 1}}
	w := NewWatcher(e.d.DB, served, kept, a.admit, logger)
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
	served := workspace.NewServed(workspace.Default())
	kept := workspace.NewServed(workspace.Default())
	a := &admits{}
	w := NewWatcher(e.d.DB, served, kept, a.admit, logger)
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
	deadline := time.Now().Add(20 * time.Second)
	var created workspace.Workspace
	for !served.Serves(created) {
		if time.Now().After(deadline) {
			t.Fatalf("served %v, want the created workspace", slugsOf(served))
		}
		if created == (workspace.Workspace{}) {
			ws, err := e.svc.Create(t.Context(), admin, "payments", "Payments")
			if err != nil {
				t.Fatal(err)
			}
			created = ws
		}
		<-time.After(10 * time.Millisecond)
	}
}
