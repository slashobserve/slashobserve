package revisions

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

var (
	pendingDashboard   = pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	pendingObservation = pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
)

func marked(kind string) pgtype.Text {
	return pgtype.Text{String: kind, Valid: true}
}

func TestARunWhoseCommitIsWrittenReadsWhatItWillSucceedWith(t *testing.T) {
	version := pgtype.Int4{Int32: 4, Valid: true}
	cases := []struct {
		name    string
		marker  CommitMarker
		kind    ResultKind
		settled string
	}{
		{"a committed build", CommitMarker{State: StateRunning, Kind: marked("version"), Version: version, DashboardID: pendingDashboard}, ResultVersion, settledSaved},
		{"a committed build of a canceling run", CommitMarker{State: StateCanceling, Kind: marked("version"), Version: version, DashboardID: pendingDashboard}, ResultVersion, settledSaved},
		{"a proposed build", CommitMarker{State: StateRunning, Kind: marked("proposal")}, ResultProposal, settledProposed},
		{"a saved finding", CommitMarker{State: StateRunning, Kind: marked("finding")}, ResultObservation, settledFinding},
		{"a finding and a committed build", CommitMarker{State: StateRunning, Kind: marked("finding"), Version: version, DashboardID: pendingDashboard}, ResultObservation, settledSaved},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := PendingResultOf(c.marker)
			if !ok || got.Kind != c.kind || got.Settled != c.settled || got.Version != c.marker.Version || got.DashboardID != c.marker.DashboardID {
				t.Fatalf("PendingResultOf(%+v) = %+v, %v; want %s settled %s", c.marker, got, ok, c.kind, c.settled)
			}
		})
	}
}

func TestOnlyARunningOrCancelingRunWithAMarkerHasAPendingResult(t *testing.T) {
	for _, m := range []CommitMarker{
		{State: StateRunning},
		{State: StateRunning, Kind: marked("version")},
		{State: StateQueued, Kind: marked("version")},
		{State: StateSucceeded, Kind: marked("version")},
		{State: StateFailed, Kind: marked("proposal")},
	} {
		if got, ok := PendingResultOf(m); ok {
			t.Errorf("PendingResultOf(%+v) = %+v, want none", m, got)
		}
	}
}

func TestACommittedBuildReadsCommittedBeforeTheRunSucceeds(t *testing.T) {
	cases := []struct {
		name string
		row  dbsqlc.ListAgentRequestBuildStateRow
		want BuildState
	}{
		{"a committed build", dbsqlc.ListAgentRequestBuildStateRow{RunState: string(StateRunning), ResultKind: string(ResultNone), CommittedKind: marked("version"), CommittedVersion: pgtype.Int4{Int32: 1, Valid: true}}, BuildCommitted},
		{"a committed build whose dashboard was deleted", dbsqlc.ListAgentRequestBuildStateRow{RunState: string(StateRunning), ResultKind: string(ResultNone), CommittedKind: marked("version")}, BuildNone},
		{"a proposed build", dbsqlc.ListAgentRequestBuildStateRow{RunState: string(StateRunning), ResultKind: string(ResultNone), CommittedKind: marked("proposal")}, BuildProposed},
		{"a run that saved a finding and still builds", dbsqlc.ListAgentRequestBuildStateRow{RunState: string(StateRunning), ResultKind: string(ResultNone), CommittedKind: marked("finding"), Saves: pgtype.Int4{Int32: 1, Valid: true}}, BuildBuilding},
		{"a run with no marker", dbsqlc.ListAgentRequestBuildStateRow{RunState: string(StateRunning), ResultKind: string(ResultNone)}, BuildNone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := buildStateOf(buildFactsOf(c.row)); got != c.want {
				t.Fatalf("build state %s, want %s", got, c.want)
			}
		})
	}
}

func TestAListedRunShowsItsCommittedBuildBeforeItSucceeds(t *testing.T) {
	row := dbsqlc.ListAgentRequestsByRow{
		State: string(StateRunning), Status: string(StatusRunning), ResultKind: string(ResultNone), Intent: string(IntentAsk),
		CommittedKind: marked("version"), CommittedVersion: pgtype.Int4{Int32: 1, Valid: true}, CommittedDashboardID: pendingDashboard,
	}
	out := (&RunDesk{}).summary(row, auth.Principal{}, buildState{state: BuildCommitted}, nil)
	if out.State != StateRunning || out.ResultKind != ResultVersion || out.Intent != IntentApply || out.URL != nil {
		t.Fatalf("state %s, result %s, intent %s, url %v", out.State, out.ResultKind, out.Intent, out.URL)
	}
	if out.ResultVersion == nil || *out.ResultVersion != 1 || out.DashboardID == nil || *out.DashboardID != pendingDashboard.String() {
		t.Fatalf("result version %v, dashboard %v, want version 1 of the committed dashboard", out.ResultVersion, out.DashboardID)
	}
}

func TestAPendingAnswerReadsAsAnAnswerUntilItHasAnObservation(t *testing.T) {
	p, _ := PendingResultOf(CommitMarker{State: StateRunning, Kind: marked("finding")})
	intent, kind := IntentAsk, ResultNone
	var version *int
	var dashboard *string
	p.applyTo(pendingView{intent: &intent, resultKind: &kind, resultVersion: &version, dashboardID: &dashboard}, pgtype.UUID{})
	if kind != ResultAnswer || intent != IntentAsk || version != nil || dashboard != nil {
		t.Fatalf("kind %s, intent %s, version %v, dashboard %v", kind, intent, version, dashboard)
	}
	p.applyTo(pendingView{intent: &intent, resultKind: &kind, resultVersion: &version, dashboardID: &dashboard}, pendingObservation)
	if kind != ResultObservation {
		t.Fatalf("kind %s, want observation once the run has one", kind)
	}
}

func TestADashboardRevisionReadsItsCommittedVersionBeforeItSucceeds(t *testing.T) {
	row := dbsqlc.AgentRequest{
		DashboardID: pendingDashboard, State: string(StateRunning), Intent: string(IntentApply), ResultKind: string(ResultNone),
		CommittedKind: marked("version"), CommittedVersion: pgtype.Int4{Int32: 3, Valid: true}, CommittedDashboardID: pendingDashboard,
	}
	rev := revisionFromRow(row)
	if rev.State != StateRunning || rev.ResultKind != ResultVersion || rev.ResultVersion == nil || *rev.ResultVersion != 3 || rev.DashboardID != pendingDashboard.String() {
		t.Fatalf("revision state %s, result %s, version %v, dashboard %s", rev.State, rev.ResultKind, rev.ResultVersion, rev.DashboardID)
	}

	row.CommittedKind, row.CommittedVersion, row.CommittedDashboardID = marked("proposal"), pgtype.Int4{}, pgtype.UUID{}
	if rev := revisionFromRow(row); rev.ResultKind != ResultProposal || rev.ResultVersion != nil {
		t.Fatalf("proposed revision result %s, version %v", rev.ResultKind, rev.ResultVersion)
	}
}
