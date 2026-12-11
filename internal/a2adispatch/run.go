package a2adispatch

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/slashobserve/slashobserve/internal/a2a"
	"github.com/slashobserve/slashobserve/internal/agent/tools"
	"github.com/slashobserve/slashobserve/internal/claims"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/transcript"
)

const (
	messageRefused       = "the A2A agent refused the run"
	messageUnknownTask   = "the A2A agent could not say how its task stands"
	messageAuthRefused   = "the A2A agent refused this server's credentials"
	messageAuthRequired  = "the A2A agent asked for credentials this server cannot give it"
	messageAgentFailed   = "the A2A agent ended its task as failed"
	messageAgentRejected = "the A2A agent rejected the task"
	messageAgentCanceled = "the A2A agent canceled its task"
	messageCanceled      = "the run was canceled"
)

func (d *Dispatcher) dispatch(ctx context.Context, row dbsqlc.Agent, agent a2a.Agent) {
	c := claimerOf(row)
	for ctx.Err() == nil {
		taken, found, err := d.claims.Take(ctx, c)
		if err != nil {
			if !errors.Is(err, claims.ErrNotAWorker) && !cut(err) {
				d.logger.WarnContext(ctx, "take a run for an A2A agent", logattrs.Failure("a2a_take_failed", err, slog.String("saved_agent_id", row.ID.String()))...)
			}
			return
		}
		if !found || !d.handOff(ctx, row, agent, taken) {
			return
		}
	}
}

func (d *Dispatcher) handOff(ctx context.Context, row dbsqlc.Agent, agent a2a.Agent, taken claims.Taken) bool {
	run, req := taken.Claimed.Row, taken.Claimed.Request
	input, err := json.Marshal(transcript.Fit(runInput(run, req, row), transcript.DefaultTotal))
	if err != nil {
		d.release(ctx, row, run)
		return false
	}
	expires, _ := time.Parse(time.RFC3339, taken.Session.ExpiresAt)
	task, err := agent.Send(ctx, a2a.Handoff{
		ThreadID: threadOf(run),
		Cause:    req.Prompt,
		RunInput: input,
		Session:  a2a.Session{URL: taken.Session.URL, Token: taken.Session.Token, ExpiresAt: expires},
	}.Message())
	switch {
	case transportFailed(err):
		d.release(ctx, row, run)
		d.reachable(ctx, row, false)
		return false
	case cut(err):
		d.release(ctx, row, run)
		return false
	case errors.Is(err, a2a.ErrUnauthenticated):
		d.end(ctx, run, revisions.FailureA2AAuthRequired, messageAuthRefused)
		return true
	case err != nil:
		d.reachable(ctx, row, true)
		d.end(ctx, run, revisions.FailureAgentFailed, messageRefused)
		return true
	}
	d.reachable(ctx, row, true)
	d.markPolled(row.ID, run, d.now())
	if task.ID != "" {
		stored, err := d.storeTask(cleanup(ctx), run, task)
		if err != nil || !stored {
			d.logger.WarnContext(ctx, "keep the A2A task of a run", logattrs.Failure("a2a_task_store_failed", err, slog.String("agent_request_id", run.ID.String()))...)
			d.cancelTask(ctx, agent, task.ID)
			return true
		}
	}
	d.settle(ctx, row, agent, run, task)
	return true
}

func (d *Dispatcher) follow(ctx context.Context, row dbsqlc.Agent, agent a2a.Agent, run revisions.Run) {
	if !d.due(row.ID, run) {
		return
	}
	rec, err := d.taskOf(ctx, run)
	if err != nil {
		d.logger.WarnContext(ctx, "follow an A2A run", logattrs.Failure("a2a_task_read_failed", err, slog.String("agent_request_id", run.ID.String()))...)
		return
	}
	if rec.TaskID == "" {
		d.release(ctx, row, run)
		return
	}
	task, err := agent.Get(ctx, rec.TaskID)
	switch {
	case cut(err):
		return
	case transportFailed(err):
		d.reachable(ctx, row, false)
		return
	case errors.Is(err, a2a.ErrUnauthenticated):
		d.end(ctx, run, revisions.FailureA2AAuthRequired, messageAuthRefused)
		return
	case err != nil:
		d.reachable(ctx, row, true)
		d.cancelTask(ctx, agent, rec.TaskID)
		d.end(ctx, run, revisions.FailureAgentFailed, messageUnknownTask)
		return
	}
	d.reachable(ctx, row, true)
	if task.ID == "" {
		task.ID = rec.TaskID
	}
	d.settle(ctx, row, agent, run, task)
}

func (d *Dispatcher) settle(ctx context.Context, row dbsqlc.Agent, agent a2a.Agent, run revisions.Run, task a2a.Task) {
	switch a2a.Outcome(task.State) {
	case a2a.MoveCompleted:
		d.finish(ctx, row, run, tools.RunFinish{Outcome: string(revisions.StateSucceeded)})
	case a2a.MoveFailed:
		d.finish(ctx, row, run, tools.RunFinish{Outcome: string(revisions.StateFailed), Message: failedMessage(task)})
	case a2a.MoveCanceled:
		d.finish(ctx, row, run, tools.RunFinish{Outcome: string(revisions.StateFailed), Message: messageAgentCanceled})
	case a2a.MoveFailedAuth:
		d.cancelTask(ctx, agent, task.ID)
		d.end(ctx, run, revisions.FailureA2AAuthRequired, messageAuthRequired)
	default:
		d.renew(ctx, row, agent, run, task.ID)
	}
}

func failedMessage(task a2a.Task) string {
	switch {
	case task.Message != "":
		return task.Message
	case task.State == a2a.StateRejected:
		return messageAgentRejected
	}
	return messageAgentFailed
}

func (d *Dispatcher) renew(ctx context.Context, row dbsqlc.Agent, agent a2a.Agent, run revisions.Run, taskID string) {
	answer, err := d.claims.Report(ctx, claimerOf(row), claims.ReportInput{RunID: run.ID.String(), Attempt: int(run.Attempts), ClaimEpoch: int(run.ClaimEpoch)})
	switch {
	case errors.Is(err, claims.ErrNotYourRun), cut(err):
		return
	case err != nil:
		d.logger.WarnContext(ctx, "renew the lease of an A2A run", logattrs.Failure("a2a_renew_failed", err, slog.String("agent_request_id", run.ID.String()))...)
		return
	case !answer.Stop:
		return
	}
	d.cancelTask(ctx, agent, taskID)
	if answer.State == string(revisions.StateCanceling) {
		d.end(ctx, run, revisions.FailureCanceled, messageCanceled)
	}
}

func (d *Dispatcher) finish(ctx context.Context, row dbsqlc.Agent, run revisions.Run, in tools.RunFinish) {
	ctx = cleanup(ctx)
	runCtx, req, err := d.claims.ClaimedRun(ctx, claimerOf(row), run.ID.String(), int(run.Attempts), int(run.ClaimEpoch))
	if err == nil {
		_, err = d.finisher.Finish(runCtx, req, in)
	}
	if err != nil && !errors.Is(err, claims.ErrNotYourRun) {
		d.logger.WarnContext(ctx, "finish an A2A run", logattrs.Failure("a2a_finish_failed", err, slog.String("agent_request_id", run.ID.String()))...)
		return
	}
	d.claims.DropTokens(ctx, run)
}

func (d *Dispatcher) end(ctx context.Context, run revisions.Run, failure revisions.FailureCode, message string) {
	ctx = cleanup(ctx)
	if _, err := d.runs.End(ctx, run, revisions.Ending{Failure: failure, Message: message}); err != nil && !errors.Is(err, revisions.ErrLeaseLost) {
		d.logger.WarnContext(ctx, "end an A2A run", logattrs.Failure("a2a_end_failed", err, slog.String("agent_request_id", run.ID.String()))...)
		return
	}
	d.claims.DropTokens(ctx, run)
}

func (d *Dispatcher) release(ctx context.Context, row dbsqlc.Agent, run revisions.Run) {
	ctx = cleanup(ctx)
	if _, err := d.claims.Release(ctx, claimerOf(row), run.ID.String(), int(run.Attempts), int(run.ClaimEpoch)); err != nil && !errors.Is(err, claims.ErrNotYourRun) {
		d.logger.WarnContext(ctx, "hand an A2A run back", logattrs.Failure("a2a_release_failed", err, slog.String("agent_request_id", run.ID.String()))...)
	}
}

func (d *Dispatcher) cancelTask(ctx context.Context, agent a2a.Agent, taskID string) {
	if taskID == "" {
		return
	}
	if _, err := agent.Cancel(cleanup(ctx), taskID); err != nil {
		d.logger.DebugContext(ctx, "cancel an A2A task", slog.String("task_id", taskID), slog.Any("cause", err))
	}
}
