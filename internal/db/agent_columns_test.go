package db_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestAgentColumnsHoldTheirChecks(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	ws := workspace.DefaultID
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email) VALUES ('test', 'ada', 'ada@example.com') RETURNING id::text`)
	raw.Exec(t, `INSERT INTO oauth_clients (id, redirect_uris) VALUES ('client', ARRAY['https://example.com/cb'])`)
	grant := rawScalar[string](t, raw, `INSERT INTO oauth_grants (workspace_id, client_id, user_id, resource, expires_at)
		VALUES ($1, 'client', $2, 'https://example.com/mcp', now() + interval '1 hour') RETURNING id::text`, ws, user)
	account := rawScalar[string](t, raw, `INSERT INTO service_accounts (workspace_id, name) VALUES ($1, 'bot') RETURNING id::text`, ws)

	insert := func(columns, values string, args ...any) error {
		return rawExec(raw, t, `INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, `+columns+`) VALUES ($1, $2, 'user', 1, `+values+`)`, append([]any{ws}, args...)...)
	}
	cases := []struct {
		name    string
		columns string
		values  string
		args    []any
		state   string
	}{
		{"an mcp agent with a grant", "grant_id", "$3", []any{"mcp grant", grant}, ""},
		{"a second agent for the same grant", "grant_id", "$3", []any{"again", grant}, "23505"},
		{"an mcp agent with a service account", "service_account_id", "$3", []any{"mcp account", account}, ""},
		{"a second agent for the same service account", "service_account_id", "$3", []any{"again account", account}, "23505"},
		{"an unknown protocol", "protocol", "$3", []any{"grpc", "grpc"}, "23514"},
		{"a built-in agent on a2a", "builtin, protocol, card_url, endpoint_url", "true, 'a2a', 'https://x/card', 'https://x/rpc'", []any{"builtin a2a"}, "23514"},
		{"a built-in agent with a grant", "builtin, grant_id", "true, $3", []any{"builtin grant", grant}, "23514"},
		{"an a2a agent without a card url", "protocol, endpoint_url", "'a2a', 'https://x/rpc'", []any{"no card"}, "23514"},
		{"an a2a agent without an endpoint url", "protocol, card_url", "'a2a', 'https://x/card'", []any{"no endpoint"}, "23514"},
		{"a complete a2a agent", "protocol, card_url, endpoint_url, card, skills, secret", "'a2a', 'https://x/card', 'https://x/rpc', '{}', '[]', '\\x00'", []any{"a2a"}, ""},
		{"the first Observer", "builtin", "true", []any{"Observer"}, ""},
		{"a second Observer", "builtin", "true", []any{"Observer two"}, "23505"},
		{"a built-in agent with an owner next to the Observer", "builtin, owner_id, instructions", "true, $3, 'Do it'", []any{"saved", user}, ""},
		{"a version below one", "version", "0", []any{"version zero"}, "23514"},
	}
	for _, c := range cases {
		if got := sqlState(insert(c.columns, c.values, c.args...)); got != c.state {
			t.Errorf("%s: SQLSTATE %q, want %q", c.name, got, c.state)
		}
	}

	row := func(name string) (version int, owner, instructions *string) {
		var v int
		var o, i *string
		if err := raw.SQLDB(t).QueryRowContext(t.Context(), `SELECT version, owner_id::text, instructions FROM agents WHERE name = $1`, name).Scan(&v, &o, &i); err != nil {
			t.Fatal(err)
		}
		return v, o, i
	}
	if v, o, i := row("Observer"); v != 1 || o != nil || i != nil {
		t.Errorf("the Observer has version %d, owner %v, instructions %v, want 1, none, none", v, o, i)
	}
}

func TestAnAgentOfAnotherWorkspaceCannotBeLinkedToAGrantOrAccount(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	other := rawScalar[string](t, raw, `INSERT INTO workspaces (id, slug, name) VALUES (gen_random_uuid(), 'other', 'Other') RETURNING id::text`)
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email) VALUES ('test', 'ada', 'ada@example.com') RETURNING id::text`)
	raw.Exec(t, `INSERT INTO oauth_clients (id, redirect_uris) VALUES ('client', ARRAY['https://example.com/cb'])`)
	grant := rawScalar[string](t, raw, `INSERT INTO oauth_grants (workspace_id, client_id, user_id, resource, expires_at)
		VALUES ($1, 'client', $2, 'https://example.com/mcp', now() + interval '1 hour') RETURNING id::text`, workspace.DefaultID, user)
	account := rawScalar[string](t, raw, `INSERT INTO service_accounts (workspace_id, name) VALUES ($1, 'bot') RETURNING id::text`, workspace.DefaultID)

	for _, column := range []struct{ name, id string }{{"grant_id", grant}, {"service_account_id", account}} {
		err := rawExec(raw, t, `INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, `+column.name+`) VALUES ($1, 'x', 'user', 1, $2)`, other, column.id)
		if sqlState(err) != "23503" {
			t.Errorf("an agent of another workspace naming %s = %v, want a foreign key violation", column.name, err)
		}
	}
}

func TestDashboardImportAndStarterColumns(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	other := rawScalar[string](t, raw, `INSERT INTO workspaces (id, slug, name) VALUES (gen_random_uuid(), 'other', 'Other') RETURNING id::text`)
	insert := func(workspaceID, via string, grafanaUID any) error {
		return rawExec(raw, t, `INSERT INTO dashboards (workspace_id, folder_id, title, latest_version, created_by_kind, created_by_id, created_by_name, created_via, import)
			VALUES ($1, (SELECT id FROM folders WHERE workspace_id = $1 AND general), 'D', 1, 'user', gen_random_uuid(), 'Ada', $2, CASE WHEN $3::text IS NULL THEN NULL ELSE jsonb_build_object('grafana_uid', $3::text) END)`, workspaceID, via, grafanaUID)
	}
	raw.Exec(t, `INSERT INTO folders (workspace_id, title, general) VALUES ($1, 'General', true) ON CONFLICT DO NOTHING`, other)
	for _, c := range []struct {
		name  string
		ws    string
		via   string
		uid   any
		state string
	}{
		{"a starter dashboard", workspace.DefaultID, "starter", nil, ""},
		{"an unknown origin", workspace.DefaultID, "import", nil, "23514"},
		{"a first import of a Grafana uid", workspace.DefaultID, "direct", "abc", ""},
		{"the same uid in the same workspace", workspace.DefaultID, "direct", "abc", "23505"},
		{"the same uid in another workspace", other, "direct", "abc", ""},
		{"dashboards with no import", workspace.DefaultID, "direct", nil, ""},
	} {
		if got := sqlState(insert(c.ws, c.via, c.uid)); got != c.state {
			t.Errorf("%s: SQLSTATE %q, want %q", c.name, got, c.state)
		}
	}
}
