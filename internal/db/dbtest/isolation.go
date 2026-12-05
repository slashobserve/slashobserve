package dbtest

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

type Unconverted struct {
	Shared             []string
	NotYetInAWorkspace []string
}

var coreUnconverted = Unconverted{
	Shared: []string{
		"workspaces",
	},
	NotYetInAWorkspace: []string{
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
	},
}

const (
	notConverted    = " needs a workspace_id column, row-level security and only policies comparing workspace_id with current_setting('slashobserve.workspace_id'), or a place on a list"
	viewNotIsolated = " reads a table in a workspace, so it needs security_invoker or a workspace_id filter on every such table it reads"
)

func IsolationProblems(t testing.TB, d *Database, extra ...Unconverted) []string {
	t.Helper()
	var shared, waiting []string
	for _, lists := range append([]Unconverted{coreUnconverted}, extra...) {
		shared = append(shared, lists.Shared...)
		waiting = append(waiting, lists.NotYetInAWorkspace...)
	}
	var problems []string
	found := map[string]bool{}
	converted := map[string]bool{}
	for _, table := range publicTables(t, d) {
		found[table.name] = true
		converted[table.name] = table.converted
		if problem := table.problem(slices.Contains(shared, table.name), slices.Contains(waiting, table.name)); problem != "" {
			problems = append(problems, problem)
		}
	}
	for _, view := range publicViews(t, d) {
		if !view.isolated(converted) {
			problems = append(problems, view.name+viewNotIsolated)
		}
	}
	var missing []string
	for _, name := range slices.Concat(shared, waiting) {
		if !found[name] {
			missing = append(missing, name+" is listed but no such table exists")
		}
	}
	return append(missing, problems...)
}

type tableFacts struct {
	name         string
	versionTable bool
	converted    bool
}

func (f tableFacts) problem(shared, waiting bool) string {
	switch {
	case shared && waiting:
		return f.name + " is on both lists"
	case f.converted && (shared || waiting):
		return f.name + " is in a workspace; take it off its list"
	case !f.converted && !f.versionTable && !shared && !waiting:
		return f.name + notConverted
	}
	return ""
}

func publicTables(t testing.TB, d *Database) []tableFacts {
	t.Helper()
	rows, err := d.SQLDB(t).QueryContext(t.Context(), `
		SELECT c.relname,
		       c.relname LIKE '%\_migrations'
		       AND (SELECT count(*) FROM pg_attribute a
		            WHERE a.attrelid = c.oid AND a.attname IN ('version_id', 'is_applied', 'tstamp') AND a.attnum > 0 AND NOT a.attisdropped) = 3,
		       EXISTS (SELECT 1 FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attname = 'workspace_id' AND a.attnum > 0 AND NOT a.attisdropped)
		       AND c.relrowsecurity
		       AND EXISTS (SELECT 1 FROM pg_policy p WHERE p.polrelid = c.oid)
		       AND NOT EXISTS (
		           SELECT 1 FROM pg_policy p
		           WHERE p.polrelid = c.oid
		             AND (num_nulls(p.polqual, p.polwithcheck) = 2
		                  OR NOT coalesce(pg_get_expr(p.polqual, p.polrelid) ~ $1, true)
		                  OR NOT coalesce(pg_get_expr(p.polwithcheck, p.polrelid) ~ $1, true)))
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind IN ('r', 'p') AND NOT c.relispartition
		ORDER BY c.relname`, workspacePolicy)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var tables []tableFacts
	for rows.Next() {
		var f tableFacts
		if err := rows.Scan(&f.name, &f.versionTable, &f.converted); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, f)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return tables
}

const workspacePolicy = `^\(workspace_id = \(current_setting\('slashobserve\.workspace_id'::text\)\)::uuid\)$`

const workspaceFilter = ".workspace_id = (current_setting('slashobserve.workspace_id'::text))::uuid"

var notAnAlias = []string{"cross", "full", "group", "having", "inner", "join", "lateral", "left", "limit", "natural", "offset", "on", "order", "right", "union", "using", "where", "window"}

type viewFacts struct {
	name       string
	invoker    bool
	definition string
	reads      []string
}

func (v viewFacts) isolated(converted map[string]bool) bool {
	if v.invoker {
		return true
	}
	for _, table := range v.reads {
		if !converted[table] {
			continue
		}
		uses := regexp.MustCompile(`(?i)(?:\bFROM|\bJOIN|,)[\s(]+(?:ONLY\s+)?(?:public\.)?`+regexp.QuoteMeta(table)+`\b(?:\s+(?:AS\s+)?(\w+))?`).FindAllStringSubmatch(v.definition, -1)
		if len(uses) == 0 {
			return false
		}
		for _, use := range uses {
			alias := use[1]
			if alias == "" || slices.Contains(notAnAlias, strings.ToLower(alias)) {
				alias = table
			}
			if !strings.Contains(v.definition, alias+workspaceFilter) {
				return false
			}
		}
	}
	return true
}

func publicViews(t testing.TB, d *Database) []viewFacts {
	t.Helper()
	rows, err := d.SQLDB(t).QueryContext(t.Context(), `
		SELECT c.relname,
		       EXISTS (SELECT 1 FROM unnest(coalesce(c.reloptions, '{}')) o WHERE lower(o) IN ('security_invoker=true', 'security_invoker=on', 'security_invoker=1')),
		       pg_get_viewdef(c.oid),
		       coalesce((SELECT string_agg(DISTINCT t.relname, ',')
		                 FROM pg_rewrite r JOIN pg_depend dep ON dep.classid = 'pg_rewrite'::regclass AND dep.objid = r.oid
		                 JOIN pg_class t ON t.oid = dep.refobjid AND dep.refclassid = 'pg_class'::regclass
		                 WHERE r.ev_class = c.oid AND t.oid <> c.oid), '')
		FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public' AND c.relkind = 'v'
		ORDER BY c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var views []viewFacts
	for rows.Next() {
		var v viewFacts
		var reads string
		if err := rows.Scan(&v.name, &v.invoker, &v.definition, &reads); err != nil {
			t.Fatal(err)
		}
		if reads != "" {
			v.reads = strings.Split(reads, ",")
		}
		views = append(views, v)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return views
}
