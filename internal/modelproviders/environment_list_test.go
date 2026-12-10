package modelproviders

import (
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/llm/listing"
	"github.com/slashobserve/slashobserve/internal/workspace"
	"github.com/slashobserve/slashobserve/internal/workspacesettings"
)

func TestAWorkspaceWithoutAStoredEnvironmentListReadsAnEmptyOne(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	got, err := loadEnvironmentList(e.ctx(), e.d.Queries())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Models) != 0 || got.ListedAt != nil || got.Failure != "" || len(got.Hidden) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestAStoredEnvironmentListComesBackWholeAndIsReplacedInPlace(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	listedAt := time.Date(2026, 3, 5, 10, 30, 0, 0, time.UTC)
	want := storedEnvironmentList{Models: []listing.Model{{ID: "m1", Label: "M1"}}, ListedAt: &listedAt, Failure: "timeout", Hidden: []string{"m2"}}
	err := e.d.InTx(e.ctx(), func(q *dbsqlc.Queries) error {
		if err := lockEnvironmentList(e.ctx(), q); err != nil {
			return err
		}
		return saveEnvironmentList(e.ctx(), q, want)
	})
	if err != nil {
		t.Fatal(err)
	}
	again := want
	again.Hidden = []string{"m3"}
	if err := saveEnvironmentList(e.ctx(), e.d.Queries(), again); err != nil {
		t.Fatal(err)
	}
	got, err := loadEnvironmentList(e.ctx(), e.d.Queries())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Models) != 1 || got.Models[0].ID != "m1" || !got.ListedAt.Equal(listedAt) || got.Failure != "timeout" || len(got.Hidden) != 1 || got.Hidden[0] != "m3" {
		t.Errorf("got %+v", got)
	}
	if n := e.oneID(`SELECT count(*)::text FROM workspace_settings WHERE key = $1 AND source = 'workspace'`, workspacesettings.EnvironmentModelListKey); n != "1" {
		t.Errorf("%s rows under the key, want the one", n)
	}
}

func TestTheEnvironmentListOfOneWorkspaceIsNotReadInAnother(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	if err := saveEnvironmentList(e.ctx(), e.d.Queries(), storedEnvironmentList{Failure: "refused"}); err != nil {
		t.Fatal(err)
	}
	other := workspace.With(t.Context(), workspace.Workspace{ID: dbtest.SeedWorkspace(t, e.d)})
	got, err := loadEnvironmentList(other, e.d.Queries())
	if err != nil {
		t.Fatal(err)
	}
	if got.Failure != "" {
		t.Errorf("read %+v", got)
	}
}

func TestAStoredValueThatIsNotAListIsAnError(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.d.Exec(t, `INSERT INTO workspace_settings (workspace_id, key, value) VALUES ($1, $2, 'not json')`, workspace.DefaultID, workspacesettings.EnvironmentModelListKey)
	if _, err := loadEnvironmentList(e.ctx(), e.d.Queries()); err == nil {
		t.Error("a corrupt value was read as a list")
	}
}
