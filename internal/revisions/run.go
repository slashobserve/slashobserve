package revisions

import (
	"context"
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
	AppliesRunID           pgtype.UUID
	Title                  pgtype.Text
	PinnedAt               pgtype.Timestamptz
	ArchivedAt             pgtype.Timestamptz
	Trigger                string
	AssignedKind           string
	AssignedID             pgtype.UUID
	AgentID                pgtype.UUID
	ClaimEpoch             int32
	ObservationID          pgtype.UUID
	ThreadMessageID        pgtype.UUID
	ThreadContext          pgtype.Text
	ThreadRepliedAt        pgtype.Timestamptz
	ThreadReplyAbandonedAt pgtype.Timestamptz
	ChatID                 pgtype.UUID
	ClientID               pgtype.UUID
	ConversationID         pgtype.UUID
	MessageID              pgtype.UUID
	ThreadID               pgtype.UUID
	Intent                 string
	Kind                   string
	RunKind                string
	RunOrigin              string
	Investigation          bool
	ReadRestricted         bool
	HasFinding             bool
	Model                  pgtype.Text
	Effort                 pgtype.Text
	Input                  Input
}

func RunOf(row dbsqlc.RunRow) (Run, error) {
	var input Input
	if len(row.Input) > 0 {
		if err := json.Unmarshal(row.Input, &input); err != nil {
			return Run{}, fmt.Errorf("decode the input of run %s: %w", row.ID, err)
		}
	}
	input.Prompt, input.SubjectObservationID = row.Prompt, row.SubjectObservationID
	return Run{
		ID: row.ID, WorkspaceID: row.WorkspaceID, DashboardID: row.DashboardID, CommentID: row.CommentID,
		Status: string(State(row.State).Status()), State: row.State, Attempts: row.Attempts, CheckFailures: row.CheckFailures, LeaseUntil: row.LeaseUntil,
		ResultVersion: row.ResultVersion, ResultKind: row.ResultKind, BuildSavedAt: row.BuildSavedAt,
		CommittedKind: row.CommittedKind, CommittedVersion: row.CommittedVersion, CommittedDashboardID: row.CommittedDashboardID,
		Error: row.Error, FailureCode: row.FailureCode,
		RequestedByKind: row.RequestedByKind, RequestedByID: row.RequestedByID, RequestedByName: row.RequestedByName, RequestedByEmail: row.RequestedByEmail,
		CreatedAt: row.CreatedAt, StartedAt: row.StartedAt, FinishedAt: row.FinishedAt,
		RunUsage: row.RunUsage, Draft: row.Draft, Suggestion: row.Suggestion,
		CancelRequestedAt: row.CancelRequestedAt, CanceledByKind: row.CanceledByKind, CanceledByID: row.CanceledByID, CanceledByName: row.CanceledByName,
		ConcludeRequestedAt: row.ConcludeRequestedAt,
		ContinuesID:         row.ContinuesID, RetriesID: row.RetriesID, RerunOf: row.RerunOf,
		AppliesFindingID: row.AppliesFindingID, AppliesRunID: row.AppliesRunID,
		Title: row.Title, PinnedAt: row.PinnedAt, ArchivedAt: row.ArchivedAt, Trigger: row.Trigger,
		AssignedKind: row.AssignedKind, AssignedID: row.AssignedID, AgentID: row.AgentID, ClaimEpoch: row.ClaimEpoch,
		ObservationID: row.ObservationID, ThreadMessageID: row.ThreadMessageID, ThreadContext: row.ThreadContext,
		ThreadRepliedAt: row.ThreadRepliedAt, ThreadReplyAbandonedAt: row.ThreadReplyAbandonedAt,
		ChatID: row.ChatID, ClientID: row.ClientID, ConversationID: row.ConversationID, MessageID: row.MessageID, ThreadID: row.ThreadID,
		Intent: row.Intent, Kind: row.Kind, RunKind: row.RunKind, RunOrigin: row.RunOrigin, Investigation: row.Investigation, ReadRestricted: row.ReadRestricted, HasFinding: row.HasFinding,
		Model: row.Model, Effort: row.Effort,
		Input: input,
	}, nil
}

func RunResult(row dbsqlc.RunRow, err error) (Run, error) {
	if err != nil {
		return Run{}, err
	}
	return RunOf(row)
}

func RunsResult(rows []dbsqlc.RunRow, err error) ([]Run, error) {
	if err != nil {
		return nil, err
	}
	return RunsOf(rows)
}

func RunsOf(rows []dbsqlc.RunRow) ([]Run, error) {
	runs := make([]Run, len(rows))
	for i, row := range rows {
		run, err := RunOf(row)
		if err != nil {
			return nil, err
		}
		runs[i] = run
	}
	return runs, nil
}

const stepEvent = "step"

type Event struct {
	Kind   string
	Tool   string
	Status string
	Data   json.RawMessage
	At     time.Time
}

func (r Run) Events(ctx context.Context, q *dbsqlc.Queries) ([]Event, error) {
	rows, err := q.ListRunEvents(ctx, r.ID)
	if err != nil {
		return nil, fmt.Errorf("read the events of a run: %w", err)
	}
	events := make([]Event, len(rows))
	for i, row := range rows {
		events[i] = Event{Kind: row.Kind, Tool: row.Tool, Status: row.Status, Data: row.Data, At: row.At.Time}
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

func (r Run) Steps(ctx context.Context, q *dbsqlc.Queries) ([]Step, error) {
	events, err := r.Events(ctx, q)
	if err != nil {
		return nil, err
	}
	return StepsOf(events)
}

func StepsOf(events []Event) ([]Step, error) {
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
	return latestStepsOfEachAttempt(steps, MaxSteps), nil
}

func latestStepsOfEachAttempt(steps []Step, limit int) []Step {
	seen := map[int]int{}
	keep := make([]bool, len(steps))
	for i := len(steps) - 1; i >= 0; i-- {
		attempt := steps[i].Attempt
		if seen[attempt] < limit {
			seen[attempt]++
			keep[i] = true
		}
	}
	kept := steps[:0:0]
	for i, step := range steps {
		if keep[i] {
			kept = append(kept, step)
		}
	}
	return kept
}

type stepColumns struct {
	tool   pgtype.Text
	status pgtype.Text
	data   []byte
}

func stepEventOf(st Step) (stepColumns, error) {
	encoded, err := json.Marshal(st)
	if err != nil {
		return stepColumns{}, fmt.Errorf("encode a step: %w", err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		return stepColumns{}, fmt.Errorf("encode a step: %w", err)
	}
	delete(fields, "tool")
	delete(fields, "status")
	delete(fields, "at")
	data, err := json.Marshal(fields)
	if err != nil {
		return stepColumns{}, fmt.Errorf("encode a step: %w", err)
	}
	return stepColumns{
		tool:   pgtype.Text{String: st.Tool, Valid: st.Tool != ""},
		status: pgtype.Text{String: st.Status, Valid: st.Status != ""},
		data:   data,
	}, nil
}

func seedStep(ctx context.Context, q *dbsqlc.Queries, run pgtype.UUID, st Step) error {
	columns, err := stepEventOf(st)
	if err != nil {
		return err
	}
	if _, err := q.SeedRunStep(ctx, dbsqlc.SeedRunStepParams{ID: run, Tool: columns.tool, Status: columns.status, Data: columns.data}); err != nil {
		return fmt.Errorf("seed a step: %w", err)
	}
	return nil
}
