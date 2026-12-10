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
	"github.com/slashobserve/slashobserve/internal/paging"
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
	ErrInvalidState   = errors.New("a workspace's state can be set to active or suspended")
)

type Keys interface {
	Destroy(ctx context.Context) error
}

type Service struct {
	db        *db.DB
	keys      Keys
	logger    *slog.Logger
	onCreated func(ctx context.Context) error
}

func New(database *db.DB, keys Keys, logger *slog.Logger) *Service {
	return &Service{db: database, keys: keys, logger: logger}
}

func (s *Service) OnCreated(setup func(ctx context.Context) error) { s.onCreated = setup }

func (s *Service) Create(ctx context.Context, by auth.Principal, slug, name string) (workspace.Workspace, error) {
	if !workspace.ValidSlug(slug) {
		return workspace.Workspace{}, ErrInvalidSlug
	}
	name, err := validName(name)
	if err != nil {
		return workspace.Workspace{}, err
	}
	var id pgtype.UUID
	err = s.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		if id, err = q.CreateWorkspace(ctx, dbsqlc.CreateWorkspaceParams{Slug: slug, Name: name}); err != nil {
			return err
		}
		if err := q.CreateGeneralFolder(ctx, id); err != nil {
			return err
		}
		if err := q.CreateObserverAgent(ctx, id); err != nil {
			return err
		}
		if err := q.CopyFirstWorkspaceSettings(ctx, dbsqlc.CopyFirstWorkspaceSettingsParams{WorkspaceID: id, ReservedKeys: workspacesettings.ReservedKeys()}); err != nil {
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
	s.setUp(ctx, w)
	return w, nil
}

func (s *Service) setUp(ctx context.Context, w workspace.Workspace) {
	if s.onCreated == nil {
		return
	}
	if err := s.onCreated(workspace.With(ctx, w)); err != nil {
		s.logger.WarnContext(ctx, "could not set up the new workspace's starter content; the next start tries again", logattrs.Failure("workspace_setup_failed", err, slog.String("workspace_id", w.ID.String()))...)
	}
}

func (s *Service) Suspend(ctx context.Context, by auth.Principal, id uuid.UUID) error {
	return s.update(ctx, by, id, Change{State: ptr(StateSuspended)}, true)
}

func (s *Service) Resume(ctx context.Context, by auth.Principal, id uuid.UUID) error {
	return s.update(ctx, by, id, Change{State: ptr(StateActive)}, true)
}

func (s *Service) Delete(ctx context.Context, by auth.Principal, id uuid.UUID) error {
	return s.update(ctx, by, id, Change{State: ptr(StateDeleting)}, true)
}

type Change struct {
	Name  *string
	State *State
}

type recorded struct {
	action string
	data   map[string]any
}

func (s *Service) Update(ctx context.Context, by auth.Principal, id uuid.UUID, ch Change) error {
	return s.update(ctx, by, id, ch, false)
}

func (s *Service) update(ctx context.Context, by auth.Principal, id uuid.UUID, ch Change, moveOrRefuse bool) error {
	w := workspace.Workspace{ID: id}
	ch, err := ch.checked(w)
	if err != nil {
		return err
	}
	var slug string
	var events []recorded
	err = s.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) error {
		row, err := q.LockWorkspace(ctx, pgtype.UUID{Bytes: id, Valid: true})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		slug = row.Slug
		if events, err = ch.apply(ctx, q, row, moveOrRefuse); err != nil || len(events) == 0 {
			return err
		}
		return q.AnnounceWorkspaces(ctx)
	})
	if err != nil {
		return err
	}
	for _, e := range events {
		s.record(ctx, by, e.action, w, slug, e.data)
	}
	return nil
}

func (ch Change) checked(w workspace.Workspace) (Change, error) {
	if w == workspace.Default() && ch.State != nil && *ch.State != StateActive {
		return ch, ErrFirstWorkspace
	}
	if ch.Name == nil {
		return ch, nil
	}
	name, err := validName(*ch.Name)
	ch.Name = &name
	return ch, err
}

func (ch Change) apply(ctx context.Context, q *dbsqlc.Queries, row dbsqlc.LockWorkspaceRow, moveOrRefuse bool) ([]recorded, error) {
	var events []recorded
	from := State(row.State)
	if ch.Name != nil && *ch.Name != row.Name {
		if err := allowed(from, ActionRename); err != nil {
			return nil, err
		}
		if err := q.RenameWorkspace(ctx, dbsqlc.RenameWorkspaceParams{Name: *ch.Name, ID: row.ID}); err != nil {
			return nil, err
		}
		events = append(events, recorded{eventUpdated, map[string]any{"slug": row.Slug, "name": *ch.Name}})
	}
	if ch.State == nil || *ch.State == from && !moveOrRefuse {
		return events, nil
	}
	a, ok := stateActions[*ch.State]
	if !ok {
		return nil, ErrInvalidState
	}
	if err := allowed(from, a); err != nil {
		return nil, err
	}
	if err := q.SetWorkspaceState(ctx, dbsqlc.SetWorkspaceStateParams{State: string(*ch.State), ID: row.ID}); err != nil {
		return nil, err
	}
	return append(events, recorded{Machine.EventFor(a, *ch.State), map[string]any{"slug": row.Slug}}), nil
}

var stateActions = map[State]Action{StateActive: ActionResume, StateSuspended: ActionSuspend, StateDeleting: ActionDelete}

func allowed(from State, a Action) error {
	if _, ok := Machine.Find(from, a); ok {
		return nil
	}
	return Machine.Refuse(from, a, func(who lifecycle.Who) bool { return who == lifecycle.InstallAdmin })
}

func validName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > workspacesettings.MaxNameRunes || strings.ContainsAny(name, "\r\n\x00") {
		return "", ErrInvalidName
	}
	return name, nil
}

func ptr[T any](v T) *T {
	return &v
}

func (s *Service) Page(ctx context.Context, w paging.Window) ([]dbsqlc.ListWorkspacesForAdminRow, int, error) {
	var rows []dbsqlc.ListWorkspacesForAdminRow
	var total int64
	lim, offset := w.SQL()
	err := s.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		if rows, err = q.ListWorkspacesForAdmin(ctx, dbsqlc.ListWorkspacesForAdminParams{Lim: lim, RowOffset: offset}); err != nil {
			return err
		}
		total, err = q.CountWorkspaces(ctx)
		return err
	})
	return rows, int(total), err
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (dbsqlc.ListWorkspacesForAdminRow, error) {
	var row dbsqlc.GetWorkspaceForAdminRow
	err := s.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		row, err = q.GetWorkspaceForAdmin(ctx, pgtype.UUID{Bytes: id, Valid: true})
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return dbsqlc.ListWorkspacesForAdminRow{}, ErrNotFound
	}
	return dbsqlc.ListWorkspacesForAdminRow(row), err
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
