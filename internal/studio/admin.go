package studio

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/forbidden"
)

func (s *Service) PauseAll(ctx context.Context, by auth.Principal) (int, error) {
	return s.moveAll(ctx, by, ActionPauseAll, StatePausedAdmin, auditPauseAll)
}

func (s *Service) ResumeAll(ctx context.Context, by auth.Principal) (int, error) {
	return s.moveAll(ctx, by, ActionResumeAll, StateActive, auditResumeAll)
}

func (s *Service) moveAll(ctx context.Context, by auth.Principal, a Action, to State, event audit.Action) (int, error) {
	if by.Role != auth.RoleAdmin {
		return 0, forbidden.Need(folders.ErrForbidden, forbidden.NeedsRole(string(auth.RoleAdmin)))
	}
	var moved []dbsqlc.Agent
	err := s.store.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		var err error
		moved, err = q.MoveSavedAgentsState(ctx, dbsqlc.MoveSavedAgentsStateParams{ToState: string(to), FromStates: Machine.From(a)})
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Action: event, Target: audit.Target{Kind: "saved_agent"}, Data: map[string]any{"count": len(moved)}})
	})
	if err != nil {
		return 0, fmt.Errorf("%s: %w", a, err)
	}
	s.Logger.InfoContext(ctx, "saved agents moved together", slog.String("actor_id", by.ID), slog.String("action", string(a)), slog.Int("count", len(moved)))
	return len(moved), nil
}
