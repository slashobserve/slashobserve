package auth

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/clientgone"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

type memberWorkspace struct {
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Role  Role   `json:"role"`
	State string `json:"state"`
	URL   string `json:"url"`
}

func (s *Service) myWorkspaces(c *gin.Context) {
	ctx := c.Request.Context()
	p, _ := FromContext(ctx)
	rows, err := s.workspacesOf(ctx, p)
	if err != nil {
		if clientgone.Handle(c, s.logger, "list the caller's workspaces", err) {
			return
		}
		s.logger.ErrorContext(ctx, "list the caller's workspaces", logattrs.Failure("workspace_list_failed", err)...)
		abortError(c, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	out := make([]memberWorkspace, 0, len(rows))
	for _, row := range rows {
		out = append(out, memberWorkspace{
			Slug:  row.Slug,
			Name:  row.Name,
			Role:  s.storedRole(ctx, "workspace_slug", row.Slug, row.Role),
			State: row.State,
			URL:   s.cfg.PublicURL.JoinPath(workspace.Base(row.Slug)).String(),
		})
	}
	c.JSON(http.StatusOK, gin.H{"workspaces": out})
}

func (s *Service) workspacesOf(ctx context.Context, p Principal) ([]dbsqlc.ListPersonWorkspacesRow, error) {
	if p.Kind == KindUser {
		var id pgtype.UUID
		if err := id.Scan(p.ID); err != nil {
			return nil, err
		}
		return s.personWorkspaces(ctx, id)
	}
	own, err := s.queries.GetOwnWorkspace(ctx)
	if err != nil {
		return nil, err
	}
	return []dbsqlc.ListPersonWorkspacesRow{{Slug: own.Slug, Name: own.Name, State: activeWorkspace, Role: string(p.Role)}}, nil
}
