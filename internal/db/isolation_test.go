package db_test

import (
	"log/slog"
	"slices"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func TestEveryTableIsInAWorkspaceOrListed(t *testing.T) {
	t.Parallel()
	for _, problem := range dbtest.IsolationProblems(t, dbtest.New(t)) {
		t.Error(problem)
	}
}

const notConverted = " needs a workspace_id column, forced row-level security and only policies comparing workspace_id with current_setting('slashobserve.workspace_id'), or a place on a list"

func TestATableOnlyPartlyInAWorkspaceFailsTheIsolationCheck(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	inWorkspace := func(table, policy string) {
		d.Exec(t, `CREATE TABLE `+table+` (id int, workspace_id uuid)`)
		d.Exec(t, `ALTER TABLE `+table+` ENABLE ROW LEVEL SECURITY`)
		d.Exec(t, `ALTER TABLE `+table+` FORCE ROW LEVEL SECURITY`)
		d.Exec(t, `CREATE POLICY `+table+`_workspace ON `+table+` `+policy)
	}
	const scoped = `USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid)`
	inWorkspace("converted_probe", scoped)
	inWorkspace("missing_ok_probe", `USING (workspace_id = current_setting('slashobserve.workspace_id', true)::uuid)`)
	inWorkspace("weak_probe", `USING (workspace_id IS NOT NULL)`)
	inWorkspace("widened_probe", `USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid OR true)`)
	inWorkspace("weak_check_probe", `USING (workspace_id = current_setting('slashobserve.workspace_id')::uuid) WITH CHECK (true)`)
	inWorkspace("second_policy_probe", scoped)
	d.Exec(t, `CREATE POLICY second_policy_probe_open ON second_policy_probe FOR SELECT USING (true)`)
	inWorkspace("unforced_probe", scoped)
	d.Exec(t, `ALTER TABLE unforced_probe NO FORCE ROW LEVEL SECURITY`)
	d.Exec(t, `CREATE TABLE unlisted_probe (id int)`)
	d.Exec(t, `CREATE TABLE decoy_migrations (id int)`)
	d.Exec(t, `CREATE TABLE audit_events_probe PARTITION OF audit_events FOR VALUES FROM ('2001-01-01') TO ('2001-01-02')`)
	d.Exec(t, `ALTER TABLE teams ADD COLUMN workspace_id uuid`)
	d.Exec(t, `ALTER TABLE teams ENABLE ROW LEVEL SECURITY`)
	d.Exec(t, `ALTER TABLE teams FORCE ROW LEVEL SECURITY`)
	d.Exec(t, `CREATE POLICY teams_workspace ON teams `+scoped)
	d.Exec(t, `DROP TABLE instance`)
	want := []string{
		"instance is listed but no such table exists",
		"decoy_migrations" + notConverted,
		"second_policy_probe" + notConverted,
		"teams is in a workspace; take it off its list",
		"unforced_probe" + notConverted,
		"unlisted_probe" + notConverted,
		"weak_check_probe" + notConverted,
		"weak_probe" + notConverted,
		"widened_probe" + notConverted,
	}
	if got := dbtest.IsolationProblems(t, d); !slices.Equal(got, want) {
		t.Errorf("problems = %q, want %q", got, want)
	}
}

func TestAnEditionsTablesPassTheIsolationCheckFromTheirOwnLists(t *testing.T) {
	t.Parallel()
	empty := dbtest.NewUnmigrated(t)
	d := openWithSets(t, empty, slog.New(slog.DiscardHandler), db.MigrationSet{Prefix: "ee_", Files: setFiles("CREATE TABLE ee_widgets (id int);")})
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, want := dbtest.IsolationProblems(t, empty), []string{"ee_widgets" + notConverted}; !slices.Equal(got, want) {
		t.Errorf("problems without the edition's lists = %q, want %q", got, want)
	}
	if got := dbtest.IsolationProblems(t, empty, dbtest.Unconverted{NotYetInAWorkspace: []string{"ee_widgets"}}); len(got) != 0 {
		t.Errorf("problems with the edition's lists = %q", got)
	}
	if got, want := dbtest.IsolationProblems(t, empty, dbtest.Unconverted{Shared: []string{"teams"}, NotYetInAWorkspace: []string{"ee_widgets"}}), []string{"teams is on both lists"}; !slices.Equal(got, want) {
		t.Errorf("problems with a table on two lists = %q, want %q", got, want)
	}
}
