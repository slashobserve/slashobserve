package secretkeys

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/clientgone"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/sealed"
)

type Handler struct {
	ring   *Keyring
	logger *slog.Logger
}

func NewHandler(ring *Keyring, logger *slog.Logger) *Handler {
	return &Handler{ring: ring, logger: logger}
}

func (h *Handler) Register(api auth.Routes) {
	api.Group("/workspace/secret-key").POST("/rotate", auth.RoleAdmin, h.rotate)
}

func (h *Handler) rotate(c *gin.Context) {
	rotation, err := h.ring.Rotate(c.Request.Context())
	switch {
	case err == nil:
		h.logger.InfoContext(c.Request.Context(), "workspace secret key rotated", slog.String("actor_id", httpapi.Caller(c).ID), slog.Int("version", int(rotation.Version)))
		c.JSON(http.StatusOK, rotation)
	case clientgone.Handle(c, h.logger, "rotate workspace secret key", err):
	case errors.Is(err, sealed.ErrNoKey):
		httpapi.AbortError(c, http.StatusConflict, "secret_key_missing", "SLASHOBSERVE_SECRET_KEY must be set to rotate the workspace's secret key")
	default:
		h.logger.ErrorContext(c.Request.Context(), "rotate workspace secret key", logattrs.Failure("internal", err, slog.String("actor_id", httpapi.Caller(c).ID))...)
		httpapi.AbortError(c, http.StatusInternalServerError, "internal", "internal error")
	}
}
