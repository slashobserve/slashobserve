package revisions_test

import (
	"context"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/observations"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func spendLimitedService(t *testing.T, limit float64) (*revisions.Service, *dbtest.Database) {
	t.Helper()
	d := dbtest.New(t)
	opened := runObservations{observations.New(d.DB, folders.NewAccess(d.DB), nil, nil, quietLogger())}
	return newTestService(d.DB, succeedWith(2), quietLogger(), revisions.WithObservations(opened), revisions.WithDailySpendLimit(limit)), d
}

func runningWithLiveCost(t *testing.T, svc *revisions.Service, d *dbtest.Database, cost string) {
	t.Helper()
	running := submit(t, svc, seedDashboard(t, d, 1), "already running")
	claimed, found := claimAs(t, svc, builtinClaimant)
	if !found || claimed.Row.ID != mustUUID(t, running.ID) {
		t.Fatalf("claim = %+v found %v, want the first run", claimed.Row, found)
	}
	d.Exec(t, `INSERT INTO run_sessions (agent_request_id, attempt, state) VALUES ($1, $2, jsonb_build_object('live', jsonb_build_object('cost_usd', $3::jsonb)))`,
		claimed.Row.ID, claimed.Row.Attempts, cost)
}

func TestTheDailySpendCountsTheLiveCostOfRunningRuns(t *testing.T) {
	svc, d := spendLimitedService(t, 1)
	runningWithLiveCost(t, svc, d, "1.5")
	spent, err := svc.SpentToday(reading(context.Background()))
	if err != nil || spent != 1.5 {
		t.Fatalf("SpentToday = %v, %v, want the running run's 1.5", spent, err)
	}

	next := submit(t, svc, seedDashboard(t, d, 1), "over the limit")
	if claimed, found := claimAs(t, svc, builtinClaimant); found {
		t.Fatalf("the claim handed out %s over the daily limit", claimed.Row.ID)
	}
	row := storedRun(t, svc, next.ID)
	if row.State != "failed" || row.FailureCode.String != string(revisions.FailureDailySpendLimit) {
		t.Fatalf("run = %s %q, want failed with daily_spend_limit", row.State, row.FailureCode.String)
	}
}

func TestADailySpendThatCannotBeReadRefusesTheRun(t *testing.T) {
	svc, d := spendLimitedService(t, 100)
	runningWithLiveCost(t, svc, d, `"not a number"`)
	if _, err := svc.SpentToday(reading(context.Background())); err == nil {
		t.Fatal("the unreadable spend summed without an error")
	}

	next := submit(t, svc, seedDashboard(t, d, 1), "spend unknown")
	if claimed, found := claimAs(t, svc, builtinClaimant); found {
		t.Fatalf("the claim handed out %s while the spend could not be read", claimed.Row.ID)
	}
	row := storedRun(t, svc, next.ID)
	if row.State != "failed" || row.FailureCode.String != string(revisions.FailureDailySpendUnread) {
		t.Fatalf("run = %s %q, want failed with daily_spend_unread", row.State, row.FailureCode.String)
	}
}
