package revisions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/origin"
)

const (
	runKindAsk         = "ask"
	runKindInvestigate = "investigate"
	runKindBuild       = "build"
	runKindRevise      = "revise"

	runOriginPerson  = "person"
	runOriginMention = "mention"
	runOriginAgent   = "agent"
	runOriginSystem  = "system"
)

type newRun struct {
	id         pgtype.UUID
	chat       pgtype.UUID
	thread     priorThread
	kind       string
	intent     Intent
	by         auth.Principal
	assignee   Assignee
	trigger    string
	dashboard  pgtype.UUID
	appliesRun pgtype.UUID
	continues  pgtype.UUID
	retries    pgtype.UUID
	model      pgtype.Text
	effort     pgtype.Text
	input      Input
	clientID   pgtype.UUID
	conclude   bool
}

func askKind(investigation bool) string {
	if investigation {
		return runKindInvestigate
	}
	return runKindAsk
}

func runOrigin(trigger string, input Input) string {
	switch trigger {
	case runOriginMention:
		return runOriginMention
	case "schedule", "webhook":
		return runOriginAgent
	}
	if agent := decodeScope(input.Scope).Agent; agent != nil && agent.TriggerID != "" {
		return runOriginAgent
	}
	return runOriginPerson
}

func insertRun(ctx context.Context, q *dbsqlc.Queries, p newRun) (Run, error) {
	requesterID, err := db.ParseUUID(p.by.ID)
	if err != nil {
		return Run{}, fmt.Errorf("requester id: %w", err)
	}
	agentID, err := agentOfRun(ctx, q, p.assignee, p.input)
	if err != nil {
		return Run{}, err
	}
	id := p.id
	if !id.Valid {
		id = pgtype.UUID{Bytes: uuid.New(), Valid: true}
	}
	input := p.input
	input.Retry = p.retries.Valid
	if err := input.Validate(); err != nil {
		return Run{}, err
	}
	origin := runOrigin(p.trigger, input)
	conversation := p.chat
	var message, thread pgtype.UUID
	if post, ok := postFrom(ctx); ok && !p.chat.Valid {
		conversation = post.ConversationID
		if message, thread, err = insertPost(ctx, q, post, p, origin); err != nil {
			return Run{}, err
		}
	} else if !p.chat.Valid && p.thread.conversation.Valid {
		conversation, message, thread = p.thread.conversation, p.thread.message, p.thread.id
	}
	if p.chat.Valid {
		if message, err = insertChatTurn(ctx, q, id, p, requesterID); err != nil {
			return Run{}, err
		}
		if thread, err = placeChatTurn(ctx, q, p, origin, message); err != nil {
			return Run{}, err
		}
		input.Prompt = ""
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return Run{}, fmt.Errorf("encode run input: %w", err)
	}
	rerun := p.retries
	if !rerun.Valid {
		rerun = rerunOf(ctx)
	}
	if _, err := q.InsertRun(ctx, dbsqlc.InsertRunParams{
		ID:              id,
		ConversationID:  conversation,
		MessageID:       message,
		ThreadID:        thread,
		Kind:            p.kind,
		Intent:          string(p.intent),
		AgentID:         agentID,
		RequestedByKind: string(p.by.Kind),
		RequestedByID:   requesterID,
		RequestedByName: p.by.Name,
		Origin:          origin,
		DashboardID:     p.dashboard,
		AppliesRunID:    p.appliesRun,
		ContinuesID:     p.continues,
		RerunOf:         rerun,
		Model:           p.model,
		Effort:          p.effort,
		Input:           encoded,
		Conclude:        p.conclude,
	}); err != nil {
		return Run{}, err
	}
	return getRun(ctx, q, id)
}

func insertChatTurn(ctx context.Context, q *dbsqlc.Queries, id pgtype.UUID, p newRun, requesterID pgtype.UUID) (pgtype.UUID, error) {
	refs := []byte("{}")
	if len(p.input.Context) > 0 {
		encoded, err := json.Marshal(map[string]json.RawMessage{"objects": p.input.Context})
		if err != nil {
			return pgtype.UUID{}, fmt.Errorf("encode chat turn references: %w", err)
		}
		refs = encoded
	}
	var client pgtype.Text
	if p.clientID.Valid {
		client = pgtype.Text{String: p.clientID.String(), Valid: true}
	}
	message, err := q.InsertChatTurnMessage(ctx, dbsqlc.InsertChatTurnMessageParams{
		ID:             id,
		ConversationID: p.chat,
		AuthorKind:     string(p.by.Kind),
		AuthorID:       requesterID,
		AuthorName:     p.by.Name,
		AuthorEmail:    pgtype.Text{String: p.by.Email, Valid: p.by.Email != ""},
		Origin:         p.input.Origin,
		OriginClient:   p.input.OriginClient,
		Body:           p.input.Prompt,
		Refs:           refs,
		ClientID:       client,
	})
	if err != nil {
		return pgtype.UUID{}, clientIDTaken(err, p.clientID, "record the chat turn")
	}
	return message, nil
}

func agentOfRun(ctx context.Context, q *dbsqlc.Queries, assignee Assignee, input Input) (pgtype.UUID, error) {
	if agent := decodeScope(input.Scope).Agent; agent != nil {
		id, err := db.ParseUUID(agent.ID)
		if err != nil {
			return pgtype.UUID{}, fmt.Errorf("saved agent id: %w", err)
		}
		return id, nil
	}
	if assignee.builtin() {
		return pgtype.UUID{}, nil
	}
	params := dbsqlc.AgentOfAssigneeParams{Kind: string(assignee.Kind), ID: assignee.ID}
	id, err := q.AgentOfAssignee(ctx, params)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, fmt.Errorf("read the agent of the assignee: %w", err)
	}
	for _, suffixed := range []bool{false, true} {
		id, err = q.InsertAgentOfAssignee(ctx, dbsqlc.InsertAgentOfAssigneeParams{ID: params.ID, Kind: params.Kind, Suffixed: suffixed})
		if errors.Is(err, pgx.ErrNoRows) {
			id, err = q.AgentOfAssignee(ctx, params)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			break
		}
	}
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("give the assignee an agent: %w", err)
	}
	return id, nil
}

func getRun(ctx context.Context, q *dbsqlc.Queries, id pgtype.UUID) (Run, error) {
	return RunResult(q.GetRun(ctx, id))
}

func getRuns(ctx context.Context, q *dbsqlc.Queries, ids []pgtype.UUID) ([]Run, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return RunsResult(q.GetRuns(ctx, ids))
}

func requestInput(ctx context.Context, prompt string) Input {
	originKind, originClient := origin.From(ctx).Columns()
	return Input{
		Prompt: prompt, Origin: originKind, OriginClient: originClient,
		TimeZone: timeZoneColumn(ctx), AsOf: asOfColumn(ctx), Scope: scopeColumn(ctx), Context: contextColumn(ctx),
	}
}

func runOfFinding(ctx context.Context, q *dbsqlc.Queries, finding pgtype.UUID) (pgtype.UUID, error) {
	if !finding.Valid {
		return pgtype.UUID{}, nil
	}
	run, err := q.RunOfFinding(ctx, finding)
	if errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, ErrFindingNotFound
	}
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("read the run of the applied answer: %w", err)
	}
	return run, nil
}

func endRuns(ctx context.Context, q *dbsqlc.Queries, ids []pgtype.UUID, state State, message string, code FailureCode, usage []byte) ([]Run, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	ended, err := q.EndRuns(ctx, dbsqlc.EndRunsParams{
		Ids: ids, EndedState: string(state), Error: pgtype.Text{String: message, Valid: true}, FailureCode: failureText(code), Usage: usage,
	})
	if err != nil {
		return nil, fmt.Errorf("end runs: %w", err)
	}
	return getRuns(ctx, q, ended)
}

func settleHeld(ctx context.Context, q *dbsqlc.Queries, claimed Run, usage []byte) (Run, error) {
	id, err := q.LockHeldRunToSettle(ctx, dbsqlc.LockHeldRunToSettleParams{ID: claimed.ID, ClaimEpoch: claimed.ClaimEpoch, FromStates: RunMachine.From(ActionSettle)})
	if err != nil {
		return Run{}, err
	}
	ended, err := endRuns(ctx, q, []pgtype.UUID{id}, StateCanceled, CanceledMessage, FailureCanceled, usage)
	if err != nil {
		return Run{}, err
	}
	if len(ended) == 0 {
		return Run{}, pgx.ErrNoRows
	}
	return ended[0], nil
}

func releaseHeld(ctx context.Context, q *dbsqlc.Queries, claimed Run, checkFailed bool) (Run, error) {
	id, err := q.ReleaseRun(ctx, dbsqlc.ReleaseRunParams{ID: claimed.ID, ClaimEpoch: claimed.ClaimEpoch, FromStates: RunMachine.From(ActionRelease), CheckFailed: checkFailed})
	if err != nil {
		return Run{}, err
	}
	return getRun(ctx, q, id)
}

type ListedRun struct {
	dbsqlc.ListRunsByRow
	Input Input
}

func listedRuns(rows []dbsqlc.ListRunsByRow) ([]ListedRun, error) {
	listed := make([]ListedRun, len(rows))
	for i, row := range rows {
		listed[i] = ListedRun{ListRunsByRow: row}
		if len(row.Input) == 0 {
			continue
		}
		if err := json.Unmarshal(row.Input, &listed[i].Input); err != nil {
			return nil, fmt.Errorf("decode the input of run %s: %w", row.ID, err)
		}
	}
	return listed, nil
}
