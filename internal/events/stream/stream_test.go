package stream

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/audit/trail"
	"github.com/slashobserve/slashobserve/internal/audit/trail/trailtest"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/dashboards"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/events"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/folders/foldertest"
	"github.com/slashobserve/slashobserve/internal/logtest"
	"github.com/slashobserve/slashobserve/internal/queryproxy"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

var inDefault = workspace.With(context.Background(), workspace.Default())

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(dbtest.Main(m))
}

type principals struct {
	mu  sync.Mutex
	by  map[string]auth.Principal
	err error
}

func (p *principals) set(token string, who auth.Principal) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.by[token] = who
}

func (p *principals) drop(token string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.by, token)
}

func (p *principals) fail(err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.err = err
}

func (p *principals) RequestPrincipal(r *http.Request) (auth.Principal, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return auth.Principal{}, false, p.err
	}
	who, ok := p.by[r.Header.Get("X-Token")]
	return who, ok, nil
}

type env struct {
	t      *testing.T
	d      *dbtest.Database
	broker *events.Broker
	people *principals
	access *folders.Access
	dash   *dashboards.Service
	logger *slog.Logger
	logs   *logtest.Capture
}

func newEnv(t *testing.T) *env {
	t.Helper()
	d := dbtest.New(t)
	logger, logs := logtest.New()
	broker := events.NewBroker(d.Listen, logger, workspace.NewServed(workspace.Default()))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	ready, err := broker.Follow(inDefault)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(done)
		broker.Run(ctx)
	}()
	t.Cleanup(func() {
		broker.Close()
		cancel()
		<-done
	})
	select {
	case <-ready.Wakes():
		ready.Close()
	case <-time.After(10 * time.Second):
		t.Fatal("the broker never started listening")
	}
	reg, err := datasource.NewRegistry(logger)
	if err != nil {
		t.Fatal(err)
	}
	access := folders.NewAccess(d.DB)
	return &env{
		t: t, d: d, broker: broker, people: &principals{by: map[string]auth.Principal{}}, access: access,
		dash: dashboards.New(d.DB, queryproxy.NewRunner(reg, logger), access, logger), logger: logger, logs: logs,
	}
}

func (e *env) user(name string, role auth.Role) auth.Principal {
	e.t.Helper()
	var id string
	err := e.d.SQLDB(e.t).QueryRowContext(e.t.Context(), `WITH u AS (INSERT INTO users (oidc_issuer, oidc_subject, email, name, role) VALUES ('https://idp', $1, $1 || '@example.com', $1, $2) RETURNING id, role), m AS (INSERT INTO workspace_members (workspace_id, user_id, role) SELECT '00000000-0000-0000-0000-000000000001', id, role FROM u) SELECT id FROM u`, name, string(role)).Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	p := auth.Principal{Kind: auth.KindUser, ID: id, Name: name, Role: role}
	e.people.set(name, p)
	return p
}

const spec = `{"specVersion":"0","title":"%s","time":{"from":"now-15m","to":"now"},"panels":[{"id":"p1","type":"text","title":"Notes","gridPos":{"x":0,"y":0,"w":6,"h":4},"content":"hi"}]}`

func (e *env) dispatched(change func()) {
	e.t.Helper()
	f, err := e.broker.Follow(inDefault)
	if err != nil {
		e.t.Fatal(err)
	}
	defer f.Close()
	change()
	select {
	case <-f.Wakes():
	case <-time.After(15 * time.Second):
		e.t.Fatal("the change was never dispatched")
	}
}

func (e *env) dashboard(by auth.Principal, title string, folder pgtype.UUID) dashboards.Dashboard {
	e.t.Helper()
	var d dashboards.Dashboard
	e.dispatched(func() {
		var err error
		if d, _, err = e.dash.Create(e.ctx(by), by, folder, []byte(strings.Replace(spec, "%s", title, 1)), "made"); err != nil {
			e.t.Fatal(err)
		}
	})
	return d
}

func (e *env) save(by auth.Principal, d dashboards.Dashboard, parent int) {
	e.t.Helper()
	id := uuidOf(e.t, d.ID)
	e.dispatched(func() {
		if _, err := e.dash.Save(e.ctx(by), by, dashboards.SaveInput{DashboardID: id, Parent: parent, Spec: []byte(strings.Replace(spec, "%s", d.Title+" v2", 1)), Summary: "edit"}); err != nil {
			e.t.Fatal(err)
		}
	})
}

func (e *env) ctx(p auth.Principal) context.Context {
	return datasource.WithAccess(e.t.Context(), datasource.Access{By: p})
}

func (e *env) twoFailedChecks(msg string, code ...string) {
	e.t.Helper()
	n := 0
	for _, r := range e.logs.Records(e.t) {
		if r["msg"] == msg {
			n++
			if r["error_code"] != append(code, "stream_auth_check_failed")[0] {
				e.t.Errorf("log = %v", r)
			}
		}
	}
	if n != maxFailedChecks {
		e.t.Errorf("%q logged %d times, want once per failed check", msg, n)
	}
}

func uuidOf(t *testing.T, s string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := id.Scan(s); err != nil {
		t.Fatal(err)
	}
	return id
}

type registrar interface{ Register(auth.Routes) }

func (e *env) serve(h registrar) *httptest.Server {
	e.t.Helper()
	r := gin.New()
	g := r.Group("/api/v1", func(c *gin.Context) {
		p, ok, _ := e.people.RequestPrincipal(c.Request)
		if !ok {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		c.Request = c.Request.WithContext(workspace.With(auth.WithPrincipal(c.Request.Context(), p), workspace.Default()))
	})
	h.Register(auth.NewRoutes(g))
	srv := httptest.NewServer(r)
	e.t.Cleanup(srv.Close)
	return srv
}

type frame struct {
	id, event string
	data      map[string]any
}

type sse struct {
	t      *testing.T
	resp   *http.Response
	body   map[string]any
	frames chan frame
	retry  string
	cancel context.CancelFunc
}

func open(t *testing.T, srv *httptest.Server, token, path string, header ...string) *sse {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Token", token)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	s := &sse{t: t, resp: resp, frames: make(chan frame, 64), cancel: cancel}
	t.Cleanup(func() {
		cancel()
		_ = resp.Body.Close()
	})
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		_ = json.Unmarshal(raw, &s.body)
		close(s.frames)
		return s
	}
	scanner := bufio.NewScanner(resp.Body)
	if !scanner.Scan() || !strings.HasPrefix(scanner.Text(), "retry: ") {
		t.Fatalf("first line = %q", scanner.Text())
	}
	s.retry = strings.TrimPrefix(scanner.Text(), "retry: ")
	go func() {
		defer close(s.frames)
		var f frame
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case line == "":
				if f.event != "" {
					s.frames <- f
				}
				f = frame{}
			case strings.HasPrefix(line, "id: "):
				f.id = strings.TrimPrefix(line, "id: ")
			case strings.HasPrefix(line, "event: "):
				f.event = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &f.data)
			}
		}
	}()
	return s
}

func (s *sse) next() frame {
	s.t.Helper()
	select {
	case f, ok := <-s.frames:
		if !ok {
			s.t.Fatal("the stream ended")
		}
		return f
	case <-time.After(15 * time.Second):
		s.t.Fatal("no frame within 15s")
	}
	return frame{}
}

func (s *sse) expect(event string) frame {
	s.t.Helper()
	f := s.next()
	if f.event != event {
		s.t.Fatalf("frame = %+v, want %s", f, event)
	}
	return f
}

func (s *sse) expectClosed() frame {
	s.t.Helper()
	f := s.next()
	for f.event == "activity" {
		f = s.next()
	}
	if f.event != "closed" {
		s.t.Fatalf("frame = %+v, want closed", f)
	}
	return f
}

func (s *sse) ends() {
	s.t.Helper()
	select {
	case f, ok := <-s.frames:
		if ok {
			s.t.Fatalf("frame %+v after the stream should have ended", f)
		}
	case <-time.After(15 * time.Second):
		s.t.Fatal("the stream did not end")
	}
}

func passThrough(c *gin.Context) { c.Next() }

func TestADashboardStreamForwardsOnlyItsOwnEventsUntilTheServerStops(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	eddie := e.user("eddie", auth.RoleEditor)
	mine := e.dashboard(eddie, "Checkout", pgtype.UUID{})
	other := e.dashboard(eddie, "Cart", pgtype.UUID{})
	srv := e.serve(NewHandler(e.broker, e.dash, e.people, e.access, e.access.RequireDashboard(folders.NeedView), e.logger))

	s := open(t, srv, "eddie", "/api/v1/dashboards/"+mine.ID+"/events")
	if s.resp.StatusCode != http.StatusOK || s.retry != "3000" || s.resp.Header.Get("Content-Type") != "text/event-stream" ||
		s.resp.Header.Get("Cache-Control") != "no-store" || s.resp.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatalf("open = %d %v", s.resp.StatusCode, s.resp.Header)
	}
	if f := s.expect("ready"); f.data["dashboard_id"] != mine.ID || f.data["latest_version"] != 1.0 {
		t.Errorf("ready = %v", f.data)
	}
	e.save(eddie, other, 1)
	e.save(eddie, mine, 1)
	if f := s.expect(events.TypeVersionCreated); f.data["dashboard_id"] != mine.ID || f.data["version"] != 2.0 || f.data["summary"] != "edit" {
		t.Errorf("version event = %v", f.data)
	}

	e.d.Exec(t, `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE query LIKE 'LISTEN%' AND datname = current_database() AND pid <> pg_backend_pid()`)
	if f := s.expect(events.TypeResync); len(f.data) != 1 || f.data["dashboard_id"] != mine.ID {
		t.Errorf("resync = %v, want only the dashboard id", f.data)
	}

	e.broker.Close()
	if f := s.expect("closed"); f.data["reason"] != "stopping" {
		t.Errorf("closed = %v", f.data)
	}
	s.ends()
	if r := open(t, srv, "eddie", "/api/v1/dashboards/"+mine.ID+"/events"); r.resp.StatusCode != http.StatusServiceUnavailable || r.body["code"] != "shutting_down" {
		t.Errorf("after close = %d %v", r.resp.StatusCode, r.body)
	}
}

type failingDashboards struct{ err error }

func (f failingDashboards) LatestVersion(context.Context, pgtype.UUID) (int, error) { return 0, f.err }

func TestADashboardStreamOpensOnlyForAKnownDashboardWithinItsSlots(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	eddie := e.user("eddie", auth.RoleEditor)
	e.user("nina", auth.RoleEditor)
	e.user("olga", auth.RoleEditor)
	mine := e.dashboard(eddie, "Checkout", pgtype.UUID{})
	h := NewHandler(e.broker, e.dash, e.people, e.access, passThrough, e.logger)
	h.slots = newSlots(1, 2)
	srv := e.serve(h)
	path := "/api/v1/dashboards/" + mine.ID + "/events"

	for _, tc := range []struct {
		id   string
		code int
		want string
	}{
		{"checkout", http.StatusBadRequest, "invalid_request"},
		{strings.ReplaceAll(mine.ID, "-", ""), http.StatusBadRequest, "invalid_request"},
		{"00000000-0000-0000-0000-000000000001", http.StatusNotFound, "not_found"},
	} {
		if r := open(t, srv, "eddie", "/api/v1/dashboards/"+tc.id+"/events"); r.resp.StatusCode != tc.code || r.body["code"] != tc.want {
			t.Errorf("%s = %d %v", tc.id, r.resp.StatusCode, r.body)
		}
	}

	open(t, srv, "eddie", path).expect("ready")
	if r := open(t, srv, "eddie", path); r.resp.StatusCode != http.StatusTooManyRequests || r.body["code"] != "too_many_streams" || r.body["reason"] != "per_caller" {
		t.Errorf("second stream = %d %v", r.resp.StatusCode, r.body)
	}
	open(t, srv, "nina", path).expect("ready")
	if r := open(t, srv, "olga", path); r.resp.StatusCode != http.StatusServiceUnavailable || r.body["reason"] != "server_capacity" {
		t.Errorf("third stream = %d %v", r.resp.StatusCode, r.body)
	}

	failing := e.serve(NewHandler(e.broker, failingDashboards{err: errors.New("dial tcp db.internal: secret refused")}, e.people, e.access, passThrough, e.logger))
	if r := open(t, failing, "eddie", path); r.resp.StatusCode != http.StatusInternalServerError || r.body["code"] != "internal" {
		t.Errorf("failing read = %d %v", r.resp.StatusCode, r.body)
	}
	e.logs.AssertSafeFailure(t, e.logs.Find(t, "read latest version for event stream"), "latest_version_failed", "secret refused")
}

type failingAccess struct{}

func (failingAccess) Dashboard(context.Context, auth.Principal, pgtype.UUID) (folders.DashboardAccess, error) {
	return folders.DashboardAccess{}, errors.New("levels: access detail")
}

func (e *env) handler(configure func(*Handler)) *httptest.Server {
	h := NewHandler(e.broker, e.dash, e.people, e.access, passThrough, e.logger)
	configure(h)
	return e.serve(h)
}

func TestADashboardStreamReChecksItsCaller(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	eddie := e.user("eddie", auth.RoleEditor)
	mine := e.dashboard(eddie, "Checkout", foldertest.Open(t, e.d, "Ops"))
	path := "/api/v1/dashboards/" + mine.ID + "/events"

	s := open(t, e.handler(func(h *Handler) { h.roleInterval = 5 * time.Millisecond }), "eddie", path)
	s.expect("ready")
	e.people.set("eddie", auth.Principal{Kind: auth.KindUser, ID: eddie.ID, Name: "eddie", Role: auth.RoleViewer})
	if f := s.expect(events.TypeRoleChanged); f.data["role"] != "viewer" || f.data["dashboard_id"] != mine.ID {
		t.Errorf("role change = %v", f.data)
	}
	foldertest.Move(t, e.d, uuidOf(t, mine.ID), foldertest.AdminsOnly(t, e.d, "Finance"))
	if err := events.Notify(t.Context(), e.d.Queries(), 0, &events.Event{Type: events.TypeDashboardMoved, DashboardID: mine.ID}); err != nil {
		t.Fatal(err)
	}
	if f := s.expect("closed"); f.data["reason"] != "access_lost" {
		t.Errorf("after the move = %v", f.data)
	}
	s.ends()
	foldertest.Move(t, e.d, uuidOf(t, mine.ID), foldertest.Open(t, e.d, "Back"))

	pinged := e.handler(func(h *Handler) { h.pingInterval = 5 * time.Millisecond })
	e.people.set("gone", eddie)
	s = open(t, pinged, "gone", path)
	s.expect("ready")
	e.people.drop("gone")
	if f := s.expect("closed"); f.data["reason"] != "access_lost" {
		t.Errorf("signed out = %v", f.data)
	}

	s = open(t, pinged, "eddie", path)
	s.expect("ready")
	e.people.fail(errors.New("session store down"))
	if f := s.expect("closed"); f.data["reason"] != "check_failed" {
		t.Errorf("failing checks = %v", f.data)
	}
	e.twoFailedChecks("re-check event stream credentials")
	e.people.fail(nil)

	s = open(t, e.handler(func(h *Handler) {
		h.access = failingAccess{}
		h.pingInterval = 5 * time.Millisecond
	}), "eddie", path)
	s.expect("ready")
	if f := s.expect("closed"); f.data["reason"] != "check_failed" {
		t.Errorf("failing access checks = %v", f.data)
	}
	e.twoFailedChecks("re-check event stream dashboard access", "stream_access_check_failed")

	s = open(t, e.handler(func(h *Handler) { h.lifetime = 5 * time.Millisecond }), "eddie", path)
	s.expect("ready")
	if f := s.expect("closed"); f.data["reason"] != "lifetime" {
		t.Errorf("lifetime = %v", f.data)
	}
}

func TestEndAfterCheck(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		valid, failed bool
		left          int
		want          closeReason
	}{
		{true, false, 0, stillOpen},
		{true, true, 1, stillOpen},
		{true, true, 0, closedCheckFailed},
		{false, false, 1, closedAccessLost},
		{false, true, 1, unannounced},
	} {
		if got := endAfterCheck(tc.valid, tc.failed, tc.left); got != tc.want {
			t.Errorf("endAfterCheck(%v, %v, %d) = %q, want %q", tc.valid, tc.failed, tc.left, got, tc.want)
		}
	}
	s := newSlots(1, 1)
	if status, _ := s.acquire("a"); status != 0 {
		t.Fatal("first acquire refused")
	}
	s.release("a")
	if status, _ := s.acquire("b"); status != 0 || len(s.byPrincipal) != 1 {
		t.Errorf("a released slot is not reusable: %d %v", status, s.byPrincipal)
	}
}

type activityLog struct {
	*activity.Store
	mu                             sync.Mutex
	startErr, audienceErr, nextErr error
}

func (l *activityLog) fail(start, audience, next error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.startErr, l.audienceErr, l.nextErr = start, audience, next
}

func (l *activityLog) Start(ctx context.Context, lastEventID string) (activity.Position, bool, error) {
	l.mu.Lock()
	err := l.startErr
	l.mu.Unlock()
	if err != nil {
		return activity.Position{}, false, err
	}
	return l.Store.Start(ctx, lastEventID)
}

func (l *activityLog) Audience(ctx context.Context, p auth.Principal) (folders.Audience, error) {
	l.mu.Lock()
	err := l.audienceErr
	l.mu.Unlock()
	if err != nil {
		return folders.Audience{}, err
	}
	return l.Store.Audience(ctx, p)
}

func (l *activityLog) Next(ctx context.Context, a folders.Audience, f activity.Filter, from activity.Position, limit int) ([]activity.Event, activity.Position, bool, error) {
	l.mu.Lock()
	err := l.nextErr
	l.mu.Unlock()
	if err != nil {
		return nil, from, false, err
	}
	return l.Store.Next(ctx, a, f, from, limit)
}

func TestTheActivityStreamSendsWhatTheCallerMaySeeAndResumes(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	eddie := e.user("eddie", auth.RoleEditor)
	e.user("nina", auth.RoleEditor)
	e.people.set("ghost", auth.Principal{Kind: auth.KindUser, ID: "not-a-uuid", Role: auth.RoleViewer})
	log := &activityLog{Store: activity.NewStore(e.d.DB, e.access)}
	h := NewActivityHandler(e.broker, log, e.people, e.logger)
	srv := e.serve(h)
	e.dashboard(eddie, "Before", pgtype.UUID{})

	from := open(t, e.activity(func(*ActivityHandler) {}), "eddie", "/api/v1/activity/stream", "Last-Event-ID", "0")
	from.expect("ready")
	early := from.expect("activity")
	if early.id == "" || early.data["type"] != "dashboard.created" {
		t.Fatalf("first activity = %+v", early)
	}

	ops := foldertest.Open(t, e.d, "Ops")
	live := open(t, srv, "eddie", "/api/v1/activity/stream?type=dashboard.created")
	live.expect("ready")
	hidden := open(t, srv, "nina", "/api/v1/activity/stream")
	hidden.expect("ready")
	e.dashboard(eddie, "After", pgtype.UUID{})
	f := live.expect("activity")
	for path(f.data, "data", "title") == "Before" {
		f = live.expect("activity")
	}
	if path(f.data, "data", "title") != "After" || f.id != "2" {
		t.Errorf("live activity = %+v", f)
	}
	shared := e.dashboard(eddie, "Shared", ops)
	if f := hidden.expect("activity"); f.data["dashboard_id"] != shared.ID {
		t.Errorf("nina's first activity = %+v, want only the dashboard in a shared folder", f)
	}
	if f := live.expect("activity"); f.data["dashboard_id"] != shared.ID {
		t.Errorf("live activity = %+v", f)
	}

	resumed := open(t, srv, "eddie", "/api/v1/activity/stream", "Last-Event-ID", "999999")
	resumed.expect("ready")
	resumed.expect("reset")

	for _, tc := range []struct {
		token, query, lastID string
		code                 int
		want                 string
	}{
		{"eddie", "?type=nope", "", http.StatusBadRequest, "invalid_request"},
		{"eddie", "", "-1", http.StatusBadRequest, "invalid_request"},
		{"ghost", "", "", http.StatusForbidden, "forbidden_role"},
	} {
		r := open(t, srv, tc.token, "/api/v1/activity/stream"+tc.query, "Last-Event-ID", tc.lastID)
		if r.resp.StatusCode != tc.code || r.body["code"] != tc.want {
			t.Errorf("%s %s %s = %d %v", tc.token, tc.query, tc.lastID, r.resp.StatusCode, r.body)
		}
	}

	log.fail(nil, nil, errors.New("relation activity: secret detail"))
	e.dashboard(eddie, "Breaks", pgtype.UUID{})
	if closed := live.expectClosed(); closed.data["reason"] != "read_failed" {
		t.Errorf("failed read = %+v", closed)
	}
	for _, r := range e.logs.Records(t) {
		if r["msg"] == "read activity stream" {
			e.logs.AssertSafeFailure(t, r, "activity_stream_failed", "secret detail")
		}
	}

	log.fail(errors.New("relation activity: start detail"), nil, nil)
	if r := open(t, srv, "eddie", "/api/v1/activity/stream"); r.resp.StatusCode != http.StatusInternalServerError || r.body["code"] != "internal" {
		t.Errorf("failing start = %d %v", r.resp.StatusCode, r.body)
	}
	e.logs.AssertSafeFailure(t, e.logs.Find(t, "start activity stream"), "activity_stream_failed", "start detail")

	log.fail(nil, nil, nil)
	pinged := NewActivityHandler(e.broker, log, e.people, e.logger)
	pinged.pingInterval = 5 * time.Millisecond
	s := open(t, e.serve(pinged), "eddie", "/api/v1/activity/stream")
	s.expect("ready")
	log.fail(nil, errors.New("levels: audience detail"), nil)
	if f := s.expectClosed(); f.data["reason"] != "check_failed" {
		t.Errorf("failing audience = %v", f.data)
	}
	e.twoFailedChecks("re-check activity stream access", "stream_access_check_failed")
}

func path(v any, keys ...string) any {
	for _, k := range keys {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}

func (e *env) activity(configure func(*ActivityHandler)) *httptest.Server {
	h := NewActivityHandler(e.broker, activity.NewStore(e.d.DB, e.access), e.people, e.logger)
	configure(h)
	return e.serve(h)
}

func TestTheActivityStreamRetriesWhileAnOlderTransactionHoldsActivityBack(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	eddie := e.user("eddie", auth.RoleEditor)
	s := open(t, e.activity(func(h *ActivityHandler) { h.retryInterval = 5 * time.Millisecond }), "eddie", "/api/v1/activity/stream")
	s.expect("ready")
	tx, err := e.d.SQLDB(t).BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	var xid string
	if err := tx.QueryRowContext(t.Context(), `SELECT txid_current()::text`).Scan(&xid); err != nil {
		t.Fatal(err)
	}
	made := e.dashboard(eddie, "Held", pgtype.UUID{})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if f := s.expect("activity"); f.data["dashboard_id"] != made.ID {
		t.Errorf("held activity = %+v", f)
	}
}

func TestTheActivityStreamReChecksItsCallerAtEachPing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.user("eddie", auth.RoleEditor)
	pinged := e.activity(func(h *ActivityHandler) {
		h.pingInterval = 5 * time.Millisecond
		h.slots = newSlots(1, 5)
	})

	s := open(t, pinged, "eddie", "/api/v1/activity/stream")
	s.expect("ready")
	if r := open(t, pinged, "eddie", "/api/v1/activity/stream"); r.resp.StatusCode != http.StatusTooManyRequests || r.body["reason"] != "per_caller" {
		t.Errorf("second stream = %d %v", r.resp.StatusCode, r.body)
	}
	e.people.fail(errors.New("session store down"))
	if f := s.expect("closed"); f.data["reason"] != "check_failed" {
		t.Errorf("failing checks = %v", f.data)
	}
	e.twoFailedChecks("re-check activity stream credentials")
	e.people.fail(nil)

	for token, change := range map[string]func(){
		"signed-out": func() { e.people.drop("signed-out") },
		"broken-id": func() {
			e.people.set("broken-id", auth.Principal{Kind: auth.KindUser, ID: "not-a-uuid", Role: auth.RoleEditor})
		},
	} {
		e.user(token, auth.RoleEditor)
		s = open(t, pinged, token, "/api/v1/activity/stream")
		s.expect("ready")
		change()
		if f := s.expect("closed"); f.data["reason"] != "access_lost" {
			t.Errorf("%s = %v", token, f.data)
		}
	}

	s = open(t, e.activity(func(h *ActivityHandler) { h.lifetime = 5 * time.Millisecond }), "eddie", "/api/v1/activity/stream")
	s.expect("ready")
	if f := s.expect("closed"); f.data["reason"] != "lifetime" {
		t.Errorf("lifetime = %v", f.data)
	}
	e.broker.Close()
	if r := open(t, pinged, "eddie", "/api/v1/activity/stream"); r.resp.StatusCode != http.StatusServiceUnavailable || r.body["code"] != "shutting_down" {
		t.Errorf("after close = %d %v", r.resp.StatusCode, r.body)
	}
}

func TestTheAuditStreamFollowsNewEventsForAdminsOnly(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.user("root", auth.RoleAdmin)
	e.user("eddie", auth.RoleEditor)
	srv := e.audit(func(h *AuditHandler) { h.pollInterval = 5 * time.Millisecond })

	if r := open(t, srv, "eddie", "/api/v1/audit/stream"); r.resp.StatusCode != http.StatusForbidden {
		t.Errorf("editor = %d %v", r.resp.StatusCode, r.body)
	}
	s := open(t, srv, "root", "/api/v1/audit/stream?q=action%3Adashboard.update")
	ready := s.expect("ready")
	if ready.id == "" {
		t.Errorf("ready carries no id")
	}
	ids := trailtest.Insert(t, e.d, trailtest.Event{At: time.Now(), Action: "dashboard.delete"}, trailtest.Event{At: time.Now(), Action: "dashboard.update", TargetName: "Checkout"})
	f := s.expect("audit")
	if f.data["id"] != ids[1] || f.data["action"] != "dashboard.update" || f.id == "" {
		t.Errorf("audit frame = %+v", f)
	}

	resumed := open(t, srv, "root", "/api/v1/audit/stream?q=action%3Adashboard.%2A", "Last-Event-ID", ready.id)
	if f := resumed.expect("ready"); f.id != ready.id {
		t.Errorf("resumed ready id = %s, want %s", f.id, ready.id)
	}
	if got := []string{resumed.expect("audit").data["id"].(string), resumed.expect("audit").data["id"].(string)}; got[0] != ids[0] || got[1] != ids[1] {
		t.Errorf("resumed = %v, want %v", got, ids)
	}

	for _, tc := range []struct {
		query, lastID string
		code          int
		want          string
	}{{"?q=" + strings.Repeat("(", 3), "", http.StatusUnprocessableEntity, "query_invalid"}, {"", "nope", http.StatusBadRequest, "invalid_request"}} {
		r := open(t, srv, "root", "/api/v1/audit/stream"+tc.query, "Last-Event-ID", tc.lastID)
		if r.resp.StatusCode != tc.code || r.body["code"] != tc.want {
			t.Errorf("%s %s = %d %v", tc.query, tc.lastID, r.resp.StatusCode, r.body)
		}
	}
}

type failingTrail struct{}

func (failingTrail) Follow(context.Context, string, string) (*trail.Follow, error) {
	return nil, errors.New("audit_events: trail detail")
}

func (e *env) audit(configure func(*AuditHandler)) *httptest.Server {
	h := NewAuditHandler(e.broker, trail.NewReader(e.d.DB, e.logger), e.people, e.logger)
	configure(h)
	return e.serve(h)
}

func TestTheAuditStreamEndsWhenTheCallerIsNoLongerAnAdmin(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	root := e.user("root", auth.RoleAdmin)
	e.people.set("other", root)
	pinged := e.audit(func(h *AuditHandler) {
		h.slots = newSlots(1, 1)
		h.pingInterval = 5 * time.Millisecond
	})

	s := open(t, pinged, "root", "/api/v1/audit/stream")
	s.expect("ready")
	if r := open(t, pinged, "other", "/api/v1/audit/stream"); r.resp.StatusCode != http.StatusTooManyRequests || r.body["code"] != "too_many_streams" ||
		!strings.Contains(r.body["error"].(string), "a caller may hold 5 and the server 20") {
		t.Errorf("second stream = %d %v", r.resp.StatusCode, r.body)
	}
	demoted := root
	demoted.Role = auth.RoleEditor
	e.people.set("root", demoted)
	if f := s.expect("forbidden"); f.data["code"] != "forbidden_role" {
		t.Errorf("demoted = %v", f.data)
	}
	s.ends()

	e.people.set("root", root)
	s = open(t, e.audit(func(h *AuditHandler) { h.pingInterval = 5 * time.Millisecond }), "root", "/api/v1/audit/stream")
	s.expect("ready")
	e.people.fail(errors.New("session store down"))
	if f := s.expect("closed"); f.data["reason"] != "check_failed" {
		t.Errorf("failing checks = %v", f.data)
	}
	e.twoFailedChecks("re-check audit stream credentials")
	e.people.fail(nil)

	s = open(t, e.audit(func(h *AuditHandler) { h.lifetime = 5 * time.Millisecond }), "root", "/api/v1/audit/stream")
	s.expect("ready")
	if f := s.expect("closed"); f.data["reason"] != "lifetime" {
		t.Errorf("lifetime = %v", f.data)
	}

	if r := open(t, e.audit(func(h *AuditHandler) { h.trail = failingTrail{} }), "root", "/api/v1/audit/stream"); r.resp.StatusCode != http.StatusInternalServerError || r.body["code"] != "internal" {
		t.Errorf("failing trail = %d %v", r.resp.StatusCode, r.body)
	}
	e.logs.AssertSafeFailure(t, e.logs.Find(t, "open audit stream"), "audit_stream_failed", "trail detail")

	plain := e.audit(func(*AuditHandler) {})
	s = open(t, plain, "root", "/api/v1/audit/stream")
	s.expect("ready")
	e.broker.Close()
	if f := s.expect("closed"); f.data["reason"] != "stopping" {
		t.Errorf("stopping = %v", f.data)
	}
	if r := open(t, plain, "other", "/api/v1/audit/stream"); r.resp.StatusCode != http.StatusServiceUnavailable || r.body["code"] != "shutting_down" {
		t.Errorf("after close = %d %v", r.resp.StatusCode, r.body)
	}
}
