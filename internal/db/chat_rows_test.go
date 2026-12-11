package db_test

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const (
	beforeChatsOnConversations = 88
	chatsOnConversations       = 98
	chatOwner                  = `(SELECT id FROM users WHERE oidc_subject = $1::uuid::text)`
	chatDashboard              = `(SELECT id FROM dashboards WHERE workspace_id = $1::uuid)`
)

func TestChatRowsReadEachChatFromItsConversation(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewAtVersion(t, beforeChatsOnConversations)
	ws := dbtest.SeedWorkspace(t, raw)
	db := raw.SQLDB(t)
	for _, sql := range []string{
		`INSERT INTO agents (workspace_id, id, name, owner_kind, cost_cap_usd, service_account_id)
			VALUES ($1::uuid, md5($1::uuid::text || 'sa')::uuid, 'Bot', 'user', 1, (SELECT id FROM service_accounts WHERE workspace_id = $1::uuid))`,
		`INSERT INTO agents (workspace_id, id, name, owner_kind, cost_cap_usd) VALUES ($1::uuid, md5($1::uuid::text || 'gone')::uuid, 'Gone', 'user', 1)`,
		`INSERT INTO conversations (workspace_id, id, subject_kind, visibility, owner_kind, owner_id, title, created_at, last_message_at) VALUES
			($1::uuid, md5($1::uuid::text || 'pinned')::uuid, 'home', 'private', 'person', ` + chatOwner + `, 'Pinned', '2026-01-01', '2026-01-01'),
			($1::uuid, md5($1::uuid::text || 'archived')::uuid, 'dashboard', 'private', 'person', ` + chatOwner + `, 'Archived', '2026-01-01', '2026-03-01'),
			($1::uuid, md5($1::uuid::text || 'account')::uuid, 'home', 'private', 'agent', md5($1::uuid::text || 'sa')::uuid, 'Account', '2026-01-01', '2026-01-01'),
			($1::uuid, md5($1::uuid::text || 'orphan')::uuid, 'home', 'private', 'agent', md5($1::uuid::text || 'gone')::uuid, 'Orphan', '2026-01-01', '2026-01-01')`,
		`UPDATE conversations SET dashboard_id = ` + chatDashboard + ` WHERE id = md5($1::uuid::text || 'archived')::uuid`,
		`INSERT INTO conversations (workspace_id, subject_kind, dashboard_id, visibility) VALUES ($1::uuid, 'dashboard', ` + chatDashboard + `, 'shared')`,
		`INSERT INTO chats (workspace_id, id, owner_kind, owner_id, title, dashboard_id, created_at, last_turn_at, pinned_at, archived_at) VALUES
			($1::uuid, md5($1::uuid::text || 'pinned')::uuid, 'user', ` + chatOwner + `, 'Pinned', NULL, '2026-01-01', '2026-02-01', NULL, NULL),
			($1::uuid, md5($1::uuid::text || 'archived')::uuid, 'user', ` + chatOwner + `, 'Archived', ` + chatDashboard + `, '2026-01-01', '2026-02-01', NULL, NULL),
			($1::uuid, md5($1::uuid::text || 'account')::uuid, 'service_account', (SELECT id FROM service_accounts WHERE workspace_id = $1::uuid), 'Account', NULL, '2026-01-01', '2026-02-01', '2026-02-02', '2026-02-03'),
			($1::uuid, md5($1::uuid::text || 'orphan')::uuid, 'service_account', gen_random_uuid(), 'Orphan', NULL, '2026-01-01', '2026-02-01', NULL, NULL)`,
		`INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id, pinned_at, archived_at) VALUES
			($1::uuid, ` + chatOwner + `, 'pin', 'conversation', md5($1::uuid::text || 'pinned')::uuid, '2026-02-04', NULL),
			($1::uuid, ` + chatOwner + `, 'archive', 'conversation', md5($1::uuid::text || 'archived')::uuid, NULL, '2026-02-05')`,
	} {
		if _, err := db.ExecContext(t.Context(), sql, ws); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if err := raw.MigrateTo(t.Context(), chatsOnConversations); err != nil {
		t.Fatal(err)
	}

	rows, err := db.QueryContext(t.Context(), `
		SELECT x.title, x.owner_kind,
			CASE WHEN x.owner_id = `+chatOwner+` THEN 'person' WHEN x.owner_id = (SELECT id FROM service_accounts WHERE workspace_id = $1::uuid) THEN 'account' ELSE 'other' END,
			x.dashboard_id IS NOT NULL, coalesce(x.pinned_at::date::text, ''), coalesce(x.archived_at::date::text, ''), x.last_turn_at::date::text
		FROM chat_rows x WHERE x.workspace_id = $1::uuid AND x.title IS NOT NULL ORDER BY x.title`, ws)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var got []string
	for rows.Next() {
		var title, kind, owner, pinned, archived, last string
		var onDashboard bool
		if err := rows.Scan(&title, &kind, &owner, &onDashboard, &pinned, &archived, &last); err != nil {
			t.Fatal(err)
		}
		got = append(got, strings.Join([]string{title, kind, owner, map[bool]string{true: "dashboard", false: "home"}[onDashboard], pinned, archived, last}, "|"))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Account|service_account|account|home|2026-02-02|2026-02-03|2026-02-01",
		"Archived|user|person|dashboard||2026-02-05|2026-03-01",
		"Pinned|user|person|home|2026-02-04||2026-02-01",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("chat_rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
