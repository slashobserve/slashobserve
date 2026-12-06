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
	db     *db.DB
	served *workspace.Served
	kept   *workspace.Served
	admit  Admit
	logger *slog.Logger
	every  time.Duration
}

func NewWatcher(database *db.DB, served, kept *workspace.Served, admit Admit, logger *slog.Logger) *Watcher {
	return &Watcher{db: database, served: served, kept: kept, admit: admit, logger: logger, every: PollInterval}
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
	var live []dbsqlc.ListLiveWorkspacesRow
	if err := w.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		live, err = q.ListLiveWorkspaces(ctx)
		return err
	}); err != nil {
		if ctx.Err() == nil {
			w.logger.WarnContext(ctx, "workspaces not refreshed", logattrs.Failure("workspace_refresh_failed", err)...)
		}
		return
	}
	active := map[workspace.Workspace]string{}
	kept := map[workspace.Workspace]string{}
	for _, row := range live {
		ws := workspace.Workspace{ID: row.ID.Bytes}
		kept[ws] = row.Slug
		if State(row.State) == StateActive {
			active[ws] = row.Slug
		}
	}
	retireMissing(w.served, active)
	retireMissing(w.kept, kept)
	for ws, slug := range kept {
		w.kept.Serve(ws, slug)
	}
	for ws, slug := range active {
		if w.served.Serves(ws) {
			w.served.Serve(ws, slug)
			continue
		}
		if err := w.admit(ctx, ws, slug); err != nil {
			if ctx.Err() == nil {
				w.logger.ErrorContext(ctx, "workspace not admitted", logattrs.Failure("workspace_admit_failed", err, slog.String("workspace_id", ws.ID.String()), slog.String("workspace_slug", slug))...)
			}
			continue
		}
		w.served.Serve(ws, slug)
		w.logger.InfoContext(ctx, "workspace served", slog.String("workspace_id", ws.ID.String()), slog.String("workspace_slug", slug))
	}
}

func retireMissing(set *workspace.Served, want map[workspace.Workspace]string) {
	for _, ws := range set.All() {
		if _, ok := want[ws]; !ok {
			set.Retire(ws)
		}
	}
}
