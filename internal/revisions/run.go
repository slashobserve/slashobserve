package revisions

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

type Run struct {
	ID                     pgtype.UUID
	WorkspaceID            pgtype.UUID
	DashboardID            pgtype.UUID
	CommentID              pgtype.UUID
	Status                 string
	State                  string
	Attempts               int32
	CheckFailures          int32
	LeaseUntil             pgtype.Timestamptz
	ResultVersion          pgtype.Int4
	ResultKind             string
	BuildSavedAt           pgtype.Timestamptz
	CommittedKind          pgtype.Text
	CommittedVersion       pgtype.Int4
	CommittedDashboardID   pgtype.UUID
	Error                  pgtype.Text
	FailureCode            pgtype.Text
	RequestedByKind        string
	RequestedByID          pgtype.UUID
	RequestedByName        string
	RequestedByEmail       pgtype.Text
	CreatedAt              pgtype.Timestamptz
	StartedAt              pgtype.Timestamptz
	FinishedAt             pgtype.Timestamptz
	RunUsage               []byte
	Draft                  []byte
	Suggestion             []byte
	CancelRequestedAt      pgtype.Timestamptz
	CanceledByKind         pgtype.Text
	CanceledByID           pgtype.UUID
	CanceledByName         pgtype.Text
	ConcludeRequestedAt    pgtype.Timestamptz
	ContinuesID            pgtype.UUID
	RetriesID              pgtype.UUID
	RerunOf                pgtype.UUID
	AppliesFindingID       pgtype.UUID
	Title                  pgtype.Text
	PinnedAt               pgtype.Timestamptz
	ArchivedAt             pgtype.Timestamptz
	Trigger                string
	AssignedKind           string
	AssignedID             pgtype.UUID
	ClaimedBy              pgtype.Text
	ClaimEpoch             int32
	ObservationID          pgtype.UUID
	ThreadMessageID        pgtype.UUID
	ThreadContext          pgtype.Text
	ThreadRepliedAt        pgtype.Timestamptz
	ThreadReplyAbandonedAt pgtype.Timestamptz
	ChatID                 pgtype.UUID
	ClientID               pgtype.UUID
	Intent                 string
	Kind                   string
	Investigation          bool
	ReadRestricted         bool
	Model                  pgtype.Text
	Effort                 pgtype.Text
	Input                  Input
	steps                  []byte
}

func RunOf(row dbsqlc.AgentRequest) Run {
	return Run{
		ID: row.ID, WorkspaceID: row.WorkspaceID, DashboardID: row.DashboardID, CommentID: row.CommentID,
		Status: row.Status, State: row.State, Attempts: row.Attempts, CheckFailures: row.CheckFailures, LeaseUntil: row.LeaseUntil,
		ResultVersion: row.ResultVersion, ResultKind: row.ResultKind, BuildSavedAt: row.BuildSavedAt,
		CommittedKind: row.CommittedKind, CommittedVersion: row.CommittedVersion, CommittedDashboardID: row.CommittedDashboardID,
		Error: row.Error, FailureCode: row.FailureCode,
		RequestedByKind: row.RequestedByKind, RequestedByID: row.RequestedByID, RequestedByName: row.RequestedByName, RequestedByEmail: row.RequestedByEmail,
		CreatedAt: row.CreatedAt, StartedAt: row.StartedAt, FinishedAt: row.FinishedAt,
		RunUsage: row.RunUsage, Draft: row.Draft, Suggestion: row.Suggestion,
		CancelRequestedAt: row.CancelRequestedAt, CanceledByKind: row.CanceledByKind, CanceledByID: row.CanceledByID, CanceledByName: row.CanceledByName,
		ConcludeRequestedAt: row.ConcludeRequestedAt,
		ContinuesID:         row.ContinuesID, RetriesID: row.RetriesID, RerunOf: row.RerunOf, AppliesFindingID: row.AppliesFindingID,
		Title: row.Title, PinnedAt: row.PinnedAt, ArchivedAt: row.ArchivedAt, Trigger: row.Trigger,
		AssignedKind: row.AssignedKind, AssignedID: row.AssignedID, ClaimedBy: row.ClaimedBy, ClaimEpoch: row.ClaimEpoch,
		ObservationID: row.ObservationID, ThreadMessageID: row.ThreadMessageID, ThreadContext: row.ThreadContext,
		ThreadRepliedAt: row.ThreadRepliedAt, ThreadReplyAbandonedAt: row.ThreadReplyAbandonedAt,
		ChatID: row.ChatID, ClientID: row.ClientID, Intent: row.Intent, Kind: row.Kind,
		Investigation: row.Investigation, ReadRestricted: row.ReadRestricted, Model: row.Model, Effort: row.Effort,
		Input: Input{
			Prompt: row.Prompt, Origin: row.Origin, OriginClient: row.OriginClient, TimeZone: row.TimeZone, AsOf: row.AsOf,
			ContextFrom: row.ContextFrom, ContextTo: row.ContextTo, Scope: row.Scope, Context: row.Context,
			PanelID: row.PanelID, Anchor: row.Anchor, BlockID: row.BlockID, BaseVersion: row.BaseVersion,
			SubjectObservationID: row.SubjectObservationID, ContinueNote: row.ContinueNote, ExtraCalls: row.ExtraCalls, BuildNew: row.BuildNew,
		},
		steps: row.Steps,
	}
}

func RunResult(row dbsqlc.AgentRequest, err error) (Run, error) {
	return RunOf(row), err
}

func RunsResult(rows []dbsqlc.AgentRequest, err error) ([]Run, error) {
	return RunsOf(rows), err
}

func RunsOf(rows []dbsqlc.AgentRequest) []Run {
	runs := make([]Run, len(rows))
	for i, row := range rows {
		runs[i] = RunOf(row)
	}
	return runs
}

const stepEvent = "step"

type Event struct {
	Kind   string
	Tool   string
	Status string
	Data   json.RawMessage
	At     time.Time
}

func (r Run) Events() ([]Event, error) {
	if len(r.steps) == 0 {
		return nil, nil
	}
	var recorded []map[string]json.RawMessage
	if err := json.Unmarshal(r.steps, &recorded); err != nil {
		return nil, fmt.Errorf("decode the steps of a run: %w", err)
	}
	events := make([]Event, len(recorded))
	for i, step := range recorded {
		event := Event{Kind: stepEvent}
		for key, target := range map[string]any{"tool": &event.Tool, "status": &event.Status, "at": &event.At} {
			if raw, ok := step[key]; ok {
				if err := json.Unmarshal(raw, target); err != nil {
					return nil, fmt.Errorf("decode the %s of step %d: %w", key, i+1, err)
				}
				delete(step, key)
			}
		}
		data, err := json.Marshal(step)
		if err != nil {
			return nil, fmt.Errorf("encode step %d: %w", i+1, err)
		}
		event.Data = data
		events[i] = event
	}
	return events, nil
}

func (e Event) Step() (Step, error) {
	var step Step
	if err := json.Unmarshal(e.Data, &step); err != nil {
		return Step{}, fmt.Errorf("decode a step event: %w", err)
	}
	step.Tool, step.Status, step.At = e.Tool, e.Status, e.At
	return step, nil
}

func (r Run) Steps() ([]Step, error) {
	events, err := r.Events()
	if err != nil {
		return nil, err
	}
	steps := make([]Step, 0, len(events))
	for _, event := range events {
		if event.Kind != stepEvent {
			continue
		}
		step, err := event.Step()
		if err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}
	return steps, nil
}
