package signals

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/datasource"
)

func TestAsOfTakesAPastTimeFromAnAdminOnly(t *testing.T) {
	now := readTo.Add(3 * time.Hour)
	admin := auth.Principal{Kind: auth.KindUser, ID: "a", Role: auth.RoleAdmin}
	at, err := AsOf("2026-12-03T21:19:42Z", admin, now)
	if err != nil || !at.Equal(readTo) {
		t.Errorf("RFC 3339 = %v, %v", at, err)
	}
	if at, err := AsOf(strconv.FormatInt(readTo.Add(30*time.Second).UnixMilli(), 10), admin, now); err != nil || !at.Equal(readTo) {
		t.Errorf("epoch ms = %v, %v", at, err)
	}
	for _, raw := range []string{"now-1h", "yesterday", now.Add(time.Hour).Format(time.RFC3339)} {
		if _, err := AsOf(raw, admin, now); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", raw, err)
		}
	}
	if _, err := AsOf("2026-12-03T21:19:00Z", auth.Principal{Kind: auth.KindUser, ID: "e", Role: auth.RoleEditor}, now); !errors.Is(err, errAsOfRole) {
		t.Errorf("an Editor: err = %v", err)
	}
}

func serveAs(t *testing.T, s *Service, role auth.Role, target string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	group := engine.Group("/api/v1", func(c *gin.Context) {
		ctx := auth.WithPrincipal(c.Request.Context(), auth.Principal{Kind: auth.KindUser, ID: "u1", Role: role})
		c.Request = c.Request.WithContext(datasource.WithAccess(ctx, datasource.Access{}))
	})
	NewHandler(s, nil).Register(auth.NewRoutes(group))
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	return rec
}

func TestTheSignalRoutesReplayAsOfATimeForAnAdmin(t *testing.T) {
	prom := shopPrometheus()
	runner := &fakeRunner{services: map[string][]string{"prom/metrics": {"checkout"}}}
	s := New(Deps{Datasources: fakeSources{{UID: "prom", Datasource: prom}}, Runner: runner, Now: func() time.Time { return readTo.Add(48 * time.Hour) }})
	asOf := "as_of=" + readTo.Add(20*time.Second).Format(time.RFC3339)

	rec := serveAs(t, s, auth.RoleAdmin, "/api/v1/signals/changed?"+asOf)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	var changed struct {
		Read []struct{ From, To string } `json:"read"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &changed); err != nil {
		t.Fatal(err)
	}
	if len(changed.Read) != 1 || changed.Read[0].To != "2026-12-03T21:19:00Z" || changed.Read[0].From != "2026-12-03T20:19:00Z" {
		t.Errorf("read = %+v", changed.Read)
	}
	asked := prom.queries.Load()
	if rec := serveAs(t, s, auth.RoleAdmin, "/api/v1/signals/changed?as_of="+strconv.FormatInt(readTo.UnixMilli(), 10)); rec.Code != http.StatusOK || prom.queries.Load() != asked {
		t.Errorf("the same minute read again: %d, %d -> %d", rec.Code, asked, prom.queries.Load())
	}
	if rec := serveAs(t, s, auth.RoleAdmin, "/api/v1/signals/changed"); rec.Code != http.StatusOK || prom.queries.Load() == asked {
		t.Errorf("the live read shared the replay's reading: %d", rec.Code)
	}

	if rec := serveAs(t, s, auth.RoleAdmin, "/api/v1/signals/suggestions?"+asOf); rec.Code != http.StatusOK {
		t.Errorf("suggestions: status %d %s", rec.Code, rec.Body)
	}
	if rec := serveAs(t, s, auth.RoleAdmin, "/api/v1/signals/services?"+asOf); rec.Code != http.StatusOK {
		t.Errorf("services: status %d %s", rec.Code, rec.Body)
	}

	for _, path := range []string{"services", "changed", "suggestions"} {
		rec := serveAs(t, s, auth.RoleEditor, "/api/v1/signals/"+path+"?"+asOf)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s by an Editor: status %d", path, rec.Code)
			continue
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["code"] != "forbidden_role" || body["needed_role"] != "admin" {
			t.Errorf("%s by an Editor: body %s", path, rec.Body)
		}
		if rec := serveAs(t, s, auth.RoleAdmin, "/api/v1/signals/"+path+"?as_of=now-1h"); rec.Code != http.StatusBadRequest {
			t.Errorf("%s with a relative as_of: status %d", path, rec.Code)
		}
	}
}
