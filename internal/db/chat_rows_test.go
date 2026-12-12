package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const (
	beforeChatsOnConversations = 88
	chatsOnConversations       = 98
	agentChatPinAndArchive     = 100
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
		`INSERT INTO conversations (workspace_id, subject_kind, dashboard_id, visibility, title) VALUES ($1::uuid, 'dashboard', ` + chatDashboard + `, 'shared', 'Shared')`,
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

func TestAnAgentsChatKeepsItsPinAndArchiveOnItsConversation(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewAtVersion(t, chatsOnConversations)
	ws := dbtest.SeedWorkspace(t, raw)
	db := raw.SQLDB(t)
	for _, sql := range []string{
		`INSERT INTO agents (workspace_id, id, name, owner_kind, cost_cap_usd, service_account_id)
			VALUES ($1::uuid, md5($1::uuid::text || 'sa')::uuid, 'Bot', 'user', 1, (SELECT id FROM service_accounts WHERE workspace_id = $1::uuid))`,
		`INSERT INTO conversations (workspace_id, id, subject_kind, visibility, owner_kind, owner_id, title) VALUES
			($1::uuid, md5($1::uuid::text || 'account')::uuid, 'home', 'private', 'agent', md5($1::uuid::text || 'sa')::uuid, 'Account'),
			($1::uuid, md5($1::uuid::text || 'person')::uuid, 'home', 'private', 'person', ` + chatOwner + `, 'Person')`,
		`INSERT INTO chats (workspace_id, id, owner_kind, owner_id, title, pinned_at, archived_at) VALUES
			($1::uuid, md5($1::uuid::text || 'account')::uuid, 'service_account', (SELECT id FROM service_accounts WHERE workspace_id = $1::uuid), 'Account', '2026-02-02', '2026-02-03'),
			($1::uuid, md5($1::uuid::text || 'person')::uuid, 'user', ` + chatOwner + `, 'Person', '2026-02-04', '2026-02-05')`,
	} {
		if _, err := db.ExecContext(t.Context(), sql, ws); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	if err := raw.MigrateTo(t.Context(), agentChatPinAndArchive); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `UPDATE chats SET pinned_at = NULL, archived_at = NULL WHERE workspace_id = $1::uuid`, ws); err != nil {
		t.Fatal(err)
	}

	read := func(table string) string {
		return rawScalar[string](t, raw, `SELECT string_agg(title || '|' || coalesce(pinned_at::date::text, '') || '|' || coalesce(archived_at::date::text, ''), ',' ORDER BY title)
			FROM `+table+` WHERE workspace_id = $1::uuid AND visibility = 'private'`, ws)
	}
	if got, want := read("conversations"), "Account|2026-02-02|2026-02-03,Person||"; got != want {
		t.Errorf("conversations hold %q, want only the agent's chat to carry its pin and archive: %q", got, want)
	}
	if got, want := rawScalar[string](t, raw, `SELECT string_agg(title || '|' || coalesce(pinned_at::date::text, '') || '|' || coalesce(archived_at::date::text, ''), ',' ORDER BY title)
		FROM chat_rows WHERE workspace_id = $1::uuid`, ws), "Account|2026-02-02|2026-02-03,Person||"; got != want {
		t.Errorf("chat_rows read %q, want %q from conversations and person_state alone", got, want)
	}
}

func TestArchivingAnAgentsChatMarksItsConversation(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	account := pgUUID(t, rawScalar[string](t, raw, `INSERT INTO service_accounts (workspace_id, name) VALUES ($1, 'bot') RETURNING id::text`, w.aID))
	raw.Exec(t, `INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, service_account_id) VALUES ($1, 'Bot', 'user', 1, $2)`, w.aID, account)
	id := pgUUID2()
	if err := q.InsertChatConversation(w.a, dbsqlc.InsertChatConversationParams{ID: id, OwnerKind: "service_account", OwnerID: account}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateChat(w.a, dbsqlc.CreateChatParams{ID: id, OwnerKind: "service_account", OwnerID: account}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.ArchiveChat(w.a, dbsqlc.ArchiveChatParams{ID: id, OwnerKind: "service_account", OwnerID: account}); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, `UPDATE chats SET archived_at = NULL WHERE id = $1`, id)
	if !rawScalar[bool](t, raw, `SELECT archived_at IS NOT NULL FROM chat_rows WHERE id = $1`, id) {
		t.Error("chat_rows reads the agent's chat as not archived")
	}
	if n := rawScalar[int](t, raw, `SELECT count(*) FROM person_state WHERE target_id = $1`, id); n != 0 {
		t.Errorf("person_state holds %d rows for an agent's chat", n)
	}
}

func TestAChatWhoseDashboardIsDeletedTakesTheNextOne(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	ops := folderIn(w.a, t, q, "Ops")
	first := dashboardIn(w.a, t, q, ops.ID, w.user, "First")
	next := dashboardIn(w.a, t, q, ops.ID, w.user, "Next")
	chat, err := chatIn(w.a, q, w.user, pgtype.UUID{}, pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}
	if err := q.SetChatSubjectDashboard(w.a, dbsqlc.SetChatSubjectDashboardParams{ID: chat.ID, DashboardID: first.ID}); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, `DELETE FROM dashboards WHERE id = $1`, first.ID)
	if err := q.SetChatSubjectDashboard(w.a, dbsqlc.SetChatSubjectDashboardParams{ID: chat.ID, DashboardID: next.ID}); err != nil {
		t.Fatal(err)
	}
	want := uuid.UUID(next.ID.Bytes).String()
	for _, table := range []string{"chats", "conversations", "chat_rows"} {
		if got := rawScalar[string](t, raw, `SELECT coalesce(dashboard_id::text, '') FROM `+table+` WHERE id = $1`, chat.ID); got != want {
			t.Errorf("%s reads dashboard %q, want the next one", table, got)
		}
	}
}

func TestASecondSubjectDashboardThatWaitedOnTheFirstChangesNothing(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	ops := folderIn(w.a, t, q, "Ops")
	first := dashboardIn(w.a, t, q, ops.ID, w.user, "First")
	second := dashboardIn(w.a, t, q, ops.ID, w.user, "Second")
	chat, err := chatIn(w.a, q, w.user, pgtype.UUID{}, pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	conn := func() *pgx.Conn {
		c, err := pgx.Connect(ctx, raw.URL())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close(context.WithoutCancel(ctx)) })
		return c
	}
	one, two := conn(), conn()
	tx, err := one.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := dbsqlc.New(tx).SetChatSubjectDashboard(ctx, dbsqlc.SetChatSubjectDashboardParams{ID: chat.ID, DashboardID: first.ID}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		done <- dbsqlc.New(two).SetChatSubjectDashboard(ctx, dbsqlc.SetChatSubjectDashboardParams{ID: chat.ID, DashboardID: second.ID})
	}()
	deadline := time.Now().Add(10 * time.Second)
	for rawScalar[int](t, raw, `SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND query LIKE '%SetChatSubjectDashboard%'`) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("the second attach never waited on the first")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	want := uuid.UUID(first.ID.Bytes).String()
	for _, table := range []string{"chats", "conversations", "chat_rows"} {
		if got := rawScalar[string](t, raw, `SELECT coalesce(dashboard_id::text, '') FROM `+table+` WHERE id = $1`, chat.ID); got != want {
			t.Errorf("%s reads dashboard %q, want the first one", table, got)
		}
	}
}

func TestSettingAnAgentsChatStateWritesItsConversationAndRestoresIt(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	account := pgUUID(t, rawScalar[string](t, raw, `INSERT INTO service_accounts (workspace_id, name) VALUES ($1, 'bot') RETURNING id::text`, w.aID))
	raw.Exec(t, `INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, service_account_id) VALUES ($1, 'Bot', 'user', 1, $2)`, w.aID, account)
	id := pgUUID2()
	if err := q.InsertChatConversation(w.a, dbsqlc.InsertChatConversationParams{ID: id, OwnerKind: "service_account", OwnerID: account}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.CreateChat(w.a, dbsqlc.CreateChatParams{ID: id, OwnerKind: "service_account", OwnerID: account}); err != nil {
		t.Fatal(err)
	}
	pinned := func() bool {
		return rawScalar[bool](t, raw, `SELECT pinned_at IS NOT NULL FROM chat_rows WHERE id = $1`, id)
	}
	archived := func() bool {
		return rawScalar[bool](t, raw, `SELECT archived_at IS NOT NULL FROM chat_rows WHERE id = $1`, id)
	}

	if err := q.SetChatPinForAgent(w.a, dbsqlc.SetChatPinForAgentParams{Pinned: true, ID: id}); err != nil || !pinned() {
		t.Fatalf("pinned = %v, err %v, want pinned", pinned(), err)
	}
	if err := q.SetChatPinForAgent(w.a, dbsqlc.SetChatPinForAgentParams{Pinned: false, ID: id}); err != nil || pinned() {
		t.Fatalf("pinned = %v, err %v, want unpinned", pinned(), err)
	}
	if _, err := q.ArchiveChat(w.a, dbsqlc.ArchiveChatParams{ID: id, OwnerKind: "service_account", OwnerID: account}); err != nil || !archived() {
		t.Fatalf("archived = %v, err %v, want archived", archived(), err)
	}
	if _, err := q.UnarchiveChat(w.a, dbsqlc.UnarchiveChatParams{ID: id, OwnerKind: "service_account", OwnerID: account}); err != nil || archived() {
		t.Fatalf("archived = %v, err %v, want restored", archived(), err)
	}
	if rawScalar[bool](t, raw, `SELECT archived_at IS NOT NULL FROM chats WHERE id = $1`, id) {
		t.Error("the chats row is still archived after the restore")
	}
	if n := rawScalar[int](t, raw, `SELECT count(*) FROM person_state WHERE target_id = $1`, id); n != 0 {
		t.Errorf("person_state holds %d rows for an agent's chat", n)
	}
	if _, err := q.UnarchiveChat(w.a, dbsqlc.UnarchiveChatParams{ID: id, OwnerKind: "service_account", OwnerID: pgUUID2()}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("restoring another owner's chat = %v, want no rows", err)
	}
}
