package a2adispatch

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/a2a"
	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/clientgone"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/ratelimit"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const (
	PushRoute = "/a2a/push/:workspace_id/:run_id"

	pushPattern     = "POST /a2a/push/{workspace_id}/{run_id}"
	pushBytes       = 1 << 20
	pushesPerClient = 600
	pushesInTotal   = 6000
	// A client whose pushes keep failing verification is refused before it spends the total that real pushes share.
	pushMissesPerClient = 30
	applyFor            = 30 * time.Second
	seenFor             = 10 * time.Minute
	seenBytes           = 1 << 20
)

type target struct {
	in  workspace.Workspace
	run revisions.Run
	rec record
}

// Pushes applies a delivery in base rather than in its request, whose audit scope would attribute the settle to the agent's anonymous request instead of the server's job.
func (d *Dispatcher) Pushes(base context.Context, served workspace.Set) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(pushPattern, func(w http.ResponseWriter, r *http.Request) { d.push(base, served, w, r) })
	return mux
}

func (d *Dispatcher) push(base context.Context, served workspace.Set, w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	client := clientAddress(r)
	refused := d.pushMisses
	if !refused.Spent(ctx, client) {
		refused = d.pushLimit.Allow(ctx, client)
	}
	if refused != nil {
		w.Header().Set("Retry-After", strconv.Itoa(refused.RetryAfterSeconds(ctx)))
		writeError(w, http.StatusTooManyRequests, "rate_limited", "too many push deliveries")
		return
	}
	got, found, err := d.targetOf(ctx, served, r.PathValue("workspace_id"), r.PathValue("run_id"))
	if err != nil {
		d.failed(w, r, err)
		return
	}
	if !found || got.rec.Epoch != got.run.ClaimEpoch || !a2a.VerifyPush(r.Header.Get("Authorization"), got.rec.PushHash) {
		d.pushMisses.Allow(ctx, client)
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "unauthorized", "the push is not for a run this server follows")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, pushBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "the push could not be read")
		return
	}
	delivery, err := a2a.ReadPush(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request", "the push is not an A2A task update")
		return
	}
	if d.fresh(got, delivery) {
		applyCtx, cancel := context.WithTimeout(workspace.With(context.WithoutCancel(base), got.in), applyFor)
		d.applying.Go(func() {
			defer cancel()
			if err := d.apply(applyCtx, got, delivery); err != nil {
				d.logger.WarnContext(applyCtx, "apply an A2A push", logattrs.Failure("a2a_push_failed", err, slog.String("agent_request_id", got.run.ID.String()))...)
			}
		})
	}
	w.WriteHeader(http.StatusNoContent)
}

func (d *Dispatcher) targetOf(ctx context.Context, served workspace.Set, workspaceID, runID string) (target, bool, error) {
	w, ok := servedOf(served, workspaceID)
	id, err := db.ParseUUID(runID)
	if !ok || err != nil {
		return target{}, false, nil
	}
	in := workspace.With(ctx, w)
	run, err := d.runs.GetByID(in, id)
	switch {
	case errors.Is(err, revisions.ErrRequestNotFound):
		return target{}, false, nil
	case err != nil:
		return target{}, false, err
	case revisions.AssigneeKind(run.AssignedKind) != revisions.AssignA2A:
		return target{}, false, nil
	}
	rec, err := d.taskOf(in, run)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return target{}, false, nil
	case err != nil:
		return target{}, false, err
	}
	return target{in: w, run: run, rec: rec}, true, nil
}

func servedOf(served workspace.Set, id string) (workspace.Workspace, bool) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return workspace.Workspace{}, false
	}
	for _, w := range served.All() {
		if w.ID == parsed {
			return w, true
		}
	}
	return workspace.Workspace{}, false
}

// fresh marks a delivery as seen; a run no longer held, a task it does not follow or a delivery already seen changes nothing.
func (d *Dispatcher) fresh(got target, delivery a2a.Delivery) bool {
	ev, run := delivery.Event, got.run
	if !held(run) || a2a.Outcome(ev.State) == a2a.MoveNone || got.rec.TaskID != "" && ev.TaskID != got.rec.TaskID {
		return false
	}
	key := runKey(run) + "\x00" + delivery.Key
	d.seenMu.Lock()
	defer d.seenMu.Unlock()
	if _, _, seen := d.seen.Get(key); seen {
		return false
	}
	d.seen.Put(key, struct{}{}, int64(len(key)))
	return true
}

// apply runs after the delivery is answered, because settling may call the agent back while it still waits on its push.
func (d *Dispatcher) apply(ctx context.Context, got target, delivery a2a.Delivery) error {
	defer d.applies.lock(got.run.ID)()
	run, err := d.runs.GetByID(ctx, got.run.ID)
	if err != nil || !held(run) || run.ClaimEpoch != got.run.ClaimEpoch {
		return err
	}
	got.run = run
	row, found, err := d.agentOf(ctx, got.run)
	if err != nil || !found {
		return err
	}
	agent, _, err := d.dial(ctx, row)
	if err != nil {
		return err
	}
	task := taskOfEvent(delivery.Event)
	task.ID = cmp.Or(got.rec.TaskID, delivery.Event.TaskID)
	d.settle(ctx, row, agent, got.run, task)
	return nil
}

func (d *Dispatcher) agentOf(ctx context.Context, run revisions.Run) (dbsqlc.Agent, bool, error) {
	rows, err := d.db.Queries().ListA2AAgents(ctx)
	if err != nil {
		return dbsqlc.Agent{}, false, err
	}
	for _, row := range rows {
		if row.ID == run.AssignedID {
			return row, true, nil
		}
	}
	return dbsqlc.Agent{}, false, nil
}

func (d *Dispatcher) failed(w http.ResponseWriter, r *http.Request, err error) {
	if clientgone.Is(r.Context(), err) {
		clientgone.WriteHeader(w, r, d.logger, "apply an A2A push")
		return
	}
	d.logger.WarnContext(r.Context(), "apply an A2A push", logattrs.Failure("a2a_push_failed", err)...)
	writeError(w, http.StatusInternalServerError, "internal", "the push could not be applied")
}

// The audit scope holds the client address as resolved through SLASHOBSERVE_TRUSTED_PROXIES.
func clientAddress(r *http.Request) string {
	if sc, ok := audit.ScopeOf(r.Context()); ok && sc.IP.IsValid() {
		return ratelimit.ClientKey(sc.IP)
	}
	addr, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return ratelimit.ClientKey(netip.Addr{})
	}
	return ratelimit.ClientKey(addr.Addr())
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": message, "code": code})
}

func held(run revisions.Run) bool {
	state := revisions.State(run.State)
	return state == revisions.StateRunning || state == revisions.StateCanceling
}

// runLocks applies one push of a run at a time, so a push the agent sends while a cancel is answered waits for that settle.
type runLocks struct {
	mu    sync.Mutex
	locks map[pgtype.UUID]*runLock
}

type runLock struct {
	sync.Mutex
	waiting int
}

func (l *runLocks) lock(id pgtype.UUID) (unlock func()) {
	l.mu.Lock()
	if l.locks == nil {
		l.locks = map[pgtype.UUID]*runLock{}
	}
	got := l.locks[id]
	if got == nil {
		got = &runLock{}
		l.locks[id] = got
	}
	got.waiting++
	l.mu.Unlock()
	got.Lock()
	return func() {
		got.Unlock()
		l.mu.Lock()
		if got.waiting--; got.waiting == 0 {
			delete(l.locks, id)
		}
		l.mu.Unlock()
	}
}
