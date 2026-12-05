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

const (
	notConverted    = " needs a workspace_id column, row-level security and only policies comparing workspace_id with current_setting('slashobserve.workspace_id'), or a place on a list"
	viewNotIsolated = " reads a table in a workspace, so it needs security_invoker or a workspace_id filter on every such table it reads"
	ownerRights     = " is SECURITY DEFINER, so it runs with its owner's rights and bypasses row-level security wherever it is called"
)

func TestATableOnlyPartlyInAWorkspaceFailsTheIsolationCheck(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	inWorkspace := func(table, policy string) {
		d.Exec(t, `CREATE TABLE `+table+` (id int, workspace_id uuid)`)
		d.Exec(t, `ALTER TABLE `+table+` ENABLE ROW LEVEL SECURITY`)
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
	inWorkspace("forced_probe", scoped)
	d.Exec(t, `ALTER TABLE forced_probe FORCE ROW LEVEL SECURITY`)
	d.Exec(t, `CREATE TABLE disabled_probe (id int, workspace_id uuid)`)
	d.Exec(t, `CREATE POLICY disabled_probe_workspace ON disabled_probe `+scoped)
	d.Exec(t, `CREATE TABLE unlisted_probe (id int)`)
	d.Exec(t, `CREATE TABLE decoy_migrations (id int)`)
	d.Exec(t, `CREATE TABLE audit_events_probe PARTITION OF audit_events FOR VALUES FROM ('2001-01-01') TO ('2001-01-02')`)
	d.Exec(t, `ALTER TABLE teams ADD COLUMN workspace_id uuid`)
	d.Exec(t, `ALTER TABLE teams ENABLE ROW LEVEL SECURITY`)
	d.Exec(t, `CREATE POLICY teams_workspace ON teams `+scoped)
	d.Exec(t, `DROP TABLE instance`)
	d.Exec(t, `CREATE VIEW owner_rights_probe AS SELECT c.id FROM converted_probe c JOIN unlisted_probe u ON u.id = c.id`)
	d.Exec(t, `CREATE VIEW invoker_probe WITH (security_invoker = true) AS SELECT c.id FROM converted_probe c`)
	d.Exec(t, `CREATE VIEW filtered_probe AS SELECT c.id FROM converted_probe c
		JOIN unlisted_probe u ON u.id = c.id
		WHERE c.workspace_id = current_setting('slashobserve.workspace_id')::uuid AND EXISTS (
			SELECT 1 FROM converted_probe WHERE converted_probe.workspace_id = current_setting('slashobserve.workspace_id')::uuid)`)
	d.Exec(t, `CREATE VIEW half_filtered_probe AS SELECT c.id FROM converted_probe c
		WHERE c.workspace_id = current_setting('slashobserve.workspace_id')::uuid AND EXISTS (SELECT 1 FROM converted_probe o WHERE o.id = c.id)`)
	d.Exec(t, `CREATE VIEW unconverted_probe AS SELECT u.id FROM unlisted_probe u`)
	const filter = `workspace_id = current_setting('slashobserve.workspace_id')::uuid`
	d.Exec(t, `CREATE VIEW alias_suffix_probe AS SELECT src.id FROM converted_probe src JOIN converted_probe rc ON rc.id = src.id WHERE src.`+filter)
	d.Exec(t, `CREATE VIEW or_probe AS SELECT c.id FROM converted_probe c WHERE c.`+filter+` OR c.id = 1`)
	d.Exec(t, `CREATE VIEW nested_or_probe AS SELECT c.id FROM converted_probe c WHERE c.id > 0 AND (c.`+filter+` OR c.id = 1)`)
	d.Exec(t, `CREATE VIEW not_probe AS SELECT c.id FROM converted_probe c WHERE NOT (c.`+filter+`)`)
	d.Exec(t, `CREATE VIEW left_join_probe AS SELECT u.id FROM unlisted_probe u LEFT JOIN converted_probe c ON c.id = u.id AND c.`+filter)
	d.Exec(t, `CREATE VIEW right_join_probe AS SELECT u.id FROM unlisted_probe u RIGHT JOIN converted_probe c ON c.id = u.id AND c.`+filter)
	d.Exec(t, `CREATE VIEW sampled_probe AS SELECT id FROM converted_probe TABLESAMPLE system (100) WHERE converted_probe.`+filter)
	d.Exec(t, `CREATE VIEW union_probe AS SELECT c.id FROM converted_probe c WHERE c.`+filter+` UNION SELECT o.id FROM converted_probe o`)
	d.Exec(t, `CREATE VIEW outer_over_invoker_probe AS SELECT id FROM invoker_probe`)
	d.Exec(t, `CREATE FUNCTION definer_probe() RETURNS int LANGUAGE sql SECURITY DEFINER AS 'SELECT 1'`)
	want := []string{
		"instance is listed but no such table exists",
		"decoy_migrations" + notConverted,
		"disabled_probe" + notConverted,
		"missing_ok_probe" + notConverted,
		"second_policy_probe" + notConverted,
		"teams is in a workspace; take it off its list",
		"unlisted_probe" + notConverted,
		"weak_check_probe" + notConverted,
		"weak_probe" + notConverted,
		"widened_probe" + notConverted,
		"alias_suffix_probe" + viewNotIsolated,
		"half_filtered_probe" + viewNotIsolated,
		"nested_or_probe" + viewNotIsolated,
		"not_probe" + viewNotIsolated,
		"or_probe" + viewNotIsolated,
		"owner_rights_probe" + viewNotIsolated,
		"right_join_probe" + viewNotIsolated,
		"union_probe" + viewNotIsolated,
		"definer_probe()" + ownerRights,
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
