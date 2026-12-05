package draftbudget

import (
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

func TestAPrincipalSpendsSixtyDraftsAnHourAndThenWaitsForTheNextWindow(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	store := New(d.DB)
	for i := range MaxPerWindow {
		allowed, resetsIn, err := store.Spend(t.Context(), "user:ada")
		if err != nil || !allowed || resetsIn != 0 {
			t.Fatalf("call %d = %v, %v, %v", i+1, allowed, resetsIn, err)
		}
	}
	allowed, resetsIn, err := store.Spend(t.Context(), "user:ada")
	if err != nil || allowed {
		t.Fatalf("call 61 = %v, %v", allowed, err)
	}
	if resetsIn <= 0 || resetsIn > Window {
		t.Errorf("resetsIn = %v, want within the window", resetsIn)
	}
	if allowed, _, err := store.Spend(t.Context(), "user:grace"); err != nil || !allowed {
		t.Errorf("another principal = %v, %v, want its own budget", allowed, err)
	}
}

func TestAnEarlierWindowIsDroppedAtTheNextSpend(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	old := time.Now().UTC().Truncate(Window).Add(-Window)
	d.Exec(t, `INSERT INTO draft_query_spend (principal_key, window_start, calls) VALUES ('user:ada', $1, $2)`, old, MaxPerWindow)
	if allowed, _, err := New(d.DB).Spend(t.Context(), "user:ada"); err != nil || !allowed {
		t.Fatalf("spend = %v, %v", allowed, err)
	}
	var windows, calls int
	if err := d.SQLDB(t).QueryRow(`SELECT count(*), sum(calls) FROM draft_query_spend WHERE principal_key = 'user:ada'`).Scan(&windows, &calls); err != nil {
		t.Fatal(err)
	}
	if windows != 1 || calls != 1 {
		t.Errorf("windows = %d, calls = %d, want one fresh window with one call", windows, calls)
	}
}

func TestASpendFailsWhenTheDatabaseIsGone(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	d.Close()
	if allowed, _, err := New(d.DB).Spend(t.Context(), "user:ada"); err == nil || allowed {
		t.Errorf("spend = %v, %v, want an error", allowed, err)
	}
}

func TestTwoWorkspacesNeverShareAPrincipalsBudget(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	store := New(d.DB)
	a := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	b := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	for range MaxPerWindow {
		if allowed, _, err := store.Spend(a, "user:ada"); err != nil || !allowed {
			t.Fatalf("spend in A = %v, %v", allowed, err)
		}
	}
	if allowed, _, err := store.Spend(a, "user:ada"); err != nil || allowed {
		t.Fatalf("A spent past its budget: %v, %v", allowed, err)
	}
	if allowed, _, err := store.Spend(b, "user:ada"); err != nil || !allowed {
		t.Fatalf("A's spending reached B: %v, %v", allowed, err)
	}
}

func TestTheDefaultWorkspaceKeepsTheBarePrincipalKey(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	ctx := workspace.With(t.Context(), workspace.Default())
	if allowed, _, err := New(d.DB).Spend(ctx, "user:ada"); err != nil || !allowed {
		t.Fatalf("spend = %v, %v", allowed, err)
	}
	var calls int
	if err := d.SQLDB(t).QueryRow(`SELECT calls FROM draft_query_spend WHERE principal_key = 'user:ada'`).Scan(&calls); err != nil || calls != 1 {
		t.Fatalf("calls = %d, err = %v, want the one row of servers before workspaces", calls, err)
	}
}
