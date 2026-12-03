package revisions

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

const (
	committedFinding  = "finding"
	committedProposal = "proposal"

	settledSaved    = "saved"
	settledProposed = "proposed"
	settledFinding  = "finding"
)

type CommitMarker struct {
	State       State
	Kind        pgtype.Text
	Version     pgtype.Int4
	DashboardID pgtype.UUID
}

func MarkerOf(row dbsqlc.AgentRequest) CommitMarker {
	return CommitMarker{State: State(row.State), Kind: row.CommittedKind, Version: row.CommittedVersion, DashboardID: row.CommittedDashboardID}
}

// A commit and the run's success are two transactions, so between them a run reads running with its version, proposal or finding already written; every read of a run reports the result its marker says it succeeds with.
type PendingResult struct {
	Kind        ResultKind
	Settled     string
	Version     pgtype.Int4
	DashboardID pgtype.UUID
}

func PendingResultOf(m CommitMarker) (PendingResult, bool) {
	if !holdsSession(m.State) || !m.Kind.Valid {
		return PendingResult{}, false
	}
	p := PendingResult{Kind: ResultVersion, Settled: settledSaved, Version: m.Version, DashboardID: m.DashboardID}
	switch m.Kind.String {
	case committedFinding:
		p.Kind = ResultObservation
		if !m.Version.Valid {
			p.Settled = settledFinding
		}
	case committedProposal:
		p.Kind, p.Settled = ResultProposal, settledProposed
	default:
		if !m.Version.Valid {
			return PendingResult{}, false
		}
	}
	return p, true
}

func (p PendingResult) ResultKind(observation pgtype.UUID) ResultKind {
	return ReportedResultKind(string(p.Kind), observation)
}

func (p PendingResult) Intent(stored Intent) Intent {
	if p.Version.Valid {
		return IntentApply
	}
	return stored
}

type pendingView struct {
	intent        *Intent
	resultKind    *ResultKind
	resultVersion **int
	dashboardID   **string
}

func (p PendingResult) applyTo(v pendingView, observation pgtype.UUID) {
	*v.resultKind = p.ResultKind(observation)
	*v.intent = p.Intent(*v.intent)
	if *v.resultVersion == nil && p.Version.Valid {
		n := int(p.Version.Int32)
		*v.resultVersion = &n
	}
	if *v.dashboardID == nil && p.DashboardID.Valid {
		*v.dashboardID = optionalUUID(p.DashboardID)
	}
}
