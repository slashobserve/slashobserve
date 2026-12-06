package public

import (
	"errors"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/opaquetoken"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func (s *Service) linkWorkspace(c *gin.Context, token string) (workspace.Workspace, bool, error) {
	var id [16]byte
	err := s.db.InOwnerTx(c.Request.Context(), func(q *dbsqlc.Queries) error {
		got, err := q.PublicLinkWorkspace(c.Request.Context(), opaquetoken.Hash(token))
		id = got.Bytes
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return workspace.Workspace{}, false, nil
	}
	return workspace.Workspace{ID: id}, err == nil, err
}

func (h *Handler) InLinkWorkspace(c *gin.Context) {
	token := c.Param("token")
	if !validTokenShape(token) {
		c.Next()
		return
	}
	w, found, err := h.links.linkWorkspace(c, token)
	if err != nil {
		h.fail(c, "find the workspace of a public link", err)
		return
	}
	if found {
		c.Request = c.Request.WithContext(workspace.With(c.Request.Context(), w))
	}
	c.Next()
}
