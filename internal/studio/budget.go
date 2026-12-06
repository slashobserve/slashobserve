package studio

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

var errStateMoved = errors.New("saved agent changed state before the move")

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func monthStart(now time.Time) time.Time {
	utc := now.UTC()
	return time.Date(utc.Year(), utc.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func (s *Service) spendOf(ctx context.Context, rows []dbsqlc.Agent) (map[pgtype.UUID]float64, error) {
	ids := make([]pgtype.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	found, err := s.store.db.Queries().SavedAgentSpendSince(ctx, dbsqlc.SavedAgentSpendSinceParams{
		AgentIds: ids,
		Since:    pgtype.Timestamptz{Time: monthStart(s.now()), Valid: true},
	})
	if err != nil {
		return nil, fmt.Errorf("sum the month's spend of saved agents: %w", err)
	}
	out := make(map[pgtype.UUID]float64, len(found))
	for _, f := range found {
		out[f.AgentID] = f.CostUsd
	}
	return out, nil
}

type budgetMove struct {
	action Action
	to     State
	event  audit.Action
}

func budgetMoveOf(state State, spent, monthlyCap float64) (budgetMove, bool) {
	switch {
	case state == StateActive && spent >= monthlyCap:
		return budgetMove{ActionBudgetPause, StatePausedBudget, auditPauseBudget}, true
	case state == StatePausedBudget && spent < monthlyCap:
		return budgetMove{ActionBudgetResume, StateActive, auditResumeBudget}, true
	}
	return budgetMove{}, false
}

func (s *Service) settle(ctx context.Context, row dbsqlc.Agent, spent float64) (dbsqlc.Agent, error) {
	mv, due := budgetMoveOf(State(row.State), spent, row.MonthlyCapUsd)
	if !due {
		return row, nil
	}
	verify := func(current dbsqlc.Agent) error {
		if _, ok := Machine.Find(State(current.State), mv.action); !ok {
			return errStateMoved
		}
		return nil
	}
	data := map[string]any{"spent_usd": spent, "monthly_cap_usd": row.MonthlyCapUsd}
	moved, err := s.store.setState(ctx, row.ID, mv.to, mv.event, data, verify)
	switch {
	case errors.Is(err, errStateMoved), errors.Is(err, ErrNotFound):
		return row, nil
	case err != nil:
		return row, err
	}
	s.Logger.InfoContext(ctx, "saved agent budget state changed",
		slog.String("saved_agent_id", row.ID.String()), slog.String("state", moved.State), slog.Float64("spent_usd", spent))
	return moved, nil
}

func (s *Service) resettle(ctx context.Context, row dbsqlc.Agent, changed []string) (dbsqlc.Agent, error) {
	if !slices.Contains(changed, "monthly_cap_usd") {
		return row, nil
	}
	spend, err := s.spendOf(ctx, []dbsqlc.Agent{row})
	if err != nil {
		return row, err
	}
	return s.settle(ctx, row, spend[row.ID])
}

func (s *Service) EnforceBudgets(ctx context.Context) error {
	rows, err := s.store.db.Queries().ListSavedAgentsInStates(ctx, []string{string(StateActive), string(StatePausedBudget)})
	if err != nil {
		return fmt.Errorf("list saved agents to check their budgets: %w", err)
	}
	if len(rows) == 0 {
		return nil
	}
	spend, err := s.spendOf(ctx, rows)
	if err != nil {
		return err
	}
	var errs []error
	for _, row := range rows {
		if _, err := s.settle(ctx, row, spend[row.ID]); err != nil {
			errs = append(errs, fmt.Errorf("saved agent %s: %w", row.ID, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Service) withinBudget(ctx context.Context, row dbsqlc.Agent) (float64, bool, error) {
	spend, err := s.spendOf(ctx, []dbsqlc.Agent{row})
	if err != nil {
		return 0, false, err
	}
	spent := spend[row.ID]
	if spent < row.MonthlyCapUsd {
		return row.MonthlyCapUsd - spent, true, nil
	}
	if _, err := s.settle(ctx, row, spent); err != nil {
		return 0, false, err
	}
	return 0, false, nil
}

func budgetSpentMessage(row dbsqlc.Agent) string {
	return fmt.Sprintf("%s has used its monthly budget of $%.2f; it runs again when the month turns (UTC) or its budget is raised", row.Name, row.MonthlyCapUsd)
}
