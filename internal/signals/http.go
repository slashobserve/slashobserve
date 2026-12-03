package signals

import (
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/clientgone"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/logattrs"
)

type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(s *Service, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{service: s, logger: logger}
}

func (h *Handler) Register(api auth.Routes) {
	api.GET("/signals/services", auth.RoleViewer, h.services)
}

type sourceReadJSON struct {
	Datasource string `json:"datasource"`
	Type       string `json:"type"`
	Signal     string `json:"signal"`
	Field      string `json:"field"`
	Truncated  bool   `json:"truncated"`
}

type unavailableJSON struct {
	Datasource string `json:"datasource"`
	Signal     string `json:"signal,omitempty"`
	Code       string `json:"code"`
	Message    string `json:"message"`
}

type serviceSourceJSON struct {
	Datasource string `json:"datasource"`
	Signal     string `json:"signal"`
}

type serviceJSON struct {
	Name    string              `json:"name"`
	Signals []string            `json:"signals"`
	Sources []serviceSourceJSON `json:"sources"`
}

type servicesJSON struct {
	WindowSeconds int               `json:"window_seconds"`
	Services      []serviceJSON     `json:"services"`
	Truncated     bool              `json:"truncated"`
	Read          []sourceReadJSON  `json:"read"`
	Unavailable   []unavailableJSON `json:"unavailable"`
}

func (h *Handler) services(c *gin.Context) {
	query, ok := readQuery(c, map[string]bool{"window": false, "signal": false})
	if !ok {
		return
	}
	release, ok := h.admit(c)
	if !ok {
		return
	}
	defer release()
	out, err := h.service.Services(c.Request.Context(), ServicesRequest{Window: query.Get("window"), Signal: query.Get("signal")})
	if err != nil {
		h.fail(c, "list services across datasources", err)
		return
	}
	body := servicesJSON{
		WindowSeconds: seconds(out.Window),
		Services:      make([]serviceJSON, len(out.Services)),
		Truncated:     out.Truncated,
		Read:          make([]sourceReadJSON, len(out.Read)),
		Unavailable:   unavailableOut(out.Unavailable),
	}
	for i, s := range out.Services {
		sources := make([]serviceSourceJSON, len(s.Sources))
		for j, src := range s.Sources {
			sources[j] = serviceSourceJSON(src)
		}
		body.Services[i] = serviceJSON{Name: s.Name, Signals: s.Signals, Sources: sources}
	}
	for i, r := range out.Read {
		body.Read[i] = sourceReadJSON(r)
	}
	c.JSON(http.StatusOK, body)
}

func unavailableOut(list []Unavailable) []unavailableJSON {
	out := make([]unavailableJSON, len(list))
	for i, u := range list {
		out[i] = unavailableJSON(u)
	}
	return out
}

func seconds(d time.Duration) int { return int(d / time.Second) }

func (h *Handler) admit(c *gin.Context) (release func(), ok bool) {
	principal, _ := auth.FromContext(c.Request.Context())
	release, ok = h.service.admit(string(principal.Kind) + ":" + principal.ID)
	if !ok {
		c.Header("Retry-After", "1")
		httpapi.AbortError(c, http.StatusTooManyRequests, "too_many_requests", "too many signal reads in flight for this caller; try again shortly")
	}
	return release, ok
}

func (h *Handler) fail(c *gin.Context, what string, err error) {
	if clientgone.Handle(c, h.logger, what, err) {
		return
	}
	if errors.Is(err, ErrInvalid) {
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	h.logger.ErrorContext(c.Request.Context(), what+" failed", logattrs.Failure("internal", err)...)
	httpapi.AbortError(c, http.StatusInternalServerError, "internal", "internal error")
}

// readQuery refuses a parameter it does not know, and one given twice unless it repeats.
func readQuery(c *gin.Context, allowed map[string]bool) (url.Values, bool) {
	query, err := url.ParseQuery(c.Request.URL.RawQuery)
	if err != nil {
		httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", "the query string is malformed")
		return nil, false
	}
	for _, name := range slices.Sorted(maps.Keys(query)) {
		repeats, known := allowed[name]
		switch {
		case !known:
			httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", "unknown query parameter "+strconv.Quote(name))
			return nil, false
		case !repeats && len(query[name]) != 1:
			httpapi.AbortError(c, http.StatusBadRequest, "invalid_request", name+" must be given once")
			return nil, false
		}
	}
	return query, true
}
