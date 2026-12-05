package scheduler

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestAJobRunsOnceInEachServedWorkspaceAndAFailureDoesNotSkipTheRest(t *testing.T) {
	t.Parallel()
	a, b, c := workspace.Workspace{ID: uuid.New()}, workspace.Workspace{ID: uuid.New()}, workspace.Workspace{ID: uuid.New()}
	var ran []uuid.UUID
	boom := errors.New("boom")
	job := PerWorkspace(workspace.NewServed(a, b, c), func(ctx context.Context) error {
		w, ok := workspace.From(ctx)
		if !ok {
			t.Fatal("the job ran without a workspace")
		}
		ran = append(ran, w.ID)
		if w.ID == b.ID {
			return boom
		}
		return nil
	})
	err := job(t.Context())
	if !errors.Is(err, boom) {
		t.Fatalf("got %v, want the failure of B", err)
	}
	seen := map[uuid.UUID]int{}
	for _, id := range ran {
		seen[id]++
	}
	if len(ran) != 3 || seen[a.ID] != 1 || seen[b.ID] != 1 || seen[c.ID] != 1 {
		t.Fatalf("ran %v, want each workspace once", ran)
	}
}

func TestAJobStopsBetweenWorkspacesWhenItsContextEnds(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	var calls int
	job := PerWorkspace(workspace.NewServed(workspace.Workspace{ID: uuid.New()}, workspace.Workspace{ID: uuid.New()}), func(context.Context) error {
		calls++
		cancel()
		return nil
	})
	if err := job(ctx); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatalf("calls %d, err %v, want one call and the cancellation", calls, err)
	}
}
