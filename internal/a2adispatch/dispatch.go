package a2adispatch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/a2a"
	"github.com/slashobserve/slashobserve/internal/agent/tools"
	"github.com/slashobserve/slashobserve/internal/claims"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/egress"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/studio"
)

const (
	Job       = "a2a_dispatch"
	Every     = 5 * time.Second
	PollEvery = 15 * time.Second

	// The scheduler starts jobs on its own tick, so a poll a little short of PollEvery is due.
	pollSlack    = 2 * time.Second
	probeEvery   = time.Minute
	agentsAtOnce = 4
	cleanupFor   = 5 * time.Second
)

type Agents interface {
	A2AAuth(ctx context.Context, row dbsqlc.Agent) (a2a.Auth, error)
	SetReachable(ctx context.Context, id pgtype.UUID, reachable bool) error
}

type Finisher interface {
	Finish(ctx context.Context, req revisions.Request, in tools.RunFinish) (tools.RunFinished, error)
}

type Config struct {
	DB       *db.DB
	Claims   *claims.Service
	Runs     *revisions.Service
	Agents   Agents
	Finisher Finisher
	Egress   *egress.Client
	Logger   *slog.Logger
	Now      func() time.Time
}

type Dispatcher struct {
	db       *db.DB
	claims   *claims.Service
	runs     *revisions.Service
	agents   Agents
	finisher Finisher
	egress   *egress.Client
	logger   *slog.Logger
	now      func() time.Time

	mu     sync.Mutex
	polled map[pgtype.UUID]map[string]time.Time
	probed map[pgtype.UUID]time.Time
	dialed map[pgtype.UUID]dialed
}

type dialed struct {
	stamp time.Time
	agent a2a.Agent
}

type record struct {
	TaskID    string `json:"task_id"`
	ContextID string `json:"context_id,omitempty"`
}

func New(c Config) *Dispatcher {
	if c.DB == nil || c.Claims == nil || c.Runs == nil || c.Agents == nil || c.Finisher == nil || c.Egress == nil {
		panic("a2adispatch.New needs a database, the claims and runs services, the A2A agents, a finisher and the egress client")
	}
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return &Dispatcher{
		db: c.DB, claims: c.Claims, runs: c.Runs, agents: c.Agents, finisher: c.Finisher, egress: c.Egress, logger: c.Logger, now: c.Now,
		polled: map[pgtype.UUID]map[string]time.Time{}, probed: map[pgtype.UUID]time.Time{}, dialed: map[pgtype.UUID]dialed{},
	}
}

func (d *Dispatcher) Pass(ctx context.Context) error {
	agents, err := d.db.Queries().ListA2AAgents(ctx)
	if err != nil {
		return fmt.Errorf("list the A2A agents: %w", err)
	}
	slots := make(chan struct{}, agentsAtOnce)
	errs := make([]error, len(agents))
	var wg sync.WaitGroup
	for i, row := range agents {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			errs[i] = d.serve(ctx, row)
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

func claimerOf(row dbsqlc.Agent) claims.Claimer {
	return claims.Claimer{Kind: revisions.AssignA2A, ID: row.ID.String()}
}

func (d *Dispatcher) serve(ctx context.Context, row dbsqlc.Agent) error {
	c := claimerOf(row)
	rows, err := d.db.Queries().ListHeldRuns(ctx, revisions.Claimant{Kind: c.Kind, ID: c.ID}.Key())
	if err != nil {
		return fmt.Errorf("list the runs A2A agent %s holds: %w", row.ID, err)
	}
	held := make([]revisions.Run, 0, len(rows))
	for _, r := range rows {
		run, err := revisions.RunOf(r)
		if err != nil {
			return err
		}
		held = append(held, run)
	}
	d.keepPolled(row.ID, held)
	unreachable := studio.State(row.State) == studio.StateUnreachable
	if len(held) == 0 && unreachable {
		d.probe(ctx, row)
		return nil
	}
	agent, err := d.dial(ctx, row)
	if err != nil {
		d.logger.WarnContext(ctx, "A2A agent cannot be called", logattrs.Failure("a2a_dial_failed", err, slog.String("saved_agent_id", row.ID.String()))...)
		return nil
	}
	for _, run := range held {
		d.follow(ctx, row, agent, run)
	}
	if unreachable {
		d.probe(ctx, row)
		return nil
	}
	d.dispatch(ctx, row, agent)
	return nil
}

func (d *Dispatcher) dial(ctx context.Context, row dbsqlc.Agent) (a2a.Agent, error) {
	d.mu.Lock()
	cached, ok := d.dialed[row.ID]
	d.mu.Unlock()
	if ok && cached.stamp.Equal(row.UpdatedAt.Time) {
		return cached.agent, nil
	}
	card, err := a2a.ParseCard(row.Card, row.AllowPrivate)
	if err != nil {
		return nil, err
	}
	auth, err := d.agents.A2AAuth(ctx, row)
	if err != nil {
		return nil, err
	}
	agent, err := a2a.Dial(ctx, d.egress, card, a2a.Options{Auth: auth, AllowPrivate: row.AllowPrivate})
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.dialed[row.ID] = dialed{stamp: row.UpdatedAt.Time, agent: agent}
	d.mu.Unlock()
	return agent, nil
}

func (d *Dispatcher) probe(ctx context.Context, row dbsqlc.Agent) {
	now := d.now()
	d.mu.Lock()
	last, ok := d.probed[row.ID]
	if ok && now.Sub(last) < probeEvery {
		d.mu.Unlock()
		return
	}
	d.probed[row.ID] = now
	d.mu.Unlock()
	if _, err := a2a.FetchCard(ctx, d.egress, row.CardUrl.String, row.AllowPrivate); err != nil {
		return
	}
	d.reachable(ctx, row, true)
}

func (d *Dispatcher) reachable(ctx context.Context, row dbsqlc.Agent, reachable bool) {
	state := studio.State(row.State)
	if reachable == (state != studio.StateUnreachable) {
		return
	}
	if err := d.agents.SetReachable(cleanup(ctx), row.ID, reachable); err != nil {
		d.logger.WarnContext(ctx, "record whether an A2A agent answers", logattrs.Failure("a2a_reachability_failed", err, slog.String("saved_agent_id", row.ID.String()))...)
	}
}

func runKey(run revisions.Run) string {
	return fmt.Sprintf("%s/%d", run.ID, run.ClaimEpoch)
}

func (d *Dispatcher) keepPolled(agent pgtype.UUID, held []revisions.Run) {
	d.mu.Lock()
	defer d.mu.Unlock()
	before := d.polled[agent]
	kept := make(map[string]time.Time, len(held))
	for _, run := range held {
		if at, ok := before[runKey(run)]; ok {
			kept[runKey(run)] = at
		}
	}
	d.polled[agent] = kept
}

func (d *Dispatcher) markPolled(agent pgtype.UUID, run revisions.Run, at time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.polled[agent] == nil {
		d.polled[agent] = map[string]time.Time{}
	}
	d.polled[agent][runKey(run)] = at
}

func (d *Dispatcher) due(agent pgtype.UUID, run revisions.Run) bool {
	now := d.now()
	d.mu.Lock()
	last, ok := d.polled[agent][runKey(run)]
	d.mu.Unlock()
	if ok && now.Sub(last) < PollEvery-pollSlack {
		return false
	}
	d.markPolled(agent, run, now)
	return true
}

func (d *Dispatcher) taskOf(ctx context.Context, run revisions.Run) (record, error) {
	raw, err := d.db.Queries().GetRunA2A(ctx, dbsqlc.GetRunA2AParams{ID: run.ID, ClaimEpoch: run.ClaimEpoch})
	if err != nil {
		return record{}, fmt.Errorf("read the A2A task of run %s: %w", run.ID, err)
	}
	var rec record
	if string(raw) != "null" {
		if err := json.Unmarshal(raw, &rec); err != nil {
			return record{}, fmt.Errorf("decode the A2A task of run %s: %w", run.ID, err)
		}
	}
	return rec, nil
}

func (d *Dispatcher) storeTask(ctx context.Context, run revisions.Run, task a2a.Task) (bool, error) {
	raw, err := json.Marshal(record{TaskID: task.ID, ContextID: task.ContextID})
	if err != nil {
		return false, err
	}
	stored, err := d.db.Queries().SetRunA2A(ctx, dbsqlc.SetRunA2AParams{A2a: raw, ID: run.ID, ClaimEpoch: run.ClaimEpoch})
	return stored == 1, err
}

func cleanup(ctx context.Context) context.Context {
	out, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupFor)
	context.AfterFunc(out, cancel)
	return out
}

func transportFailed(err error) bool {
	return errors.Is(err, a2a.ErrUnreachable)
}

func cut(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}
