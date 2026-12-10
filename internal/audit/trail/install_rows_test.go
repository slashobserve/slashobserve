package trail

import (
	"slices"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/audit/filter"
	"github.com/slashobserve/slashobserve/internal/audit/trail/trailtest"
)

func (e *env) insertInstallRow(at time.Time, target string) {
	e.t.Helper()
	e.d.Exec(e.t, `INSERT INTO audit_events (workspace_id, scope, id, occurred_at, category, action, outcome, actor_kind, initiator, origin, target_name, server_id, server_version)
		VALUES (NULL, 'install', $1, $2, 'auth', 'login.refused', 'denied', 'anonymous', 'person', 'api', $3, 'test', 'test')`, trailtest.IDAt(at), at, target)
}

func TestAnInstallAuditRowIsInvisibleToAWorkspaceAdminAndStillExported(t *testing.T) {
	e := newEnv(t)
	e.insert(trailtest.Event{At: e.ago(3 * time.Minute), TargetName: "in-workspace"})
	e.insertInstallRow(e.ago(2*time.Minute), "install-only")
	e.insert(trailtest.Event{At: e.ago(time.Minute), TargetName: "in-workspace-2"})

	window := filter.Window{From: e.ago(time.Hour), To: e.now}
	seen, err := e.reader.Rows(t.Context(), filter.Query{}, window, filter.Page{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if got := targets(seen); !slices.Equal(got, []string{"in-workspace-2", "in-workspace"}) {
		t.Errorf("a workspace Admin reads %v, want only the workspace's own rows", got)
	}
	if n, err := e.reader.Count(t.Context(), filter.Query{}, window, 0); err != nil || n != 2 {
		t.Errorf("a workspace Admin counts %d rows, %v, want 2", n, err)
	}

	exported, err := e.reader.Since(t.Context(), filter.Position{}, 10)
	if err != nil || len(exported) != 3 {
		t.Fatalf("since = %d rows, %v, want all 3 including the install row", len(exported), err)
	}
	if got := exported[1].Event.WorkspaceID; got != "" || str(exported[1].Event.TargetName) != "install-only" {
		t.Errorf("the install row reads workspace %q and target %q, want no workspace", got, str(exported[1].Event.TargetName))
	}
	if exported[0].Event.WorkspaceID == "" {
		t.Error("a workspace row lost its workspace")
	}
}
