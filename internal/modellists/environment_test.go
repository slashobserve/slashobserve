package modellists

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/llm/listing"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

func inWorkspace(t *testing.T) (*dbtest.Database, context.Context) {
	t.Helper()
	return dbtest.New(t), workspace.With(t.Context(), workspace.Default())
}

func TestAWorkspaceWithoutAStoredListReadsAnEmptyOne(t *testing.T) {
	d, ctx := inWorkspace(t)
	got, err := LoadEnvironment(ctx, d.Queries())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Models) != 0 || got.ListedAt != nil || got.Failure != "" || len(got.Hidden) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestAStoredListComesBackWhole(t *testing.T) {
	d, ctx := inWorkspace(t)
	listedAt := time.Date(2026, 3, 5, 10, 30, 0, 0, time.UTC)
	want := Environment{Models: []listing.Model{{ID: "m1", Label: "M1"}}, ListedAt: &listedAt, Failure: "timeout", Hidden: []string{"m2"}}
	err := d.InTx(ctx, func(q *dbsqlc.Queries) error {
		if err := LockEnvironment(ctx, q); err != nil {
			return err
		}
		return SaveEnvironment(ctx, q, want)
	})
	if err != nil {
		t.Fatal(err)
	}
	again := want
	again.Hidden = []string{"m3"}
	if err := SaveEnvironment(ctx, d.Queries(), again); err != nil {
		t.Fatal(err)
	}
	got, err := LoadEnvironment(ctx, d.Queries())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Models) != 1 || got.Models[0].ID != "m1" || !got.ListedAt.Equal(listedAt) || got.Failure != "timeout" || len(got.Hidden) != 1 || got.Hidden[0] != "m3" {
		t.Errorf("got %+v", got)
	}
	var n int
	if err := d.SQLDB(t).QueryRowContext(t.Context(), `SELECT count(*) FROM workspace_settings WHERE key = $1 AND source = 'workspace'`, config.KeyModelListEnvironment).Scan(&n); err != nil || n != 1 {
		t.Errorf("%d rows under the key, want the one (%v)", n, err)
	}
}

func TestAListOfOneWorkspaceIsNotReadInAnother(t *testing.T) {
	d, ctx := inWorkspace(t)
	other := dbtest.SeedWorkspace(t, d)
	if err := SaveEnvironment(ctx, d.Queries(), Environment{Failure: "refused"}); err != nil {
		t.Fatal(err)
	}
	got, err := LoadEnvironment(workspace.With(t.Context(), workspace.Workspace{ID: other}), d.Queries())
	if err != nil {
		t.Fatal(err)
	}
	if got.Failure != "" {
		t.Errorf("read %+v", got)
	}
}

func TestAStoredValueThatIsNotAListIsAnError(t *testing.T) {
	d, ctx := inWorkspace(t)
	d.Exec(t, `INSERT INTO workspace_settings (workspace_id, key, value) VALUES ($1, $2, 'not json')`, workspace.DefaultID, config.KeyModelListEnvironment)
	if _, err := LoadEnvironment(ctx, d.Queries()); err == nil {
		t.Error("a corrupt value was read as a list")
	}
}
