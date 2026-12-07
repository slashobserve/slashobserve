package db_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func TestAChildRowCannotNameAnotherWorkspacesParent(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	db := d.SQLDB(t)
	cases := []struct {
		name   string
		naming string
		own    string
	}{
		{
			name:   "an agent trigger naming another workspace's agent",
			naming: `INSERT INTO agent_triggers (workspace_id, agent_id, kind, filter) VALUES ($1, (SELECT id FROM agents WHERE workspace_id = $2), 'event', '{}')`,
			own:    `INSERT INTO agent_triggers (workspace_id, agent_id, kind, filter) VALUES ($1, (SELECT id FROM agents WHERE workspace_id = $1), 'event', '{}')`,
		},
		{
			name:   "a trigger firing naming another workspace's agent",
			naming: `INSERT INTO agent_trigger_firings (workspace_id, agent_id, trigger_id, trigger_kind, outcome, summary) VALUES ($1, (SELECT id FROM agents WHERE workspace_id = $2), (SELECT id FROM agent_triggers WHERE workspace_id = $1), 'event', 'woke', 'x')`,
			own:    `INSERT INTO agent_trigger_firings (workspace_id, agent_id, trigger_id, trigger_kind, outcome, summary) VALUES ($1, (SELECT id FROM agents WHERE workspace_id = $1), (SELECT id FROM agent_triggers WHERE workspace_id = $1), 'event', 'woke', 'x')`,
		},
		{
			name:   "a trigger firing naming another workspace's trigger",
			naming: `INSERT INTO agent_trigger_firings (workspace_id, agent_id, trigger_id, trigger_kind, outcome, summary) VALUES ($1, (SELECT id FROM agents WHERE workspace_id = $1), (SELECT id FROM agent_triggers WHERE workspace_id = $2), 'event', 'woke', 'x')`,
			own:    `INSERT INTO agent_trigger_firings (workspace_id, agent_id, trigger_id, trigger_kind, outcome, summary) VALUES ($1, (SELECT id FROM agents WHERE workspace_id = $1), (SELECT id FROM agent_triggers WHERE workspace_id = $1), 'event', 'woke', 'x')`,
		},
		{
			name:   "an evidence pin naming another workspace's dashboard version",
			naming: `INSERT INTO evidence_pins (workspace_id, chat_id, agent_request_id, evidence_id, pinned_by_id, dashboard_id, dashboard_version) SELECT $1, (SELECT id FROM chats WHERE workspace_id = $1), id, 'x', (SELECT id FROM users WHERE oidc_subject = $1::text), (SELECT dashboard_id FROM dashboard_versions WHERE workspace_id = $2), (SELECT version FROM dashboard_versions WHERE workspace_id = $2) FROM agent_requests WHERE workspace_id = $1`,
			own:    `INSERT INTO evidence_pins (workspace_id, chat_id, agent_request_id, evidence_id, pinned_by_id, dashboard_id, dashboard_version) SELECT $1, (SELECT id FROM chats WHERE workspace_id = $1), id, 'x', (SELECT id FROM users WHERE oidc_subject = $1::text), (SELECT dashboard_id FROM dashboard_versions WHERE workspace_id = $1), (SELECT version FROM dashboard_versions WHERE workspace_id = $1) FROM agent_requests WHERE workspace_id = $1`,
		},
		{
			name:   "an agent request committing another workspace's dashboard version",
			naming: `UPDATE agent_requests SET committed_dashboard_id = (SELECT dashboard_id FROM dashboard_versions WHERE workspace_id = $2), committed_version = (SELECT version FROM dashboard_versions WHERE workspace_id = $2) WHERE workspace_id = $1`,
			own:    `UPDATE agent_requests SET committed_dashboard_id = (SELECT dashboard_id FROM dashboard_versions WHERE workspace_id = $1), committed_version = (SELECT version FROM dashboard_versions WHERE workspace_id = $1) WHERE workspace_id = $1`,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			own, other := dbtest.SeedWorkspace(t, d), dbtest.SeedWorkspace(t, d)
			_, err := db.ExecContext(t.Context(), c.naming, own, other)
			if sqlState(err) != foreignKeyViolation {
				t.Fatalf("naming another workspace's parent: err = %v, want foreign key violation %s", err, foreignKeyViolation)
			}
			if _, err := db.ExecContext(t.Context(), c.own, own); err != nil {
				t.Fatalf("naming its own workspace's parent: %v", err)
			}
		})
	}
}
