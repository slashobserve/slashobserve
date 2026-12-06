package homedash

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/folders/foldertest"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(dbtest.Main(m))
}

type env struct {
	d       *dbtest.Database
	service *Service
	engine  *gin.Engine
	people  map[string]auth.Principal
}

func newEnv(t *testing.T) *env {
	d := dbtest.New(t)
	e := &env{d: d, service: New(d.DB, folders.NewAccess(d.DB)), engine: gin.New(), people: map[string]auth.Principal{}}
	group := e.engine.Group("/api/v1", func(c *gin.Context) {
		c.Request = c.Request.WithContext(auth.WithPrincipal(c.Request.Context(), e.people[c.GetHeader("X-As")]))
	})
	NewHandler(e.service, slog.Default()).Register(auth.NewRoutes(group))
	return e
}

func scalar[T any](t *testing.T, d *dbtest.Database, query string, args ...any) T {
	t.Helper()
	conn, err := pgx.Connect(t.Context(), d.URL())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	var v T
	if err := conn.QueryRow(t.Context(), query, args...).Scan(&v); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return v
}

func (e *env) person(t *testing.T, name, display string) auth.Principal {
	id := scalar[string](t, e.d, `WITH u AS (INSERT INTO users (oidc_issuer, oidc_subject, email, name, role) VALUES ('test', $1, lower($1) || '@example.com', $2, 'viewer') RETURNING id, role), m AS (INSERT INTO workspace_members (workspace_id, user_id, role) SELECT '00000000-0000-0000-0000-000000000001', id, role FROM u) SELECT id::text FROM u`, name, display)
	p := auth.Principal{Kind: auth.KindUser, ID: id, Name: name, Role: auth.RoleViewer}
	e.people[name] = p
	return p
}

func (e *env) dashboard(t *testing.T) pgtype.UUID {
	id, err := db.ParseUUID(scalar[string](t, e.d, `INSERT INTO dashboards (workspace_id, title, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
VALUES ('00000000-0000-0000-0000-000000000001', 'CPU', 1, 'user', gen_random_uuid(), 'Seed', 'direct') RETURNING id::text`))
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *env) do(as, method, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/me/home-dashboard", strings.NewReader(body))
	req.Header.Set("X-As", as)
	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	return rec
}

func wantBody(t *testing.T, rec *httptest.ResponseRecorder, status int, body string) {
	t.Helper()
	var got, want any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != status {
		t.Fatalf("%d %s, want %d", rec.Code, rec.Body, status)
	}
	_ = json.Unmarshal([]byte(body), &want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("body = %s\nwant %s", rec.Body, body)
	}
}

func TestAHomeDashboardIsShownOnlyWhileItsOwnerCanReadIt(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	vic := e.person(t, "Vic", "Vic")
	dash := e.dashboard(t)
	wantBody(t, e.do("Vic", http.MethodGet, ""), 200, `{"status":"none","dashboard":null,"set_at":null}`)
	rec := e.do("Vic", http.MethodPut, `{"dashboard_id":"`+dash.String()+`"}`)
	var got homeJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.Status != StatusOK || got.SetAt == nil ||
		*got.Dashboard != (dashboardJSON{ID: dash.String(), Title: "CPU", FolderID: scalar[string](t, e.d, `SELECT id::text FROM folders WHERE general`), FolderTitle: "General"}) {
		t.Fatalf("set: %d %s", rec.Code, rec.Body)
	}

	foldertest.Move(t, e.d, dash, foldertest.Restricted(t, e.d, "Hidden", "nobody"))
	home, err := e.service.Get(t.Context(), vic)
	if err != nil || home.Status != StatusUnreadable || home.Title != "" || home.DashboardID != dash.String() {
		t.Errorf("hidden home = %+v, %v", home, err)
	}
	rec = e.do("Vic", http.MethodGet, "")
	if !strings.Contains(rec.Body.String(), `"status":"unreadable","dashboard":null,"set_at":"`) {
		t.Errorf("hidden home body = %s", rec.Body)
	}
	notFound := `{"error":"dashboard not found","code":"not_found"}`
	wantBody(t, e.do("Vic", http.MethodPut, `{"dashboard_id":"`+dash.String()+`"}`), 404, notFound)
	wantBody(t, e.do("Vic", http.MethodPut, `{"dashboard_id":"0190a000-0000-7000-8000-00000000abcd"}`), 404, notFound)
	wantBody(t, e.do("Vic", http.MethodPut, `{"dashboard_id":"nope"}`), 400, `{"error":"dashboard_id must be a UUID","code":"invalid_request"}`)

	e.d.Exec(t, `DELETE FROM dashboards WHERE id = $1`, dash)
	if home, err := e.service.Get(t.Context(), vic); err != nil || home.Status != StatusGone {
		t.Errorf("deleted home = %+v, %v", home, err)
	}
	if rec := e.do("Vic", http.MethodDelete, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("clear: %d", rec.Code)
	}
	wantBody(t, e.do("Vic", http.MethodGet, ""), 200, `{"status":"none","dashboard":null,"set_at":null}`)
}

func TestAKeyHasNoHomeDashboard(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.people["key"] = auth.Principal{Kind: auth.KindServiceAccount, ID: "0190a000-0000-7000-8000-000000000001", Role: auth.RoleAdmin}
	refused := `{"error":"` + sessionRequiredMessage + `","code":"user_session_required"}`
	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		wantBody(t, e.do("key", method, `{}`), 403, refused)
	}
}

func TestHomeDashboardFailuresAnswerInternal(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	vic := e.person(t, "Vic", "Vic")
	dash := e.dashboard(t)
	broken := auth.Principal{Kind: auth.KindUser, ID: "x"}
	if _, err := e.service.Get(t.Context(), broken); err == nil {
		t.Error("a malformed id reads")
	}
	if err := e.service.Set(t.Context(), broken, dash); err == nil {
		t.Error("a malformed id sets")
	}
	if err := e.service.Clear(t.Context(), broken); err == nil {
		t.Error("a malformed id clears")
	}
	if err := e.service.Set(t.Context(), vic, dash); err != nil {
		t.Fatal(err)
	}
	e.d.Exec(t, `ALTER TABLE folder_permissions RENAME TO gone`)
	if _, err := e.service.Get(t.Context(), vic); err == nil {
		t.Error("a failing access read is hidden")
	}
	internal := `{"error":"internal error","code":"internal"}`
	wantBody(t, e.do("Vic", http.MethodPut, `{"dashboard_id":"`+dash.String()+`"}`), 500, internal)
	e.d.Exec(t, `ALTER TABLE home_dashboards RENAME TO gone_home`)
	wantBody(t, e.do("Vic", http.MethodGet, ""), 500, internal)
	wantBody(t, e.do("Vic", http.MethodDelete, ""), 500, internal)
	wantBody(t, e.do("Vic", http.MethodPut, `{`), 400, `{"error":"request body is not valid JSON; send one JSON object","code":"invalid_request"}`)
}
