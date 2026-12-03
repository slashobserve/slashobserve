package proxyhttp

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/findings"
	"github.com/slashobserve/slashobserve/internal/queryproxy"
)

const findingSessionRequiredMessage = "the evidence data of a finding is for signed-in users; MCP clients and scripts use query_range"

type FindingSpecs interface {
	EvidenceDashboard(ctx context.Context, by auth.Principal, id pgtype.UUID) (findings.Evidence, error)
}

type FindingData struct {
	h        *Handler
	findings FindingSpecs
}

func NewFindingData(h *Handler, f FindingSpecs) *FindingData {
	return &FindingData{h: h, findings: f}
}

func (d *FindingData) Register(api auth.Routes) {
	api.GET("/findings/:id/panels/:panel_id/data", auth.RoleViewer, d.data)
}

func (d *FindingData) data(c *gin.Context) {
	findings.MarkDeprecated(c)
	query, ok := d.h.readQuery(c)
	if !ok {
		return
	}
	principal, _ := auth.FromContext(c.Request.Context())
	if principal.Kind != auth.KindUser {
		abortError(c, http.StatusForbidden, "user_session_required", findingSessionRequiredMessage)
		return
	}
	release, ok := d.h.acquire(c)
	if !ok {
		return
	}
	defer release()
	p, err := parseParams(query, true)
	if err != nil {
		d.h.fail(c, err)
		return
	}
	evidence, ok := d.load(c, principal)
	if !ok {
		return
	}
	panelID := c.Param("panel_id")
	if w, own := evidence.Windows[panelID]; own && p.from == "" && p.to == "" {
		p.from, p.to = w.From.Format(time.RFC3339Nano), w.To.Format(time.RFC3339Nano)
	}
	d.h.serveData(c, p, loadedVersion{dashboard: evidence.Dashboard}, panelID, nil)
}

func (d *FindingData) load(c *gin.Context, principal auth.Principal) (findings.Evidence, bool) {
	ctx := c.Request.Context()
	id, ok := parseID(c.Param("id"))
	if !ok {
		d.h.fail(c, invalidf("id must be a UUID"))
		return findings.Evidence{}, false
	}
	evidence, err := d.findings.EvidenceDashboard(ctx, principal, id)
	switch {
	case err == nil:
		return evidence, true
	case errors.Is(err, findings.ErrNotFound):
		abortError(c, http.StatusNotFound, string(queryproxy.CodeNotFound), "finding not found")
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		d.h.fail(c, err)
	default:
		d.h.logger.ErrorContext(ctx, "load finding evidence", failureAttrs(err)...)
		d.h.fail(c, errInternal)
	}
	return findings.Evidence{}, false
}
