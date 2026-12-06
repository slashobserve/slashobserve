package auth

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/opaquetoken"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const MaxKeyWalk = 64

func (s *Service) Pick(c *gin.Context) workspace.Workspace {
	first := workspace.Default()
	if !s.cfg.Multi || s.cfg.Served == nil {
		return first
	}
	ctx := workspace.With(c.Request.Context(), first)
	if h := c.GetHeader("Authorization"); h != "" {
		return s.pickForKey(ctx, h, loginAddress(c))
	}
	return s.pickForSession(ctx, c.Request)
}

func (s *Service) pickForKey(ctx context.Context, header, address string) workspace.Workspace {
	first := workspace.Default()
	if token, ok := cliToken(header); ok {
		return s.sessionHome(ctx, opaquetoken.Hash(token), sessionCLI)
	}
	if _, ok := keyToken(header); !ok || s.keyMissLimit.Spent(ctx, address) {
		return first
	}
	for _, w := range s.keyWalk() {
		_, found, err := s.lookupKey(workspace.With(ctx, w), header)
		if err != nil {
			s.logger.WarnContext(ctx, "workspace of a key not found; using the first", logattrs.Failure("key_workspace_lookup_failed", err)...)
			return first
		}
		if found {
			return w
		}
	}
	s.keyMissLimit.Allow(ctx, address)
	return first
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

func (s *Service) pickForSession(ctx context.Context, r *http.Request) workspace.Workspace {
	cookie, err := r.Cookie(s.sessionCookie)
	if err != nil || cookie.Value == "" {
		return workspace.Default()
	}
	return s.sessionHome(ctx, opaquetoken.Hash(cookie.Value), sessionBrowser)
}

func (s *Service) sessionHome(ctx context.Context, hash []byte, kind string) workspace.Workspace {
	first := workspace.Default()
	if !s.signInOn() || s.database == nil {
		return first
	}
	var joined []pgtype.UUID
	err := s.database.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		joined, err = q.ListSessionWorkspaces(ctx, dbsqlc.ListSessionWorkspacesParams{TokenHash: hash, Kind: kind})
		return err
	})
	if err != nil {
		s.logger.WarnContext(ctx, "workspace of a session not found; using the first", logattrs.Failure("session_workspace_lookup_failed", err)...)
		return first
	}
	return s.homeOf(joined)
}

func (s *Service) homeOf(joined []pgtype.UUID) workspace.Workspace {
	first := workspace.Default()
	home, found := first, false
	for _, id := range joined {
		w := workspace.Workspace{ID: id.Bytes}
		if w == first {
			return first
		}
		if !found && s.cfg.Served.Serves(w) {
			home, found = w, true
		}
	}
	return home
}

func (s *Service) WarnPastKeyWalk(ctx context.Context) {
	if !s.cfg.Multi || s.cfg.Served == nil {
		return
	}
	if n := len(s.cfg.Served.All()); n > MaxKeyWalk {
		s.logger.WarnContext(ctx, "more workspaces are served than a key lookup tries; a key of a workspace past the limit is refused", slog.Int("served", n), slog.Int("tried", MaxKeyWalk))
	}
}
