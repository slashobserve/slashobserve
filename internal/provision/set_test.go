package provision_test

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/provision"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func twoWorkspaceSet(t *testing.T, e *env, root string) (*provision.Set, context.Context, context.Context, workspace.Workspace) {
	t.Helper()
	other := workspace.Workspace{ID: uuid.New()}
	e.db.Exec(t, `INSERT INTO workspaces (id, slug, name) VALUES ($1, 'acme', 'Acme')`, other.ID)
	e.db.Exec(t, `INSERT INTO folders (workspace_id, title, general) VALUES ($1, 'General', true)`, other.ID)
	set := provision.NewSet(e.logger, e.dash, folders.NewAccess(e.db.DB), e.db.DB, []provision.Target{
		{Workspace: workspace.Default(), Slug: "default", Dir: root},
		{Workspace: other, Slug: "acme", Dir: filepath.Join(root, "acme")},
	})
	system := datasource.Access{System: true}
	first := datasource.WithAccess(workspace.With(t.Context(), workspace.Default()), system)
	second := datasource.WithAccess(workspace.With(t.Context(), other), system)
	return set, first, second, other
}

func paths(ctx context.Context, t *testing.T, set *provision.Set) []string {
	t.Helper()
	report, err := set.Report(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range report.Dashboards {
		out = append(out, d.Path)
	}
	slices.Sort(out)
	return out
}

func TestEachWorkspaceFolderProvisionsIntoItsOwnWorkspaceAndTheFirstSkipsThem(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	root := e.dir
	e.write(t, "home.json", board("Home", "up"))
	e.write(t, "Team A/latency.json", board("Latency", "up"))
	e.write(t, "acme/datasources.yaml", "datasources: []\n")
	e.write(t, "acme/orders.json", board("Orders", "up"))
	e.write(t, "acme/Billing/invoices.json", board("Invoices", "up"))
	set, first, second, other := twoWorkspaceSet(t, e, root)

	if err := set.Run(first); err != nil {
		t.Fatal(err)
	}
	if err := set.Run(second); err != nil {
		t.Fatal(err)
	}
	if got, want := paths(first, t, set), []string{"Team A/latency.json", "home.json"}; !reflect.DeepEqual(got, want) {
		t.Errorf("first workspace provisioned %v, want %v", got, want)
	}
	if got, want := paths(second, t, set), []string{"Billing/invoices.json", "orders.json"}; !reflect.DeepEqual(got, want) {
		t.Errorf("second workspace provisioned %v, want %v", got, want)
	}
	report, _ := set.Report(second)
	if report.Dir != filepath.Join(root, "acme") {
		t.Errorf("the second workspace reads %q", report.Dir)
	}
	var titles int
	err := e.db.SQLDB(t).QueryRowContext(t.Context(), `SELECT count(*) FROM provisioned_dashboards WHERE workspace_id = $1`, other.ID).Scan(&titles)
	if err != nil || titles != 2 {
		t.Errorf("rows of the second workspace = %d, %v", titles, err)
	}
	if report, _ := set.Report(first); report.Dir != root {
		t.Errorf("the first workspace reads %q", report.Dir)
	}
}

func TestAFolderNamedForAWorkspaceThatIsNotServedStaysAFolderOfTheFirst(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.write(t, "acme/orders.json", board("Orders", "up"))
	e.write(t, "default/own.json", board("Own", "up"))
	set := provision.NewSet(e.logger, e.dash, folders.NewAccess(e.db.DB), e.db.DB, []provision.Target{{Workspace: workspace.Default(), Slug: "default", Dir: e.dir}})
	first := datasource.WithAccess(workspace.With(t.Context(), workspace.Default()), datasource.Access{System: true})
	if err := set.Run(first); err != nil {
		t.Fatal(err)
	}
	if got, want := paths(first, t, set), []string{"acme/orders.json", "default/own.json"}; !reflect.DeepEqual(got, want) {
		t.Errorf("provisioned %v, want %v", got, want)
	}
}

func TestASetIsOffWithoutADirectoryOrForAnUnknownWorkspace(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	other := workspace.Workspace{ID: uuid.New()}
	off := provision.NewSet(e.logger, e.dash, folders.NewAccess(e.db.DB), e.db.DB, []provision.Target{{Workspace: workspace.Default(), Slug: "default"}, {Workspace: other, Slug: "acme"}})
	for _, w := range []workspace.Workspace{workspace.Default(), other} {
		if err := off.Run(workspace.With(t.Context(), w)); !errors.Is(err, provision.ErrOff) {
			t.Errorf("run without a directory = %v", err)
		}
	}
	if err := off.Run(workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})); !errors.Is(err, provision.ErrOff) {
		t.Errorf("run for a workspace not served = %v", err)
	}
}
