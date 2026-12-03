package revisions_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func TestARunReadsItsCommittedVersionBetweenTheCommitAndItsSuccess(t *testing.T) {
	svc, d := newService(t, succeedWith(1))
	ctx := reading(context.Background())
	c := claimedCreateRun(t, svc, d, terminalSweep{prepare: "UPDATE agent_requests SET lease_until = lease_until WHERE id = $1 AND $2::int > 0"})
	if err := d.InTx(ctx, func(q *dbsqlc.Queries) error {
		if err := c.writeVersion(ctx, q); err != nil {
			return err
		}
		return c.mark(ctx, q)
	}); err != nil {
		t.Fatal(err)
	}

	raw, err := revisions.NewRunDesk(svc, revisions.ObserveOptions{}).Run(ctx, c.run.ID, user, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		State         string          `json:"state"`
		Settled       *string         `json:"settled"`
		ResultKind    string          `json:"result_kind"`
		ResultVersion *int            `json:"result_version"`
		DashboardID   *string         `json:"dashboard_id"`
		Intent        string          `json:"intent"`
		Build         json.RawMessage `json:"build"`
		BuildState    string          `json:"build_state"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.State != "running" || got.Settled == nil || *got.Settled != "saved" || got.ResultKind != "version" || got.Intent != "apply" {
		t.Fatalf("state %s, settled %v, result %s, intent %s; want a running run that settled saved with its version", got.State, got.Settled, got.ResultKind, got.Intent)
	}
	if got.ResultVersion == nil || *got.ResultVersion != 1 || got.DashboardID == nil || *got.DashboardID != c.dashboard.String() {
		t.Fatalf("result version %v of %v, want version 1 of %s", got.ResultVersion, got.DashboardID, c.dashboard.String())
	}
	if string(got.Build) != "null" || got.BuildState != "committed" {
		t.Fatalf("build %s, build state %s, want no build and committed", got.Build, got.BuildState)
	}
}
