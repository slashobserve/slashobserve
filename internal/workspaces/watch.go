package workspaces

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const changedChannel = "workspaces_changed"

type Admit func(ctx context.Context, w workspace.Workspace, slug string) error

type Watcher struct {
	db       *db.DB
	sets     Sets
	admit    Admit
	onServed func(context.Context)
	logger   *slog.Logger
	every    time.Duration
}

func NewWatcher(database *db.DB, sets Sets, admit Admit, onServed func(context.Context), logger *slog.Logger) *Watcher {
	return &Watcher{db: database, sets: sets, admit: admit, onServed: onServed, logger: logger, every: PollInterval}
}

func (w *Watcher) Run(ctx context.Context) {
	wake := make(chan struct{}, 1)
	nudge := func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	var listening sync.WaitGroup
	defer listening.Wait()
	listening.Go(func() { w.listen(ctx, nudge) })
	ticker := time.NewTicker(w.every)
	defer ticker.Stop()
	for {
		w.refresh(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-wake:
		}
	}
}

func (w *Watcher) listen(ctx context.Context, nudge func()) {
	for {
		err := w.db.Listen(ctx, changedChannel, nudge, func(string) { nudge() })
		if ctx.Err() != nil {
			return
		}
		w.logger.WarnContext(ctx, "workspace listener failed", logattrs.Failure("workspace_listener_failed", err, slog.Duration("retry_in", w.every))...)
		select {
		case <-ctx.Done():
			return
		case <-time.After(w.every):
		}
	}
}

func (w *Watcher) refresh(ctx context.Context) {
	var rows []dbsqlc.ListWorkspacesRow
	if err := w.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		rows, err = q.ListWorkspaces(ctx)
		return err
	}); err != nil {
		if ctx.Err() == nil {
			w.logger.WarnContext(ctx, "workspaces not refreshed", logattrs.Failure("workspace_refresh_failed", err)...)
		}
		return
	}
	for _, row := range w.sets.Track(rows) {
		ws := workspace.Workspace{ID: row.ID.Bytes}
		if w.sets.Served.Serves(ws) {
			w.sets.Served.Serve(ws, row.Slug)
			continue
		}
		if err := w.admit(ctx, ws, row.Slug); err != nil {
			if ctx.Err() == nil {
				w.logger.ErrorContext(ctx, "workspace not admitted", logattrs.Failure("workspace_admit_failed", err, slog.String("workspace_id", ws.ID.String()), slog.String("workspace_slug", row.Slug))...)
			}
			continue
		}
		w.sets.Served.Serve(ws, row.Slug)
		w.logger.InfoContext(ctx, "workspace served", slog.String("workspace_id", ws.ID.String()), slog.String("workspace_slug", row.Slug))
		if w.onServed != nil {
			w.onServed(ctx)
		}
	}
}
