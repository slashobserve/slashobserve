package agentsview

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func TestARunListedBetweenItsCommitAndItsSuccessShowsItsSavedDashboard(t *testing.T) {
	dashboard := pgtype.UUID{Bytes: [16]byte{7}, Valid: true}
	row := dbsqlc.ListAgentRunsRow{
		Intent: "ask", State: "running", ResultKind: "none",
		CommittedKind: pgtype.Text{String: "version", Valid: true}, CommittedVersion: pgtype.Int4{Int32: 1, Valid: true}, CommittedDashboardID: dashboard,
		VisibleCommittedDashboardID: dashboard, CommittedDashboardTitle: pgtype.Text{String: "Checkout", Valid: true},
	}
	out := newRunJSON(row, pgtype.UUID{})
	if out.State != "running" || out.ResultKind != "version" || out.Intent != "apply" {
		t.Fatalf("state %s, result %s, intent %s; want a running run that reads its version", out.State, out.ResultKind, out.Intent)
	}
	if out.Dashboard == nil || out.Dashboard.ID != dashboard.String() || out.Dashboard.Title != "Checkout" {
		t.Fatalf("dashboard %+v, want the committed dashboard", out.Dashboard)
	}

	row.VisibleCommittedDashboardID, row.CommittedDashboardTitle = pgtype.UUID{}, pgtype.Text{}
	if out := newRunJSON(row, pgtype.UUID{}); out.Dashboard != nil {
		t.Fatalf("dashboard %+v of a folder the caller cannot see, want none", out.Dashboard)
	}
}

func TestARunWhoseCommittedVersionWasDeletedListsAsItsStoredRow(t *testing.T) {
	row := dbsqlc.ListAgentRunsRow{Intent: "ask", State: "running", ResultKind: "none", CommittedKind: pgtype.Text{String: "version", Valid: true}}
	if out := newRunJSON(row, pgtype.UUID{}); out.ResultKind != "none" || out.Intent != "ask" || out.Dashboard != nil {
		t.Fatalf("result %s, intent %s, dashboard %+v; want the stored row", out.ResultKind, out.Intent, out.Dashboard)
	}
}
