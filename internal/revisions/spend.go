package revisions

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
)

type Settings interface {
	For(ctx context.Context) (config.WorkspaceSettings, error)
}

func WithSettings(settings Settings) Option {
	return func(s *Service) { s.settings = settings }
}

func (s *Service) DailySpendLimit(ctx context.Context) (float64, bool, error) {
	if s.settings == nil {
		return 0, false, nil
	}
	workspace, err := s.settings.For(ctx)
	if err != nil {
		return 0, false, err
	}
	return workspace.AgentDailyMaxCostUSD, workspace.AgentDailyMaxCostUSD > 0, nil
}

func (s *Service) spendLimitShownTo(ctx context.Context, row dbsqlc.AgentRequest, caller auth.Principal) *float64 {
	if FailureCode(row.FailureCode.String) != FailureDailySpendLimit || !caller.Role.AtLeast(auth.RoleAdmin) {
		return nil
	}
	limit, set, err := s.DailySpendLimit(ctx)
	if err != nil || !set {
		return nil
	}
	return &limit
}

func utcDayStart(now time.Time) time.Time {
	y, m, d := now.UTC().Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func (s *Service) SpentToday(ctx context.Context) (float64, error) {
	spent, err := s.db.Queries().BuiltinSpendSince(ctx, pgtype.Timestamptz{Time: utcDayStart(time.Now()), Valid: true})
	if err != nil {
		return 0, fmt.Errorf("sum today's agent spend: %w", err)
	}
	return spent, nil
}

func checksDailySpend(c Claimant, row dbsqlc.AgentRequest) bool {
	return c.Kind == AssignBuiltin && assigneeOf(row).builtin() && row.ClaimEpoch == 1
}

func (s *Service) dailySpendRefusal(ctx context.Context, c Claimant, row dbsqlc.AgentRequest) (outcome, bool) {
	if !checksDailySpend(c, row) {
		return outcome{}, false
	}
	limit, ok, err := s.DailySpendLimit(ctx)
	if err != nil {
		s.logger.ErrorContext(ctx, "read the daily agent spend limit; the run does not start", logattrs.Failure("agent_daily_spend_limit_unread", err, logAttrs(row)...)...)
		return outcome{message: FailureMessage(FailureDailySpendUnread, SourceOf(row)), code: "agent_daily_spend_unread", failure: FailureDailySpendUnread}, true
	}
	if !ok {
		return outcome{}, false
	}
	spent, err := s.SpentToday(ctx)
	if err != nil {
		s.logger.ErrorContext(ctx, "check the daily agent spend; the run does not start", logattrs.Failure("agent_daily_spend_failed", err, logAttrs(row)...)...)
		return outcome{message: FailureMessage(FailureDailySpendUnread, SourceOf(row)), code: "agent_daily_spend_unread", failure: FailureDailySpendUnread}, true
	}
	if spent < limit {
		return outcome{}, false
	}
	return outcome{message: FailureMessage(FailureDailySpendLimit, SourceOf(row)), code: "agent_daily_spend_limit", failure: FailureDailySpendLimit}, true
}
