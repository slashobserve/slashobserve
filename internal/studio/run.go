package studio

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/observations"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

const lastRuns = 10

type Runs interface {
	Start(ctx context.Context, by auth.Principal, req revisions.StartRequest) (revisions.Started, error)
	SavedAgentRuns(ctx context.Context, agentID string, limit int) ([]revisions.SavedAgentRun, error)
}

func (s *Service) RunNow(ctx context.Context, by auth.Principal, id pgtype.UUID) (Started, error) {
	row, err := s.open(ctx, by, id)
	if err != nil {
		return Started{}, err
	}
	if s.offFor(ctx, row) {
		return Started{}, &InvalidInputError{Code: ReasonBuiltinAgentOff, Message: row.Name + " cannot run: " + ReasonText(ReasonBuiltinAgentOff)}
	}
	if err := permit(by, row, ActionRun); err != nil {
		return Started{}, err
	}
	owner, err := s.prepareRun(ctx, by, row)
	if err != nil {
		return Started{}, err
	}
	run, err := s.queueRun(ctx, owner, row, runVia{by: by, cause: "Run now", still: func(current dbsqlc.Agent) error { return permit(by, current, ActionRun) }})
	if err != nil {
		return Started{}, err
	}
	if err := s.noteRun(ctx, row, run.ID.String()); err != nil {
		s.Logger.WarnContext(ctx, "run of a saved agent was not audited",
			slog.String("saved_agent_id", row.ID.String()), slog.Any("cause", err))
	}
	s.Logger.InfoContext(ctx, "saved agent run started",
		slog.String("actor_id", by.ID), slog.String("saved_agent_id", row.ID.String()), slog.String("run_id", run.ID.String()))
	return Started{RunID: run.ID.String(), State: revisions.State(run.State), ChatID: run.ConversationID.String(), ThreadID: run.ThreadID.String()}, nil
}

type runVia struct {
	triggerID   string
	triggerKind string
	summary     string
	hop         int
	by          auth.Principal
	cause       string
	still       func(current dbsqlc.Agent) error
}

func (s *Service) prepareRun(ctx context.Context, by auth.Principal, row dbsqlc.Agent) (auth.Principal, error) {
	owner, err := s.ownerOf(ctx, by, row)
	switch {
	case errors.Is(err, auth.ErrPrincipalGone):
		return auth.Principal{}, s.stop(ctx, row, "its owner no longer exists", err)
	case err != nil:
		return auth.Principal{}, err
	}
	if err := s.checkScope(ctx, owner, row.DatasourceUids, row.FolderIds); err != nil {
		var lost *InvalidInputError
		if errors.As(err, &lost) {
			return auth.Principal{}, s.stop(ctx, row, lost.Message, err)
		}
		return auth.Principal{}, err
	}
	if isA2A(row) {
		return owner, nil
	}
	if err := s.checkPriced(ctx, textPtr(row.Model)); err != nil {
		return auth.Principal{}, err
	}
	switch within, err := s.withinBudget(ctx, row); {
	case err != nil:
		return auth.Principal{}, err
	case !within:
		return auth.Principal{}, &InvalidInputError{Code: CodeBudgetSpent, Message: budgetSpentMessage(row)}
	}
	return owner, nil
}

func (s *Service) queueRun(ctx context.Context, owner auth.Principal, row dbsqlc.Agent, via runVia) (revisions.Started, error) {
	observation, err := s.observationOf(ctx, owner, row)
	if err != nil {
		return revisions.Started{}, err
	}
	conversation, err := s.conversationOf(ctx, row.ID)
	if err != nil {
		return revisions.Started{}, err
	}
	var run revisions.Started
	err = s.store.exclusive(ctx, row.ID, func(current dbsqlc.Agent) error {
		if err := via.still(current); err != nil {
			return err
		}
		remaining := current.CostCapUsd
		if !isA2A(current) {
			left, err := s.remainingOf(ctx, current)
			if err != nil {
				return err
			}
			remaining = left
		}
		if remaining <= 0 {
			return errOverBudget
		}
		scope := scopeOf(current, remaining)
		scope.TriggerID, scope.Hop = via.triggerID, via.hop
		post, err := postFor(conversation, current, via)
		if err != nil {
			return err
		}
		run, err = s.Runs.Start(revisions.WithPost(revisions.WithAgent(ctx, scope), post), owner, requestFor(current, observation, via.cause))
		return err
	})
	if err == nil {
		if err := s.store.db.Queries().TouchConversation(ctx, conversation); err != nil {
			s.Logger.WarnContext(ctx, "saved agent chat was not marked as changed", slog.String("saved_agent_id", row.ID.String()), slog.Any("cause", err))
		}
	}
	if !errors.Is(err, errOverBudget) {
		return run, err
	}
	within, err := s.withinBudget(ctx, row)
	switch {
	case err != nil:
		return run, err
	case within:
		return run, &InvalidInputError{Code: CodeBudgetSpent, Message: budgetHeldMessage(row)}
	}
	return run, &InvalidInputError{Code: CodeBudgetSpent, Message: budgetSpentMessage(row)}
}

func scopeOf(row dbsqlc.Agent, remaining float64) revisions.AgentScope {
	return revisions.AgentScope{ID: row.ID.String(), Name: row.Name, Tools: row.Tools, FolderIDs: uuidStrings(row.FolderIds), CostCapUSD: min(row.CostCapUsd, remaining), A2A: isA2A(row)}
}

func requestFor(row dbsqlc.Agent, observation pgtype.UUID, cause string) revisions.StartRequest {
	kind, observationID, instructions := revisions.KindInvestigate, observation.String(), row.Instructions.String
	if isA2A(row) {
		instructions = cause
	}
	req := revisions.StartRequest{Prompt: &instructions, Kind: &kind, ObservationID: &observationID}
	if len(row.DatasourceUids) > 0 {
		req.DatasourceUIDs = &row.DatasourceUids
	}
	req.Model, req.Effort = textPtr(row.Model), textPtr(row.Effort)
	return req
}

var errAlreadyAttached = errors.New("saved agent already has an observation")

func (s *Service) observationOf(ctx context.Context, owner auth.Principal, row dbsqlc.Agent) (pgtype.UUID, error) {
	if row.ObservationID.Valid {
		return row.ObservationID, nil
	}
	var existing pgtype.UUID
	created, err := s.Observations.CreateWith(ctx, owner, observations.CreateInput{Title: row.Name}, func(q *dbsqlc.Queries, id pgtype.UUID) error {
		current, err := q.LockSavedAgent(ctx, row.ID)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return err
		case current.ObservationID.Valid:
			existing = current.ObservationID
			return errAlreadyAttached
		}
		_, err = q.SetSavedAgentObservation(ctx, dbsqlc.SetSavedAgentObservationParams{ID: row.ID, ObservationID: id})
		return err
	})
	switch {
	case errors.Is(err, errAlreadyAttached):
		return existing, nil
	case err != nil:
		return pgtype.UUID{}, err
	}
	var id pgtype.UUID
	if err := id.Scan(created.ID); err != nil {
		return pgtype.UUID{}, err
	}
	return id, nil
}

func (s *Service) noteRun(ctx context.Context, row dbsqlc.Agent, runID string) error {
	return s.store.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		return record(ctx, q, auditRun, row, map[string]any{"run_id": runID})
	})
}

var errNotStoppable = errors.New("saved agent is not in a state that can be stopped")

func (s *Service) stop(ctx context.Context, row dbsqlc.Agent, why string, cause error) error {
	verify := func(current dbsqlc.Agent) error {
		if _, ok := Machine.Find(State(current.State), ActionStop); !ok {
			return errNotStoppable
		}
		return nil
	}
	_, err := s.store.setState(ctx, row.ID, StateStoppedLostAccess, auditStop, map[string]any{}, verify)
	switch {
	case errors.Is(err, errNotStoppable), errors.Is(err, ErrNotFound):
		return &InvalidInputError{Code: CodeStopped, Message: why, Cause: cause}
	case err != nil:
		return fmt.Errorf("stop saved agent that lost access: %w", err)
	}
	s.Logger.WarnContext(ctx, "saved agent stopped", slog.String("saved_agent_id", row.ID.String()), slog.String("why", why), slog.Any("cause", cause))
	return &InvalidInputError{Code: CodeStopped, Message: fmt.Sprintf("%s is stopped: %s", row.Name, why), Cause: cause}
}

func (s *Service) Admit(ctx context.Context, agentID string) error {
	var id pgtype.UUID
	if err := id.Scan(agentID); err != nil {
		return &revisions.SavedAgentRefusal{Message: "the saved agent this run was started for does not exist"}
	}
	row, err := s.store.get(ctx, id)
	switch {
	case errors.Is(err, ErrNotFound):
		return &revisions.SavedAgentRefusal{Message: "the saved agent this run was started for was deleted"}
	case err != nil:
		return err
	}
	if s.offFor(ctx, row) {
		return &revisions.SavedAgentRefusal{Message: row.Name + " cannot run: " + ReasonText(ReasonBuiltinAgentOff)}
	}
	if why, blocked := noRunReasons[State(row.State)]; blocked {
		return &revisions.SavedAgentRefusal{Message: row.Name + " " + why}
	}
	if isA2A(row) {
		return s.admitOwner(ctx, row)
	}
	if within, err := s.withinBudget(ctx, row); err != nil {
		return err
	} else if !within {
		return &revisions.SavedAgentRefusal{Message: budgetSpentMessage(row) + ", so this run did not start"}
	}
	switch priced, err := s.Priced(ctx, textPtr(row.Model)); {
	case err != nil:
		return err
	case !priced:
		return &revisions.SavedAgentRefusal{Message: row.Name + ": " + unpricedMessage}
	}
	return s.admitOwner(ctx, row)
}

func (s *Service) admitOwner(ctx context.Context, row dbsqlc.Agent) error {
	owner, err := s.Principals.Principal(ctx, auth.PrincipalKind(row.OwnerKind), row.OwnerID.String())
	switch {
	case errors.Is(err, auth.ErrPrincipalGone):
		return s.refuseAndStop(ctx, row, "its owner no longer exists", err)
	case err != nil:
		return err
	}
	err = s.checkScope(ctx, owner, row.DatasourceUids, row.FolderIds)
	var lost *InvalidInputError
	switch {
	case errors.As(err, &lost):
		return s.refuseAndStop(ctx, row, lost.Message, err)
	case err != nil:
		return err
	}
	return nil
}

func (s *Service) refuseAndStop(ctx context.Context, row dbsqlc.Agent, why string, cause error) error {
	err := s.stop(ctx, row, why, cause)
	var stopped *InvalidInputError
	if errors.As(err, &stopped) && stopped.Code == CodeStopped {
		return &revisions.SavedAgentRefusal{Message: stopped.Message}
	}
	return err
}

func (s *Service) runsOf(ctx context.Context, row dbsqlc.Agent) ([]Run, error) {
	found, err := s.Runs.SavedAgentRuns(ctx, row.ID.String(), lastRuns)
	if err != nil {
		return nil, err
	}
	out := make([]Run, len(found))
	for i, r := range found {
		out[i] = Run{ID: r.ID, State: r.State, CreatedAt: r.CreatedAt, FinishedAt: r.FinishedAt, FailureCode: r.FailureCode}
	}
	return out, nil
}
