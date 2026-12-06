package workspaces

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/workspace"
	"github.com/slashobserve/slashobserve/internal/workspacesettings"
)

const (
	PollInterval = 15 * time.Second
	settle       = 2 * PollInterval
	purgeBatch   = 1000
	uniqueSlug   = "workspaces_slug_key"
)

var (
	ErrInvalidSlug    = errors.New("a slug is 1 to 63 lowercase letters, digits and single hyphens")
	ErrInvalidName    = workspacesettings.ErrNameInvalid
	ErrSlugTaken      = errors.New("another workspace has this slug")
	ErrNotFound       = errors.New("workspace not found")
	ErrFirstWorkspace = errors.New("the first workspace cannot be suspended or deleted")
)

type Keys interface {
	Destroy(ctx context.Context) error
}

type Service struct {
	db     *db.DB
	keys   Keys
	logger *slog.Logger
}

func New(database *db.DB, keys Keys, logger *slog.Logger) *Service {
	return &Service{db: database, keys: keys, logger: logger}
}

func (s *Service) Create(ctx context.Context, by auth.Principal, slug, name string) (workspace.Workspace, error) {
	name = strings.TrimSpace(name)
	if !workspace.ValidSlug(slug) {
		return workspace.Workspace{}, ErrInvalidSlug
	}
	if name == "" || utf8.RuneCountInString(name) > workspacesettings.MaxNameRunes || strings.ContainsAny(name, "\r\n\x00") {
		return workspace.Workspace{}, ErrInvalidName
	}
	var id pgtype.UUID
	err := s.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		if id, err = q.CreateWorkspace(ctx, dbsqlc.CreateWorkspaceParams{Slug: slug, Name: name}); err != nil {
			return err
		}
		if err := q.CreateGeneralFolder(ctx, id); err != nil {
			return err
		}
		if err := q.CopyFirstWorkspaceSettings(ctx, id); err != nil {
			return err
		}
		return q.AnnounceWorkspaces(ctx)
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == uniqueSlug {
		return workspace.Workspace{}, ErrSlugTaken
	}
	if err != nil {
		return workspace.Workspace{}, fmt.Errorf("create a workspace: %w", err)
	}
	w := workspace.Workspace{ID: id.Bytes}
	s.record(ctx, by, eventCreated, w, slug, map[string]any{"slug": slug, "name": name})
	return w, nil
}

func (s *Service) Suspend(ctx context.Context, by auth.Principal, id uuid.UUID) error {
	return s.move(ctx, by, id, ActionSuspend)
}

func (s *Service) Resume(ctx context.Context, by auth.Principal, id uuid.UUID) error {
	return s.move(ctx, by, id, ActionResume)
}

func (s *Service) Delete(ctx context.Context, by auth.Principal, id uuid.UUID) error {
	return s.move(ctx, by, id, ActionDelete)
}

func (s *Service) move(ctx context.Context, by auth.Principal, id uuid.UUID, a Action) error {
	w := workspace.Workspace{ID: id}
	if w == workspace.Default() && a != ActionResume {
		return ErrFirstWorkspace
	}
	var slug string
	var to State
	err := s.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) error {
		row, err := q.LockWorkspace(ctx, pgtype.UUID{Bytes: id, Valid: true})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		from := State(row.State)
		mv, ok := Machine.Find(from, a)
		if !ok {
			return Machine.Refuse(from, a, func(who lifecycle.Who) bool { return who == lifecycle.InstallAdmin })
		}
		slug, to = row.Slug, mv.To[0]
		if err := q.SetWorkspaceState(ctx, dbsqlc.SetWorkspaceStateParams{State: string(to), ID: row.ID}); err != nil {
			return err
		}
		return q.AnnounceWorkspaces(ctx)
	})
	if err != nil {
		return err
	}
	s.record(ctx, by, Machine.EventFor(a, to), w, slug, map[string]any{"slug": slug})
	return nil
}

func (s *Service) record(ctx context.Context, by auth.Principal, action string, w workspace.Workspace, slug string, data map[string]any) {
	e := audit.Event{Action: audit.Action(action), Target: audit.Target{Kind: "workspace", ID: w.ID.String(), Name: slug}, Data: data}
	if by.Kind != "" {
		e.By = &audit.By{Actor: auth.AuditActor(by)}
	}
	if err := audit.RecordNow(workspace.With(ctx, w), e); err != nil {
		s.logger.WarnContext(ctx, "workspace change not audited", logattrs.Failure("workspace_audit_failed", err, slog.String("action", action), slog.String("workspace_id", w.ID.String()))...)
	}
}
