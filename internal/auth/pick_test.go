package auth

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func servedSet(ws ...workspace.Workspace) *workspace.Served {
	s := workspace.NewServed()
	for _, w := range ws {
		s.Serve(w, "")
	}
	s.Order(ws)
	return s
}

func TestAPersonsHomeIsTheFirstWorkspaceTheyBelongToOrTheirOldestActiveServedOne(t *testing.T) {
	t.Parallel()
	first, b, c, retired := workspace.Default(), workspace.Workspace{ID: uuid.New()}, workspace.Workspace{ID: uuid.New()}, workspace.Workspace{ID: uuid.New()}
	s := &Service{cfg: Config{Multi: true, Served: servedSet(first, b, c)}}
	member := func(w workspace.Workspace, slug, state string) dbsqlc.ListPersonWorkspacesRow {
		return dbsqlc.ListPersonWorkspacesRow{ID: pgtype.UUID{Bytes: w.ID, Valid: true}, Slug: slug, State: state}
	}
	all := []dbsqlc.ListPersonWorkspacesRow{member(c, "c", "active"), member(first, "default", "active"), member(b, "b", "suspended"), member(retired, "retired", "active")}
	for _, tc := range []struct {
		name   string
		joined []dbsqlc.ListPersonWorkspacesRow
		last   string
		want   string
	}{
		{"no membership", nil, "", ""},
		{"no membership with a last workspace", nil, "c", ""},
		{"first among others", []dbsqlc.ListPersonWorkspacesRow{member(c, "c", "active"), member(first, "default", "active"), member(b, "b", "active")}, "", "default"},
		{"oldest served", []dbsqlc.ListPersonWorkspacesRow{member(retired, "retired", "active"), member(c, "c", "active"), member(b, "b", "active")}, "", "c"},
		{"suspended skipped", []dbsqlc.ListPersonWorkspacesRow{member(first, "default", "suspended"), member(b, "b", "active")}, "", "b"},
		{"only retired or suspended", []dbsqlc.ListPersonWorkspacesRow{member(retired, "retired", "active"), member(c, "c", "suspended")}, "", ""},
		{"last workspace before the first", all, "c", "c"},
		{"last workspace suspended", all, "b", "default"},
		{"last workspace not served", all, "retired", "default"},
		{"last workspace not joined", all, "elsewhere", "default"},
	} {
		got, found := s.homeOf(tc.joined, tc.last)
		if got != tc.want || found != (tc.want != "") {
			t.Errorf("%s: %q %v, want %q", tc.name, got, found, tc.want)
		}
	}
}

func TestAKeyLookupTriesTheFirstWorkspaceThenTheOldestUpToTheLimit(t *testing.T) {
	t.Parallel()
	var created []workspace.Workspace
	for range MaxKeyWalk + 5 {
		created = append(created, workspace.Workspace{ID: uuid.New()})
	}
	s := &Service{cfg: Config{Multi: true, Served: servedSet(append(created, workspace.Default())...)}}
	walk := s.keyWalk()
	if want := append([]workspace.Workspace{workspace.Default()}, created[:MaxKeyWalk-1]...); !slices.Equal(walk, want) {
		t.Errorf("walk of %d, want the first workspace and then the %d oldest in creation order", len(walk), MaxKeyWalk-1)
	}
}

func TestAnythingButAKeyRunsNowhereWithoutALookup(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	s := &Service{cfg: Config{Multi: true, Served: servedSet(workspace.Default())}}
	for _, header := range []string{"", "Bearer sot_anything", "Basic abc", "Bearer sok_short"} {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		if header != "" {
			c.Request.Header.Set("Authorization", header)
		}
		if got := s.KeyWorkspace(c); got != workspace.Nowhere() {
			t.Errorf("%q ran in %v", header, got.ID)
		}
	}
}
