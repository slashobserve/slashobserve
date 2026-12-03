package revisions

import (
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	committedFinding  = "finding"
	committedProposal = "proposal"

	settledSaved    = "saved"
	settledProposed = "proposed"
	settledFinding  = "finding"
)

type commitMarker struct {
	state       State
	kind        pgtype.Text
	version     pgtype.Int4
	dashboardID pgtype.UUID
}

// A commit and the run's success are two transactions, so between them a run reads running with its version, proposal or finding already written; reads report the result its marker says it succeeds with.
type pendingResult struct {
	kind        ResultKind
	settled     string
	version     pgtype.Int4
	dashboardID pgtype.UUID
}

func pendingResultOf(m commitMarker) (pendingResult, bool) {
	if !holdsSession(m.state) || !m.kind.Valid {
		return pendingResult{}, false
	}
	p := pendingResult{kind: ResultVersion, settled: settledSaved, version: m.version, dashboardID: m.dashboardID}
	switch m.kind.String {
	case committedFinding:
		p.kind = ResultObservation
		if !m.version.Valid {
			p.settled = settledFinding
		}
	case committedProposal:
		p.kind, p.settled = ResultProposal, settledProposed
	default:
		if !m.version.Valid {
			return pendingResult{}, false
		}
	}
	return p, true
}

type pendingView struct {
	intent        *Intent
	resultKind    *ResultKind
	resultVersion **int
	dashboardID   **string
}

func (p pendingResult) applyTo(v pendingView, observation pgtype.UUID) {
	*v.resultKind = ReportedResultKind(string(p.kind), observation)
	if p.version.Valid {
		*v.intent = IntentApply
		if *v.resultVersion == nil {
			n := int(p.version.Int32)
			*v.resultVersion = &n
		}
	}
	if *v.dashboardID == nil && p.dashboardID.Valid {
		*v.dashboardID = optionalUUID(p.dashboardID)
	}
}
