package drafthttp_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/slashobserve/slashobserve/internal/agent/tools"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/drafthttp"
)

type drafter struct {
	draft tools.Draft
	err   error
	got   []tools.DraftInput
}

func (d *drafter) DraftQuery(_ context.Context, in tools.DraftInput) (tools.Draft, error) {
	d.got = append(d.got, in)
	return d.draft, d.err
}

func serve(ctx context.Context, t *testing.T, d *drafter, role auth.Role, body string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	var logs bytes.Buffer
	engine := gin.New()
	group := engine.Group("/api/v1", func(c *gin.Context) {
		if role != "" {
			c.Request = c.Request.WithContext(auth.WithPrincipal(c.Request.Context(), auth.Principal{Kind: auth.KindUser, ID: "u1", Role: role}))
		}
	})
	drafthttp.NewHandler(d, slog.New(slog.NewTextHandler(&logs, nil))).Register(auth.NewRoutes(group))
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/v1/datasources/prom/draft-query", strings.NewReader(body))
	w := httptest.NewRecorder()
	engine.ServeHTTP(w, req)
	return w, logs.String()
}

func TestADraftAnswersTheDrafterResult(t *testing.T) {
	t.Parallel()
	d := &drafter{draft: tools.Draft{Query: "up", Language: "promql", Explanation: "Targets that are up.", Warnings: []string{}}}
	w, _ := serve(t.Context(), t, d, auth.RoleViewer, `{"question":"what is up","from":"now-1h","to":"now","signal":"metrics"}`)
	want := `{"query":"up","language":"promql","trace_filters":null,"explanation":"Targets that are up.","warnings":[]}`
	if w.Code != http.StatusOK || w.Body.String() != want {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
	if !reflect.DeepEqual(d.got, []tools.DraftInput{{DatasourceUID: "prom", Question: "what is up", Signal: "metrics", From: "now-1h", To: "now"}}) {
		t.Errorf("drafter got %+v", d.got)
	}
}

func TestADraftRefusesAPrincipalWithoutARoleAndABadBody(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		role   auth.Role
		body   string
		status int
	}{
		{"no principal", "", `{"question":"q"}`, http.StatusForbidden},
		{"unknown field", auth.RoleViewer, `{"question":"q","model":"x"}`, http.StatusBadRequest},
		{"too large", auth.RoleViewer, `{"question":"` + strings.Repeat("a", 16<<10) + `"}`, http.StatusRequestEntityTooLarge},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d := &drafter{}
			w, _ := serve(t.Context(), t, d, c.role, c.body)
			if w.Code != c.status || d.got != nil {
				t.Errorf("got %d %s, drafter called %d times", w.Code, w.Body, len(d.got))
			}
		})
	}
}

func TestACannotTranslateAnswers422WithItsReason(t *testing.T) {
	t.Parallel()
	d := &drafter{err: fmt.Errorf("draft: %w", &tools.CannotTranslate{Reason: "No metric counts logins."})}
	w, _ := serve(t.Context(), t, d, auth.RoleViewer, `{"question":"logins"}`)
	want := `{"error":"No metric counts logins.","code":"cannot_translate","reason":"No metric counts logins."}`
	if w.Code != http.StatusUnprocessableEntity || w.Body.String() != want {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}

func TestDraftFailuresAnswerTheirCodeAndStatus(t *testing.T) {
	t.Parallel()
	cases := []struct {
		err     error
		status  int
		code    string
		message string
	}{
		{tools.ErrDraftInvalid, http.StatusBadRequest, "invalid_request", tools.ErrDraftInvalid.Error()},
		{tools.ErrDraftNotFound, http.StatusNotFound, "not_found", tools.ErrDraftNotFound.Error()},
		{tools.ErrDraftTooMany, http.StatusTooManyRequests, "too_many_requests", tools.ErrDraftTooMany.Error()},
		{tools.ErrDraftBusy, http.StatusTooManyRequests, "agent_busy", tools.ErrDraftBusy.Error()},
		{tools.ErrDraftProvider, http.StatusBadGateway, "provider_error", tools.ErrDraftProvider.Error()},
		{tools.ErrDraftUnavailable, http.StatusServiceUnavailable, "agent_unavailable", "No model is configured on this server, so Ask is off."},
		{tools.ErrDraftStopped, http.StatusServiceUnavailable, "agent_unavailable", tools.ErrDraftStopped.Error()},
		{tools.ErrDraftTimeout, http.StatusGatewayTimeout, "draft_timeout", tools.ErrDraftTimeout.Error()},
		{&tools.DatasourceError{Code: "datasource_error", Message: "Prometheus answered 500."}, http.StatusBadGateway, "datasource_error", "Prometheus answered 500."},
	}
	for _, c := range cases {
		t.Run(c.code, func(t *testing.T) {
			t.Parallel()
			w, logs := serve(t.Context(), t, &drafter{err: c.err}, auth.RoleViewer, `{"question":"q"}`)
			want := fmt.Sprintf(`{"code":%q,"error":%q}`, c.code, c.message)
			if w.Code != c.status || w.Body.String() != want || logs != "" {
				t.Errorf("got %d %s, logs %q", w.Code, w.Body, logs)
			}
		})
	}
}

func TestAnUnknownFailureAnswersInternalAndIsLogged(t *testing.T) {
	t.Parallel()
	w, logs := serve(t.Context(), t, &drafter{err: errors.New("pool closed")}, auth.RoleViewer, `{"question":"q"}`)
	if w.Code != http.StatusInternalServerError || w.Body.String() != `{"code":"internal","error":"internal error"}` {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
	if !strings.Contains(logs, `msg="draft query failed"`) || !strings.Contains(logs, "datasource_uid=prom") {
		t.Errorf("logs = %q", logs)
	}
}

func TestAClientThatWentAwayGets499(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	w, _ := serve(ctx, t, &drafter{err: context.Canceled}, auth.RoleViewer, `{"question":"q"}`)
	if w.Code != 499 || w.Body.Len() != 0 {
		t.Errorf("got %d %s", w.Code, w.Body)
	}
}
