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
			naming: `INSERT INTO evidence_pins (workspace_id, chat_id, agent_request_id, evidence_id, pinned_by_id, dashboard_id, dashboard_version) SELECT $1, (SELECT id FROM chats WHERE workspace_id = $1), id, 'x', (SELECT id FROM users WHERE oidc_subject = $1::text), (SELECT dashboard_id FROM dashboard_versions WHERE workspace_id = $2), (SELECT version FROM dashboard_versions WHERE workspace_id = $2) FROM runs WHERE workspace_id = $1`,
			own:    `INSERT INTO evidence_pins (workspace_id, chat_id, agent_request_id, evidence_id, pinned_by_id, dashboard_id, dashboard_version) SELECT $1, (SELECT id FROM chats WHERE workspace_id = $1), id, 'x', (SELECT id FROM users WHERE oidc_subject = $1::text), (SELECT dashboard_id FROM dashboard_versions WHERE workspace_id = $1), (SELECT version FROM dashboard_versions WHERE workspace_id = $1) FROM runs WHERE workspace_id = $1`,
		},
		{
			name:   "an agent request committing another workspace's dashboard version",
			naming: `UPDATE agent_requests SET committed_dashboard_id = (SELECT dashboard_id FROM dashboard_versions WHERE workspace_id = $2), committed_version = (SELECT version FROM dashboard_versions WHERE workspace_id = $2) WHERE workspace_id = $1`,
			own:    `UPDATE agent_requests SET committed_dashboard_id = (SELECT dashboard_id FROM dashboard_versions WHERE workspace_id = $1), committed_version = (SELECT version FROM dashboard_versions WHERE workspace_id = $1) WHERE workspace_id = $1`,
		},
		{
			name:   "a finding naming another workspace's run",
			naming: `UPDATE findings SET agent_request_id = (SELECT id FROM runs WHERE workspace_id = $2) WHERE workspace_id = $1`,
			own:    `UPDATE findings SET agent_request_id = (SELECT id FROM runs WHERE workspace_id = $1) WHERE workspace_id = $1`,
		},
		{
			name:   "an inbox item naming another workspace's activity",
			naming: `INSERT INTO person_state (workspace_id, user_id, kind, seq, unread, done) VALUES ($1::uuid, (SELECT id FROM users WHERE oidc_subject = $1::uuid::text), 'inbox_item', (SELECT seq FROM activity WHERE workspace_id = $2::uuid), true, false)`,
			own:    `WITH a AS (INSERT INTO activity (workspace_id, type, target_kind, target_id, actor_kind, actor_id, actor_name) VALUES ($1::uuid, 'dashboard.created', 'dashboard', (SELECT id FROM dashboards WHERE workspace_id = $1::uuid), 'user', (SELECT id FROM users WHERE oidc_subject = $1::uuid::text), 'Seed') RETURNING seq) INSERT INTO person_state (workspace_id, user_id, kind, seq, unread, done) SELECT $1::uuid, (SELECT id FROM users WHERE oidc_subject = $1::uuid::text), 'inbox_item', seq, true, false FROM a`,
		},
		{
			name:   "an observation link naming another workspace's dashboard",
			naming: `INSERT INTO observation_links (workspace_id, observation_id, dashboard_id, kind, created_by_kind, created_by_id) VALUES ($1::uuid, (SELECT id FROM observations WHERE workspace_id = $1::uuid), (SELECT id FROM dashboards WHERE workspace_id = $2::uuid), 'link', 'user', (SELECT id FROM users WHERE oidc_subject = $1::uuid::text))`,
			own:    `INSERT INTO observation_links (workspace_id, observation_id, dashboard_id, kind, created_by_kind, created_by_id) VALUES ($1::uuid, (SELECT id FROM observations WHERE workspace_id = $1::uuid), (SELECT id FROM dashboards WHERE workspace_id = $1::uuid), 'link', 'user', (SELECT id FROM users WHERE oidc_subject = $1::uuid::text))`,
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
