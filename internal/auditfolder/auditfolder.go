package auditfolder

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"path"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/dashboards"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/provision"
)

const (
	Title          = "Audit"
	lockName       = "audit_folder"
	summary        = "Starter dashboard added by the server to the Audit folder"
	releaseSummary = "Updated to this release"
)

//go:embed dashboards/*.json
var embedded embed.FS

type Starter struct {
	Key   string
	Title string
	Spec  []byte
}

func Starters() ([]Starter, error) {
	names, err := fs.Glob(embedded, "dashboards/*.json")
	if err != nil {
		return nil, err
	}
	out := make([]Starter, 0, len(names))
	for _, name := range names {
		raw, err := embedded.ReadFile(name)
		if err != nil {
			return nil, err
		}
		var head struct{ Title string }
		if err := json.Unmarshal(raw, &head); err != nil {
			return nil, fmt.Errorf("starter dashboard %q: %w", name, err)
		}
		out = append(out, Starter{Key: "audit/dashboards/" + strings.TrimSuffix(path.Base(name), ".json"), Title: head.Title, Spec: raw})
	}
	return out, nil
}

type Seeder struct {
	db         *db.DB
	dashboards *dashboards.Service
	folders    *folders.Access
	logger     *slog.Logger
	by         auth.Principal
	shipped    func() ([]Starter, error)
	now        func() time.Time
}

func New(database *db.DB, dash *dashboards.Service, access *folders.Access, by auth.Principal, logger *slog.Logger) *Seeder {
	return &Seeder{db: database, dashboards: dash, folders: access, by: by, logger: logger, shipped: Starters, now: time.Now}
}

func (s *Seeder) Import(ctx context.Context) error {
	return s.locked(ctx, func(ctx context.Context, starters []Starter) error {
		return s.importOnce(ctx, starters)
	})
}

func (s *Seeder) Seed(ctx context.Context) error {
	return s.locked(ctx, func(ctx context.Context, starters []Starter) error {
		return errors.Join(s.importOnce(ctx, starters), s.refresh(ctx, starters))
	})
}

func (s *Seeder) locked(ctx context.Context, work func(ctx context.Context, starters []Starter) error) error {
	starters, err := s.shipped()
	if err != nil {
		return err
	}
	ctx = datasource.WithAccess(ctx, datasource.Access{System: true})
	return s.db.WithSessionLock(ctx, lockName, func(ctx context.Context) error { return work(ctx, starters) })
}

func (s *Seeder) importOnce(ctx context.Context, starters []Starter) error {
	if _, imported, err := folders.StarterImported(ctx, s.db.Queries()); err != nil || imported {
		return err
	}
	folderID, ok, err := s.folder(ctx)
	if err != nil || !ok {
		return err
	}
	var errs []error
	for _, st := range starters {
		if err := s.add(ctx, folderID, st); err != nil {
			errs = append(errs, fmt.Errorf("starter dashboard %q: %w", st.Title, err))
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return folders.RecordStarterImport(ctx, s.db.Queries(), folderID, s.now())
}

func (s *Seeder) folder(ctx context.Context) (pgtype.UUID, bool, error) {
	q := s.db.Queries()
	existing, err := q.FolderByTitle(ctx, Title)
	switch {
	case err == nil:
		return s.adoptFolder(ctx, q, existing)
	case !errors.Is(err, pgx.ErrNoRows):
		return pgtype.UUID{}, false, err
	}
	id, err := s.folders.CreateAdminsOnlyFolder(ctx, s.by, Title)
	return id, err == nil, err
}

func (s *Seeder) adoptFolder(ctx context.Context, q *dbsqlc.Queries, id pgtype.UUID) (pgtype.UUID, bool, error) {
	row, err := q.GetFolder(ctx, id)
	if err != nil {
		return pgtype.UUID{}, false, err
	}
	if !folders.AdminsOnly(row) {
		s.logger.WarnContext(ctx, "the folder named Audit is not Admins only, so the starter audit dashboards are not added; make it Admins only to get them on the next start", slog.String("folder_id", row.ID.String()))
		return pgtype.UUID{}, false, nil
	}
	return row.ID, true, nil
}

func (s *Seeder) add(ctx context.Context, folderID pgtype.UUID, st Starter) error {
	_, err := s.db.Queries().StarterDashboardByTitle(ctx, st.Title)
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	dash, err := s.dashboards.CreateStarter(ctx, s.by, folderID, st.Spec, summary, func(q *dbsqlc.Queries, dash dashboards.Dashboard) error {
		id, err := db.ParseUUID(dash.ID)
		if err != nil {
			return err
		}
		provision.RecordApplied(ctx, q, id)
		return nil
	})
	if err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "added a starter audit dashboard", slog.String("dashboard_id", dash.ID))
	return nil
}

func (s *Seeder) refresh(ctx context.Context, starters []Starter) error {
	var errs []error
	for _, st := range starters {
		if err := s.keepCurrent(ctx, st); err != nil {
			errs = append(errs, fmt.Errorf("starter dashboard %q: %w", st.Title, err))
		}
	}
	return errors.Join(errs...)
}

func (s *Seeder) keepCurrent(ctx context.Context, st Starter) error {
	q := s.db.Queries()
	id, err := q.StarterDashboardByTitle(ctx, st.Title)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	by, err := db.ParseUUID(s.by.ID)
	if err != nil {
		return err
	}
	edited, err := q.LatestVersionIsNotBy(ctx, dbsqlc.LatestVersionIsNotByParams{DashboardID: id, AuthorKind: string(s.by.Kind), AuthorID: by})
	if err != nil || edited {
		return err
	}
	latest, err := s.dashboards.LatestVersion(ctx, id)
	if errors.Is(err, dashboards.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	current, err := s.dashboards.HasContent(ctx, id, latest, st.Spec)
	if err != nil || current {
		return err
	}
	home, err := s.home(ctx, id)
	if err != nil {
		return err
	}
	_, err = s.dashboards.UpdateProvisioned(ctx, s.by, dashboards.ReleaseUpdate{
		DashboardID: id,
		Parent:      latest,
		Spec:        st.Spec,
		Summary:     releaseSummary,
		Home:        home,
		InTx: func(q *dbsqlc.Queries, _ int) error {
			provision.RecordApplied(ctx, q, id)
			return nil
		},
	})
	if err != nil {
		return err
	}
	s.logger.InfoContext(ctx, "updated a starter audit dashboard to this release", slog.String("dashboard_id", id.String()))
	return nil
}

func (s *Seeder) home(ctx context.Context, dashboardID pgtype.UUID) (pgtype.UUID, error) {
	q := s.db.Queries()
	audit, err := folders.AuditFolderIn(ctx, q)
	if err != nil {
		return pgtype.UUID{}, err
	}
	if audit.Valid {
		if _, err := q.GetFolder(ctx, audit); err == nil {
			return audit, nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return pgtype.UUID{}, err
		}
	}
	return q.DashboardFolder(ctx, dashboardID)
}

func (s *Seeder) Start(ctx context.Context) {
	if err := s.Seed(ctx); err != nil && ctx.Err() == nil {
		s.logger.WarnContext(ctx, "could not add the Audit folder's starter dashboards; the next start tries again", logattrs.Failure("audit_folder_failed", err)...)
	}
}
