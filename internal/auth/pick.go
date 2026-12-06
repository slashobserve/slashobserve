package auth

import (
	"cmp"
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const MaxKeyWalk = 64

const activeWorkspace = "active"

const (
	lastWorkspaceCookie = "so_last_workspace"
	lastWorkspaceTTL    = 365 * 24 * time.Hour
)

func (s *Service) KeyWorkspace(c *gin.Context) workspace.Workspace {
	return s.keyWorkspace(c.Request.Context(), c.GetHeader("Authorization"), loginAddress(c))
}

func (s *Service) keyWorkspace(ctx context.Context, header, address string) workspace.Workspace {
	if _, ok := keyToken(header); !ok || s.keyMissLimit.Spent(ctx, address) {
		return workspace.Nowhere()
	}
	for _, w := range s.keyWalk() {
		_, found, err := s.lookupKey(workspace.With(ctx, w), header)
		if err != nil {
			s.logger.WarnContext(ctx, "workspace of a key not found", logattrs.Failure("key_workspace_lookup_failed", err)...)
			return workspace.Nowhere()
		}
		if found {
			return w
		}
	}
	s.keyMissLimit.Allow(ctx, address)
	return workspace.Nowhere()
}

func (s *Service) keyWalk() []workspace.Workspace {
	first := workspace.Default()
	walk := []workspace.Workspace{first}
	for _, w := range s.cfg.Served.All() {
		if len(walk) == MaxKeyWalk {
			break
		}
		if w != first {
			walk = append(walk, w)
		}
	}
	return walk
}

func (s *Service) Home(r *http.Request) (string, bool) {
	joined, ok := s.sessionWorkspaces(r)
	if !ok {
		return "", false
	}
	return s.homeOf(joined, s.lastWorkspaceOf(r))
}

func (s *Service) RememberWorkspace(w http.ResponseWriter, r *http.Request, slug string) {
	if s.lastWorkspaceOf(r) == slug {
		return
	}
	joined, ok := s.sessionWorkspaces(r)
	if !ok {
		return
	}
	if home, _ := s.homeOf(joined, slug); home != slug {
		return
	}
	http.SetCookie(w, BrowserCookie(s.lastWorkspace, slug, int(lastWorkspaceTTL.Seconds()), s.secureCookies))
}

func (s *Service) sessionWorkspaces(r *http.Request) ([]dbsqlc.ListPersonWorkspacesRow, bool) {
	row, ok, err := s.sessionRow(r)
	if err != nil {
		s.logger.WarnContext(r.Context(), "session of a landing not found", logattrs.Failure("session_lookup_failed", err)...)
		return nil, false
	}
	if !ok {
		return nil, false
	}
	joined, err := s.personWorkspaces(r.Context(), row.ID)
	if err != nil {
		s.logger.WarnContext(r.Context(), "workspaces of a landing not found", logattrs.Failure("home_workspace_lookup_failed", err)...)
		return nil, false
	}
	return joined, true
}

func (s *Service) lastWorkspaceOf(r *http.Request) string {
	if c, err := r.Cookie(s.lastWorkspace); err == nil {
		return c.Value
	}
	return ""
}

func (s *Service) personWorkspaces(ctx context.Context, user pgtype.UUID) ([]dbsqlc.ListPersonWorkspacesRow, error) {
	var joined []dbsqlc.ListPersonWorkspacesRow
	err := s.database.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		joined, err = q.ListPersonWorkspaces(ctx, user)
		return err
	})
	return joined, err
}

func (s *Service) homeOf(joined []dbsqlc.ListPersonWorkspacesRow, last string) (string, bool) {
	first, oldest := "", ""
	for _, j := range joined {
		w := workspace.Workspace{ID: j.ID.Bytes}
		if j.State != activeWorkspace || !s.cfg.Served.Serves(w) {
			continue
		}
		switch {
		case j.Slug == last:
			return j.Slug, true
		case w == workspace.Default():
			first = j.Slug
		case oldest == "":
			oldest = j.Slug
		}
	}
	home := cmp.Or(first, oldest)
	return home, home != ""
}

func (s *Service) WarnPastKeyWalk(ctx context.Context) {
	if !s.cfg.Multi || s.cfg.Served == nil {
		return
	}
	if n := len(s.cfg.Served.All()); n > MaxKeyWalk {
		s.logger.WarnContext(ctx, "more workspaces are served than a key lookup tries; a key of a workspace past the limit is refused", slog.Int("served", n), slog.Int("tried", MaxKeyWalk))
	}
}
