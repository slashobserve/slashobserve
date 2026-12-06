package auth

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/workspace"
)

func servedSet(ws ...workspace.Workspace) *workspace.Served {
	s := workspace.NewServed()
	for _, w := range ws {
		s.Serve(w, "")
	}
	return s
}

func TestASessionLandsInTheFirstWorkspaceItBelongsToOrTheOldestServedOne(t *testing.T) {
	t.Parallel()
	first, b, c, retired := workspace.Default(), workspace.Workspace{ID: uuid.New()}, workspace.Workspace{ID: uuid.New()}, workspace.Workspace{ID: uuid.New()}
	s := &Service{cfg: Config{Multi: true, Served: servedSet(first, b, c)}}
	id := func(w workspace.Workspace) pgtype.UUID { return pgtype.UUID{Bytes: w.ID, Valid: true} }
	for _, tc := range []struct {
		name   string
		joined []pgtype.UUID
		want   workspace.Workspace
	}{
		{"no membership", nil, first},
		{"first among others", []pgtype.UUID{id(c), id(first), id(b)}, first},
		{"oldest served", []pgtype.UUID{id(retired), id(c), id(b)}, c},
		{"only retired", []pgtype.UUID{id(retired)}, first},
	} {
		if got := s.homeOf(tc.joined); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got.ID, tc.want.ID)
		}
	}
}

func TestAKeyLookupTriesTheFirstWorkspaceThenAtMostTheLimit(t *testing.T) {
	t.Parallel()
	ws := []workspace.Workspace{workspace.Default()}
	for range MaxKeyWalk + 5 {
		ws = append(ws, workspace.Workspace{ID: uuid.New()})
	}
	s := &Service{cfg: Config{Multi: true, Served: servedSet(ws...)}}
	walk := s.keyWalk()
	if len(walk) != MaxKeyWalk || walk[0] != workspace.Default() || slices.Contains(walk[1:], workspace.Default()) {
		t.Errorf("walk of %d starting %v, want %d starting with the first workspace once", len(walk), walk[0].ID, MaxKeyWalk)
	}
}

func TestTheServerPicksTheWorkspaceOnlyInMultiMode(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	s := &Service{cfg: Config{Served: servedSet(workspace.Default(), workspace.Workspace{ID: uuid.New()})}}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, "/", strings.NewReader(""))
	c.Request.Header.Set("Authorization", "Bearer sok_anything")
	if got := s.Pick(c); got != workspace.Default() {
		t.Errorf("single mode picked %v", got.ID)
	}
}
