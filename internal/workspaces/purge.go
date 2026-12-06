package workspaces

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

var keptAfterPurge = []string{"audit_events"}

func (s *Service) PurgeJob() func(context.Context) error {
	return func(ctx context.Context) error {
		var due []dbsqlc.ListWorkspacesToPurgeRow
		err := s.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
			due, err = q.ListWorkspacesToPurge(ctx, pgtype.Interval{Microseconds: settle.Microseconds(), Valid: true})
			return err
		})
		if err != nil {
			return fmt.Errorf("list workspaces to purge: %w", err)
		}
		var errs []error
		for _, w := range due {
			if err := s.purge(ctx, workspace.Workspace{ID: w.ID.Bytes}, w.Slug); err != nil {
				s.logger.ErrorContext(ctx, "workspace not purged", logattrs.Failure("workspace_purge_failed", err, slog.String("workspace_id", uuid.UUID(w.ID.Bytes).String()), slog.String("workspace_slug", w.Slug))...)
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	}
}

func (s *Service) purge(ctx context.Context, w workspace.Workspace, slug string) error {
	tables, err := s.db.WorkspaceTables(ctx)
	if err != nil {
		return fmt.Errorf("list workspace tables: %w", err)
	}
	tables = slices.DeleteFunc(tables, func(t string) bool { return slices.Contains(keptAfterPurge, t) })
	var rows int64
	for {
		deleted, stuck, cause := s.purgePass(ctx, tables, w.ID)
		rows += deleted
		if stuck == "" && deleted == 0 {
			break
		}
		if stuck != "" && deleted == 0 {
			return fmt.Errorf("purge workspace %s: delete from %s: %w", slug, stuck, cause)
		}
	}
	if err := s.keys.Destroy(workspace.With(ctx, w)); err != nil {
		return err
	}
	var gone int64
	if err := s.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		gone, err = q.DeletePurgedWorkspace(ctx, pgtype.UUID{Bytes: w.ID, Valid: true})
		return err
	}); err != nil {
		return fmt.Errorf("purge workspace %s: delete the workspace: %w", slug, err)
	}
	if gone == 0 {
		return nil
	}
	s.logger.InfoContext(ctx, "workspace purged", slog.String("workspace_id", w.ID.String()), slog.String("workspace_slug", slug), slog.Int64("rows", rows))
	s.record(ctx, auth.Principal{}, eventPurged, w, slug, map[string]any{"slug": slug, "rows": rows})
	return nil
}

func (s *Service) purgePass(ctx context.Context, tables []string, w uuid.UUID) (deleted int64, stuck string, cause error) {
	for _, table := range tables {
		for {
			n, err := s.db.DeleteWorkspaceRows(ctx, table, w, purgeBatch)
			deleted += n
			if err != nil {
				stuck, cause = table, err
				break
			}
			if n < purgeBatch {
				break
			}
		}
	}
	return deleted, stuck, cause
}
