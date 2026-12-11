package a2adispatch

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/a2a"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

type stream struct {
	epoch int32
	stop  context.CancelFunc
}

type streams struct {
	mu     sync.Mutex
	runs   map[pgtype.UUID]*stream
	closed bool
	wg     sync.WaitGroup
}

func newStreams() *streams {
	return &streams{runs: map[pgtype.UUID]*stream{}}
}

// start detaches the stream from the pass that hands the run over, since it outlives the pass; Close and the leader watch end it.
func (s *streams) start(ctx context.Context, run revisions.Run) (context.Context, context.CancelFunc, bool) {
	sctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		stop()
		return sctx, stop, false
	}
	if old := s.runs[run.ID]; old != nil {
		old.stop()
	}
	me := &stream{epoch: run.ClaimEpoch, stop: stop}
	s.runs[run.ID] = me
	context.AfterFunc(sctx, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.runs[run.ID] == me {
			delete(s.runs, run.ID)
		}
	})
	s.wg.Add(1)
	return sctx, stop, true
}

func (s *streams) live(run revisions.Run) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.runs[run.ID]
	return st != nil && st.epoch == run.ClaimEpoch
}

func (s *streams) stopUpTo(run revisions.Run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.runs[run.ID]; st != nil && st.epoch <= run.ClaimEpoch {
		st.stop()
	}
}

func (s *streams) close() {
	s.mu.Lock()
	s.closed = true
	for _, st := range s.runs {
		st.stop()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

type firstAnswer struct {
	task a2a.Task
	err  error
}

func taskOfEvent(ev a2a.Event) a2a.Task {
	return a2a.Task{ID: ev.TaskID, ContextID: ev.ContextID, State: ev.State, At: ev.At, Message: ev.Message}
}

func (d *Dispatcher) streamHandOff(ctx context.Context, row dbsqlc.Agent, agent a2a.Agent, run revisions.Run, rec record, msg a2a.Message) bool {
	sctx, stop, started := d.streams.start(ctx, run)
	if !started {
		d.unsent(ctx, row, run)
		return false
	}
	first := make(chan firstAnswer, 1)
	keep := make(chan bool, 1)
	go func() {
		defer d.streams.wg.Done()
		defer stop()
		d.follower(sctx, stop, row, agent, run, msg, first, keep)
	}()
	timer := time.NewTimer(d.sendFor)
	var got firstAnswer
	select {
	case got = <-first:
	case <-timer.C:
		stop()
		got = <-first
	case <-ctx.Done():
		stop()
		got = <-first
	}
	timer.Stop()
	taking, following := d.answered(ctx, row, agent, run, rec, got.task, got.err)
	keep <- following
	return taking
}

func (d *Dispatcher) follower(ctx context.Context, stop context.CancelFunc, row dbsqlc.Agent, agent a2a.Agent, run revisions.Run, msg a2a.Message, first chan<- firstAnswer, keep <-chan bool) {
	answered := false
	var taskID string
	var renewed time.Time
	for ev, err := range agent.Stream(ctx, msg) {
		if !answered {
			answered = true
			first <- firstAnswer{task: taskOfEvent(ev), err: err}
			if !<-keep {
				return
			}
			taskID, renewed = ev.TaskID, time.Now()
			go d.watch(ctx, stop)
			continue
		}
		if err != nil || !d.applyEvent(ctx, row, agent, run, taskID, ev, &renewed) {
			return
		}
	}
	if !answered {
		first <- firstAnswer{}
		<-keep
	}
}

func (d *Dispatcher) applyEvent(ctx context.Context, row dbsqlc.Agent, agent a2a.Agent, run revisions.Run, taskID string, ev a2a.Event, renewed *time.Time) bool {
	switch a2a.Outcome(ev.State) {
	case a2a.MoveNone:
		return true
	case a2a.MoveWorking:
		if time.Since(*renewed) < renewEvery {
			return true
		}
		*renewed = time.Now()
	}
	task := taskOfEvent(ev)
	task.ID = taskID
	return d.settle(ctx, row, agent, run, task)
}

func (d *Dispatcher) watch(ctx context.Context, stop context.CancelFunc) {
	tick := time.NewTicker(d.leaderFor / 2)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if d.leaderGone() {
				stop()
				return
			}
		}
	}
}
