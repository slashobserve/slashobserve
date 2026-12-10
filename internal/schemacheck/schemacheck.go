package schemacheck

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/clientgone"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/secretkeys"
)

type Report struct {
	OK       bool     `json:"ok"`
	Problems []string `json:"problems"`
	Notes    []string `json:"notes"`
}

type Checker struct {
	db   *db.DB
	keys *secretkeys.Keyring
}

func New(database *db.DB, keys *secretkeys.Keyring) *Checker {
	return &Checker{db: database, keys: keys}
}

func (c *Checker) Check(ctx context.Context) (Report, error) {
	problems, err := c.db.Queries().ListSchemaProblems(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("list the schema problems: %w", err)
	}
	unreadable, err := c.keys.UnreadableDatasourceSecrets(ctx)
	if err != nil {
		return Report{}, err
	}
	for _, u := range unreadable {
		problems = append(problems, "the secret of datasource "+u.String()+" cannot be opened with SLASHOBSERVE_SECRET_KEY")
	}
	notes, err := c.db.Queries().ListSchemaNotes(ctx)
	if err != nil {
		return Report{}, fmt.Errorf("list the schema notes: %w", err)
	}
	slices.Sort(problems)
	return Report{OK: len(problems) == 0, Problems: append([]string{}, problems...), Notes: append([]string{}, notes...)}, nil
}

type Handler struct {
	checker *Checker
	logger  *slog.Logger
}

func NewHandler(checker *Checker, logger *slog.Logger) *Handler {
	return &Handler{checker: checker, logger: logger}
}

func (h *Handler) Register(api auth.Routes) {
	api.Group("/workspace").GET("/schema-check", auth.RoleAdmin, h.check)
}

func (h *Handler) check(c *gin.Context) {
	report, err := h.checker.Check(c.Request.Context())
	switch {
	case err == nil:
		c.JSON(http.StatusOK, report)
	case clientgone.Handle(c, h.logger, "check the schema", err):
	default:
		h.logger.ErrorContext(c.Request.Context(), "check the schema", logattrs.Failure("internal", err, slog.String("actor_id", httpapi.Caller(c).ID))...)
		httpapi.AbortError(c, http.StatusInternalServerError, "internal", "internal error")
	}
}
