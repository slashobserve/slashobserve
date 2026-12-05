package db_test

import (
	"slices"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

var sharedByEveryWorkspace = []string{
	"slashobserve_migrations",
	"workspaces",
}

var notYetInAWorkspace = []string{
	"access_requests",
	"activity",
	"agent_request_builds",
	"agent_requests",
	"agent_workers",
	"annotations",
	"applied_dashboards",
	"audit_events",
	"audit_export_cursor",
	"chat_queued_turns",
	"chats",
	"dashboard_health",
	"dashboard_stars",
	"dashboard_versions",
	"dashboard_view_days",
	"dashboard_viewers",
	"dashboard_views",
	"dashboards",
	"datasource_access_requests",
	"datasources",
	"draft_query_spend",
	"evidence_pins",
	"findings",
	"folder_permissions",
	"folders",
	"grafana_connections",
	"grafana_sync_items",
	"grafana_syncs",
	"home_dashboards",
	"imports",
	"inbox_cursors",
	"inbox_item_states",
	"instance",
	"jobs",
	"mcp_source_tools",
	"mcp_sources",
	"oauth_clients",
	"oauth_codes",
	"oauth_grants",
	"oauth_requests",
	"oauth_tokens",
	"observation_blocks",
	"observation_dashboards",
	"observation_pins",
	"observation_rcas",
	"observations",
	"oidc_login_states",
	"outbound_domains",
	"proposal_revisions",
	"proposals",
	"provision_errors",
	"provisioned_dashboards",
	"public_links",
	"run_sessions",
	"run_tokens",
	"saved_prompts",
	"saved_searches",
	"server_instances",
	"service_account_keys",
	"service_accounts",
	"sessions",
	"snapshots",
	"starter_content",
	"team_members",
	"teams",
	"thread_mentions",
	"thread_messages",
	"thread_reads",
	"threads",
	"user_invites",
	"users",
	"webhook_deliveries",
	"webhooks",
}

func TestEveryTableIsInAWorkspaceOrListed(t *testing.T) {
	t.Parallel()
	for _, problem := range isolationProblems(t, dbtest.New(t)) {
		t.Error(problem)
	}
}

func TestANewTableOutsideAWorkspaceFailsTheIsolationCheck(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	d.Exec(t, `CREATE TABLE unlisted_probe (id int)`)
	d.Exec(t, `CREATE TABLE audit_events_probe PARTITION OF audit_events FOR VALUES FROM ('2001-01-01') TO ('2001-01-02')`)
	d.Exec(t, `ALTER TABLE teams ADD COLUMN workspace_id uuid`)
	d.Exec(t, `ALTER TABLE teams ENABLE ROW LEVEL SECURITY`)
	d.Exec(t, `CREATE POLICY teams_workspace ON teams USING (workspace_id IS NOT NULL)`)
	d.Exec(t, `DROP TABLE instance`)
	want := []string{
		"instance is listed but no such table exists",
		"teams has workspace_id and a row-level security policy; take it off its list",
		"unlisted_probe needs a workspace_id column and a row-level security policy, or a place on a list",
	}
	if got := isolationProblems(t, d); !slices.Equal(got, want) {
		t.Errorf("problems = %q, want %q", got, want)
	}
}

func isolationProblems(t *testing.T, d *dbtest.Database) []string {
	t.Helper()
	rows, err := d.SQLDB(t).QueryContext(t.Context(), `
		SELECT c.relname,
		       EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'workspace_id' AND a.attnum > 0 AND NOT a.attisdropped)
		       AND c.relrowsecurity
		       AND EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid)
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') AND NOT c.relispartition
		ORDER BY c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var problems []string
	found := map[string]bool{}
	for rows.Next() {
		var name string
		var converted bool
		if err := rows.Scan(&name, &converted); err != nil {
			t.Fatal(err)
		}
		found[name] = true
		shared, waiting := slices.Contains(sharedByEveryWorkspace, name), slices.Contains(notYetInAWorkspace, name)
		switch {
		case shared && waiting:
			problems = append(problems, name+" is on both lists")
		case converted && (shared || waiting):
			problems = append(problems, name+" has workspace_id and a row-level security policy; take it off its list")
		case !converted && !shared && !waiting:
			problems = append(problems, name+" needs a workspace_id column and a row-level security policy, or a place on a list")
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	var missing []string
	for _, name := range slices.Concat(sharedByEveryWorkspace, notYetInAWorkspace) {
		if !found[name] {
			missing = append(missing, name+" is listed but no such table exists")
		}
	}
	return append(missing, problems...)
}
