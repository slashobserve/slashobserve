package revisions

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

type Intent string

const (
	IntentAsk     Intent = "ask"
	IntentApply   Intent = "apply"
	IntentSuggest Intent = "suggest"
)

type RunShape struct {
	Intent          Intent
	Kind            string
	BaseVersion     pgtype.Int4
	CommentID       pgtype.UUID
	ThreadMessageID pgtype.UUID
	DashboardID     pgtype.UUID
	ObservationID   pgtype.UUID
	SubjectID       pgtype.UUID
	Investigation   bool
	InChat          bool
}

func (r RunShape) Source() Source {
	switch {
	case r.Intent == IntentSuggest:
		return SourceSuggest
	case r.Intent == IntentApply && !r.BaseVersion.Valid:
		return SourceObserve
	case r.Intent == IntentApply && (r.CommentID.Valid || r.ThreadMessageID.Valid):
		return SourceComment
	case r.Intent == IntentApply:
		return SourcePrompt
	case r.Kind == KindInvestigate:
		return SourceInvestigate
	}
	return SourceObserve
}

func shapeOfRow(row dbsqlc.AgentRequest) RunShape {
	return RunShape{
		Intent:          Intent(row.Intent),
		Kind:            row.Kind,
		BaseVersion:     row.BaseVersion,
		CommentID:       row.CommentID,
		ThreadMessageID: row.ThreadMessageID,
		DashboardID:     row.DashboardID,
		ObservationID:   row.ObservationID,
		SubjectID:       row.SubjectObservationID,
		Investigation:   row.Investigation,
		InChat:          row.ChatID.Valid,
	}
}

func SourceOf(row dbsqlc.AgentRequest) Source {
	return shapeOfRow(row).Source()
}

func listedSource(row dbsqlc.ListAgentRequestsByRow) Source {
	return listedShape(row).Source()
}

func listedShape(row dbsqlc.ListAgentRequestsByRow) RunShape {
	return RunShape{
		Intent:          Intent(row.Intent),
		Kind:            row.Kind,
		BaseVersion:     row.BaseVersion,
		CommentID:       row.CommentID,
		ThreadMessageID: row.ThreadMessageID,
		DashboardID:     row.DashboardID,
		ObservationID:   row.ObservationID,
		SubjectID:       row.SubjectObservationID,
		Investigation:   row.Investigation,
		InChat:          row.ChatID.Valid,
	}
}

func PrivateAsk(row dbsqlc.AgentRequest) bool {
	return chatAsk(row) && !row.ObservationID.Valid
}

func AskedPrivately(row dbsqlc.AgentRequest) bool {
	return chatAsk(row) && !row.Investigation
}

// SharedPrivately is a chat answer its requester shares into a thread (ShareRun): a chat ask that is not an investigation, or a private investigation.
func SharedPrivately(row dbsqlc.AgentRequest) bool {
	return AskedPrivately(row) || PrivateAsk(row)
}

func chatAsk(row dbsqlc.AgentRequest) bool {
	return Intent(row.Intent) == IntentAsk && row.ChatID.Valid
}

func InvestigatesWithoutObservation(row dbsqlc.AgentRequest) bool {
	return row.Kind == KindInvestigate && !row.ObservationID.Valid && !row.SubjectObservationID.Valid && !row.ThreadMessageID.Valid && !row.ChatID.Valid
}
