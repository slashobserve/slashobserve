package revisions

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func (s *Service) sweep(ctx context.Context, q *dbsqlc.Queries, savepoint db.Savepoint) error {
	ids, err := q.LockExhaustedRuns(ctx, dbsqlc.LockExhaustedRunsParams{FromStates: RunMachine.From(ActionExhaust), MaxAttempts: MaxAttempts})
	if err != nil {
		return fmt.Errorf("lock exhausted agent requests: %w", err)
	}
	exhausted, err := endRuns(ctx, q, ids, StateFailed, ExhaustedMessage, FailureLeaseExpired, nil)
	if err != nil {
		return fmt.Errorf("fail exhausted agent requests: %w", err)
	}
	if ids, err = q.LockCanceledRuns(ctx, RunMachine.From(ActionSettle)); err != nil {
		return fmt.Errorf("lock canceled agent requests: %w", err)
	}
	settled, err := endRuns(ctx, q, ids, StateCanceled, CanceledMessage, FailureCanceled, nil)
	if err != nil {
		return fmt.Errorf("settle canceled agent requests: %w", err)
	}
	if ids, err = q.LockUnclaimedRuns(ctx, dbsqlc.LockUnclaimedRunsParams{FromStates: RunMachine.From(ActionExpire), UnclaimedSeconds: UnclaimedFor.Seconds()}); err != nil {
		return fmt.Errorf("lock unclaimed agent requests: %w", err)
	}
	expired, err := endRuns(ctx, q, ids, StateFailed, UnclaimedMessage, FailureAgentUnavailable, nil)
	if err != nil {
		return fmt.Errorf("expire unclaimed agent requests: %w", err)
	}
	for _, group := range []struct {
		rows   []Run
		action Action
	}{{exhausted, ActionExhaust}, {settled, ActionSettle}, {expired, ActionExpire}} {
		for _, row := range group.rows {
			if err := s.recordEnded(ctx, q, savepoint, row, group.action); err != nil {
				return err
			}
		}
	}
	if err := s.retryThreadReplies(ctx, q, savepoint); err != nil {
		return err
	}
	s.deleteExpiredBuilds(ctx, savepoint)
	return nil
}

const AgentOffMessage = "the built-in agent was turned off for this workspace before the run started"

func (s *Service) RefuseQueuedBuiltIn(ctx context.Context, q *dbsqlc.Queries, savepoint db.Savepoint) error {
	if err := q.LockRunQueue(ctx, workspace.LockKey(ctx, "agent_requests:claim")); err != nil {
		return fmt.Errorf("lock agent request claims: %w", err)
	}
	rows, err := q.LockQueuedBuiltInRuns(ctx)
	if err != nil {
		return fmt.Errorf("lock queued built-in runs: %w", err)
	}
	var canceling, refusing []pgtype.UUID
	for _, row := range rows {
		if row.CancelRequested {
			canceling = append(canceling, row.ID)
		} else {
			refusing = append(refusing, row.ID)
		}
	}
	settled, err := endRuns(ctx, q, canceling, StateCanceled, CanceledMessage, FailureCanceled, nil)
	if err != nil {
		return fmt.Errorf("settle canceled queued built-in runs: %w", err)
	}
	refused, err := endRuns(ctx, q, refusing, StateFailed, AgentOffMessage, FailureAgentOff, nil)
	if err != nil {
		return fmt.Errorf("refuse queued built-in runs: %w", err)
	}
	for _, group := range []struct {
		rows   []Run
		action Action
	}{{settled, ActionSettle}, {refused, ActionExpire}} {
		for _, row := range group.rows {
			if err := s.recordEnded(ctx, q, savepoint, row, group.action); err != nil {
				return err
			}
		}
	}
	return nil
}

const AgentDeletedMessage = "the agent this run was assigned to was deleted before the run finished"

// EndRunsOfDeletedAgent ends every unfinished run of an agent about to be deleted, inside the delete's transaction, because the delete nulls agent_id and would make each one a built-in run.
func (s *Service) EndRunsOfDeletedAgent(ctx context.Context, q *dbsqlc.Queries, savepoint db.Savepoint, agentID pgtype.UUID) ([]Run, error) {
	if err := q.LockRunQueue(ctx, workspace.LockKey(ctx, "agent_requests:claim")); err != nil {
		return nil, fmt.Errorf("lock agent request claims: %w", err)
	}
	rows, err := q.LockUnfinishedRunsOfAgent(ctx, agentID)
	if err != nil {
		return nil, fmt.Errorf("lock the unfinished runs of the agent: %w", err)
	}
	var canceling, failing []pgtype.UUID
	for _, row := range rows {
		state := State(row.State)
		switch {
		case (state == StateCanceling || row.CancelRequested) && slices.Contains(RunMachine.From(ActionSettle), row.State):
			canceling = append(canceling, row.ID)
		case slices.Contains(RunMachine.From(ActionExpire), row.State):
			failing = append(failing, row.ID)
		}
	}
	settled, err := endRuns(ctx, q, canceling, StateCanceled, CanceledMessage, FailureCanceled, nil)
	if err != nil {
		return nil, fmt.Errorf("settle the canceled runs of the agent: %w", err)
	}
	failed, err := endRuns(ctx, q, failing, StateFailed, AgentDeletedMessage, FailureAgentUnavailable, nil)
	if err != nil {
		return nil, fmt.Errorf("fail the runs of the agent: %w", err)
	}
	for _, group := range []struct {
		rows   []Run
		action Action
	}{{settled, ActionSettle}, {failed, ActionExpire}} {
		for _, row := range group.rows {
			if err := s.recordEnded(ctx, q, savepoint, row, group.action); err != nil {
				return nil, err
			}
		}
	}
	return append(settled, failed...), nil
}

func (s *Service) retryThreadReplies(ctx context.Context, q *dbsqlc.Queries, savepoint db.Savepoint) error {
	if s.conversations == nil {
		return nil
	}
	due, err := s.conversations.RetryReplies(ctx, q)
	if err != nil {
		return err
	}
	for _, row := range due {
		s.replyInThread(ctx, savepoint, row)
	}
	return nil
}

func (s *Service) abandonThreadReplies(ctx context.Context, q *dbsqlc.Queries) (int64, error) {
	if s.conversations == nil {
		return 0, nil
	}
	return s.conversations.AbandonReplies(ctx, q)
}

func (s *Service) Sweep(ctx context.Context) error {
	started := time.Now()
	var abandoned int64
	err := s.db.InTxWithSavepoints(ctx, func(q *dbsqlc.Queries, savepoint db.Savepoint) error {
		if err := q.LockRunQueue(ctx, workspace.LockKey(ctx, "agent_requests:claim")); err != nil {
			return fmt.Errorf("lock agent request claims: %w", err)
		}
		if err := s.sweep(ctx, q, savepoint); err != nil {
			return err
		}
		var err error
		abandoned, err = s.abandonThreadReplies(ctx, q)
		return err
	})
	if err != nil {
		return err
	}
	s.claimSweep.For(ctx).swept(started)
	if abandoned > 0 {
		s.metrics.ThreadRepliesAbandoned(int(abandoned))
		s.logger.WarnContext(ctx, "gave up posting thread replies of finished agent requests", slog.Int64("replies", abandoned), slog.String("reply_state", string(ReplyAbandoned)))
	}
	return nil
}
