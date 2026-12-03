package revisions

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
)

func WithDailySpendLimit(usd float64) Option {
	return func(s *Service) { s.dailyMaxCostUSD = usd }
}

func (s *Service) DailySpendLimit() (float64, bool) {
	return s.dailyMaxCostUSD, s.dailyMaxCostUSD > 0
}

func (s *Service) spendLimitShownTo(row dbsqlc.AgentRequest, caller auth.Principal) *float64 {
	limit, set := s.DailySpendLimit()
	if !set || FailureCode(row.FailureCode.String) != FailureDailySpendLimit || !caller.Role.AtLeast(auth.RoleAdmin) {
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
	limit, ok := s.DailySpendLimit()
	if !ok || !checksDailySpend(c, row) {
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
