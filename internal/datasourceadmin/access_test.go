package datasourceadmin_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/datasourceadmin"
)

type accessBody struct {
	ID            string `json:"id"`
	DatasourceUID string `json:"datasource_uid"`
	RequestedBy   struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"requested_by"`
	Reason    string `json:"reason"`
	CreatedAt string `json:"created_at"`
	State     string `json:"state"`
}

func (e *env) adminsOnly(t *testing.T, uid string) {
	t.Helper()
	if rec := e.do(t, admin, http.MethodPost, "/datasources", merge(promBody(uid, "http://10.0.0.1:9090"), map[string]any{"audience": "admins"})); rec.Code != http.StatusCreated {
		t.Fatalf("create = %d %s", rec.Code, rec.Body)
	}
}

func (e *env) ask(t *testing.T, p auth.Principal, uid, reason string) accessBody {
	t.Helper()
	rec := e.do(t, p, http.MethodPost, "/datasources/"+uid+"/access-requests", map[string]string{"reason": reason})
	if rec.Code != http.StatusCreated {
		t.Fatalf("ask = %d %s", rec.Code, rec.Body)
	}
	return decode[accessBody](t, rec)
}

func TestAPersonAsksOnceAndAnAdminDeclines(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.adminsOnly(t, "secret")
	asked := e.ask(t, viewer, "secret", "  need it for the outage  ")
	if asked.DatasourceUID != "secret" || asked.RequestedBy.ID != viewer.ID || asked.RequestedBy.Name != "vi@example.com" || asked.Reason != "need it for the outage" || asked.State != "open" || asked.CreatedAt == "" {
		t.Errorf("asked = %+v", asked)
	}
	again := wantError(t, e.do(t, viewer, http.MethodPost, "/datasources/secret/access-requests", `{}`), http.StatusConflict, datasourceadmin.CodeRequestOpen, "")
	if again["requested_at"] != asked.CreatedAt || !strings.HasPrefix(again["error"].(string), "you already asked Admins for read access to this datasource at ") {
		t.Errorf("again = %v", again)
	}
	e.ask(t, editor, "secret", "")

	rec := e.do(t, admin, http.MethodGet, "/datasources/secret/access-requests", nil)
	list := decode[struct{ Items []accessBody }](t, rec)
	if rec.Code != http.StatusOK || len(list.Items) != 2 {
		t.Fatalf("list = %d %s", rec.Code, rec.Body)
	}

	rec = e.do(t, admin, http.MethodPost, "/datasource-access-requests/"+asked.ID+"/decline", nil)
	if got := decode[accessBody](t, rec); rec.Code != http.StatusOK || got.State != "declined" {
		t.Errorf("decline = %d %+v", rec.Code, got)
	}
	got := wantError(t, e.do(t, admin, http.MethodPost, "/datasource-access-requests/"+asked.ID+"/decline", nil), http.StatusConflict, datasourceadmin.CodeRequestDecided, "this request was already declined")
	if got["state"] != "declined" {
		t.Errorf("decided = %v", got)
	}
	wantError(t, e.do(t, admin, http.MethodPost, "/datasource-access-requests/"+asked.ID+"/grant", nil), http.StatusConflict, datasourceadmin.CodeRequestDecided, "")
	if again := e.ask(t, viewer, "secret", "please"); again.ID == asked.ID {
		t.Error("a declined request blocks a new one")
	}
	list = decode[struct{ Items []accessBody }](t, e.do(t, admin, http.MethodGet, "/datasources/secret/access-requests", nil))
	if len(list.Items) != 2 {
		t.Errorf("open requests = %+v", list.Items)
	}
}

func TestGrantingOpensTheDatasourceToEveryoneAndSettlesEveryRequest(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.adminsOnly(t, "secret")
	first := e.ask(t, viewer, "secret", "")
	second := e.ask(t, editor, "secret", "")
	rec := e.do(t, admin, http.MethodPost, "/datasource-access-requests/"+first.ID+"/grant", nil)
	if got := decode[accessBody](t, rec); rec.Code != http.StatusOK || got.State != "granted" || got.ID != first.ID {
		t.Fatalf("grant = %d %s", rec.Code, rec.Body)
	}
	if got := decode[recordBody](t, e.do(t, admin, http.MethodGet, "/datasources/secret/config", nil)); got.Audience != "everyone" {
		t.Errorf("audience = %s", got.Audience)
	}
	wantError(t, e.do(t, admin, http.MethodPost, "/datasource-access-requests/"+second.ID+"/decline", nil), http.StatusConflict, datasourceadmin.CodeRequestDecided, "this request was already granted")
	wantError(t, e.do(t, viewer, http.MethodPost, "/datasources/secret/access-requests", `{}`), http.StatusConflict, datasourceadmin.CodeAlreadyReadable, datasourceadmin.ErrAlreadyReadable.Error())
	var kinds []string
	for _, a := range e.activity(t) {
		kinds = append(kinds, strings.Fields(a)[0])
	}
	want := "datasource.created datasource_access.requested datasource_access.requested datasource.audience_changed datasource_access.granted datasource_access.granted"
	if strings.Join(kinds, " ") != want {
		t.Errorf("activity = %q", kinds)
	}
}

func TestOpeningTheAudienceGrantsOpenRequests(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.adminsOnly(t, "secret")
	asked := e.ask(t, viewer, "secret", "")
	if rec := e.do(t, admin, http.MethodPatch, "/datasources/secret", `{"audience":"everyone"}`); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	wantError(t, e.do(t, admin, http.MethodPost, "/datasource-access-requests/"+asked.ID+"/grant", nil), http.StatusConflict, datasourceadmin.CodeRequestDecided, "this request was already granted")
}

func TestGrantingARequestOnAnOpenDatasourceSettlesIt(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.adminsOnly(t, "secret")
	asked := e.ask(t, viewer, "secret", "")
	e.db.Exec(t, `UPDATE datasources SET audience = 'everyone' WHERE uid = 'secret'`)
	rec := e.do(t, admin, http.MethodPost, "/datasource-access-requests/"+asked.ID+"/grant", nil)
	if got := decode[accessBody](t, rec); rec.Code != http.StatusOK || got.State != "granted" {
		t.Errorf("grant = %d %s", rec.Code, rec.Body)
	}
}

func TestOnlyASignedInPersonAsksForOrDecidesAccess(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.adminsOnly(t, "secret")
	asked := e.ask(t, viewer, "secret", "")
	for _, target := range []string{"/datasources/secret/access-requests", "/datasource-access-requests/" + asked.ID + "/grant", "/datasource-access-requests/" + asked.ID + "/decline"} {
		wantError(t, e.do(t, robot, http.MethodPost, target, `{}`), http.StatusForbidden, "forbidden", "")
	}
	wantError(t, e.do(t, robot, http.MethodGet, "/datasources/secret/access-requests", nil), http.StatusForbidden, "forbidden", "")
	wantError(t, e.do(t, viewer, http.MethodPost, "/datasource-access-requests/"+asked.ID+"/grant", nil), http.StatusForbidden, "forbidden_role", "")

	ctx := admins(t.Context())
	id := pgtype.UUID{Valid: true}
	for name, call := range map[string]func() error{
		"request": func() error { _, err := e.svc.RequestAccess(ctx, robot, "secret", ""); return err },
		"list":    func() error { _, err := e.svc.AccessRequests(ctx, robot, "secret"); return err },
		"grant":   func() error { _, err := e.svc.GrantAccess(ctx, robot, id); return err },
		"decline": func() error { _, err := e.svc.DeclineAccess(ctx, robot, id); return err },
		"bad id": func() error {
			_, err := e.svc.RequestAccess(ctx, auth.Principal{Kind: auth.KindUser, ID: "x", Role: auth.RoleViewer}, "secret", "")
			return err
		},
	} {
		if err := call(); !errors.Is(err, datasourceadmin.ErrNotAPerson) {
			t.Errorf("%s = %v", name, err)
		}
	}
}

func TestAnAccessRequestIsChecked(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.adminsOnly(t, "secret")
	if rec := e.do(t, admin, http.MethodPost, "/datasources", promBody("open", "http://10.0.0.1:9090")); rec.Code != http.StatusCreated {
		t.Fatal(rec.Body)
	}
	msg := datasourceadmin.ErrInvalidReason.Error()
	wantError(t, e.do(t, viewer, http.MethodPost, "/datasources/secret/access-requests", `{"reason":"two\nlines"}`), http.StatusBadRequest, datasourceadmin.CodeInvalidReason, msg)
	wantError(t, e.do(t, viewer, http.MethodPost, "/datasources/secret/access-requests", map[string]string{"reason": strings.Repeat("é", 201)}), http.StatusBadRequest, datasourceadmin.CodeInvalidReason, msg)
	wantError(t, e.do(t, viewer, http.MethodPost, "/datasources/secret/access-requests", `{"why":"x"}`), http.StatusBadRequest, "invalid_request", "")
	wantError(t, e.do(t, viewer, http.MethodPost, "/datasources/open/access-requests", `{}`), http.StatusConflict, datasourceadmin.CodeAlreadyReadable, "")
	wantError(t, e.do(t, admin, http.MethodPost, "/datasources/secret/access-requests", `{}`), http.StatusConflict, datasourceadmin.CodeAlreadyReadable, "")
	wantError(t, e.do(t, viewer, http.MethodPost, "/datasources/nope/access-requests", `{}`), http.StatusNotFound, "not_found", "")
	wantError(t, e.do(t, admin, http.MethodGet, "/datasources/nope/access-requests", nil), http.StatusNotFound, "not_found", "")
	wantError(t, e.do(t, admin, http.MethodPost, "/datasource-access-requests/nope/grant", nil), http.StatusBadRequest, "invalid_request", "")
	wantError(t, e.do(t, admin, http.MethodPost, "/datasource-access-requests/0190a0a0-0000-7000-8000-0000000000ff/grant", nil), http.StatusNotFound, "not_found", "")
	wantError(t, e.do(t, admin, http.MethodPost, "/datasource-access-requests/0190a0a0-0000-7000-8000-0000000000ff/decline", nil), http.StatusNotFound, "not_found", "")
	if got := e.activity(t); len(got) != 2 {
		t.Errorf("activity = %q", got)
	}
}

func TestARequestIsARowOfAccessRequestsUntilItsDatasourceGoes(t *testing.T) {
	t.Parallel()
	e := newEnv(t, options{})
	e.adminsOnly(t, "secret")
	stale := e.ask(t, viewer, "secret", "old")
	e.db.Exec(t, `UPDATE access_requests SET created_at = now() - interval '31 days' WHERE id = $1`, stale.ID)
	fresh := e.ask(t, viewer, "secret", "on call")
	declined := e.ask(t, editor, "secret", "")
	if rec := e.do(t, admin, http.MethodPost, "/datasource-access-requests/"+declined.ID+"/decline", nil); rec.Code != http.StatusOK {
		t.Fatalf("decline = %d %s", rec.Code, rec.Body)
	}
	stored := `SELECT string_agg(note || ':' || coalesce(decision, 'open') || ':' || coalesce(decided_by_name, '-'), ',' ORDER BY created_at) FROM access_requests
		WHERE target_kind = 'datasource' AND target_id = (SELECT id FROM datasources WHERE uid = 'secret') AND requester_kind = 'user' AND granters = '{}' AND dashboard_id IS NULL AND observation_id IS NULL`
	var got string
	if err := e.db.SQLDB(t).QueryRowContext(t.Context(), stored).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := "old:expired:-,on call:open:-,:declined:" + admin.Name; got != want {
		t.Errorf("stored = %q, want %q", got, want)
	}
	if n := rawCount(t, e.db, `SELECT count(*)::int FROM datasource_access_requests`); n != 0 {
		t.Errorf("%d requests written to the old table", n)
	}

	if rec := e.do(t, admin, http.MethodDelete, "/datasources/secret", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("delete = %d %s", rec.Code, rec.Body)
	}
	if n := rawCount(t, e.db, `SELECT count(*)::int FROM access_requests WHERE target_kind = 'datasource'`); n != 0 {
		t.Errorf("deleting the datasource left %d of its access requests", n)
	}
	wantError(t, e.do(t, admin, http.MethodPost, "/datasource-access-requests/"+fresh.ID+"/grant", nil), http.StatusNotFound, "not_found", "")
}
