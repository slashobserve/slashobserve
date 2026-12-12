package db_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestTheMigrationGivesEveryMentionedAgentARowAndTheMessageItsID(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, mustVersion(t, "read_thread_messages_from_messages")-1); err != nil {
		t.Fatal(err)
	}
	ws, conv, message := workspace.DefaultID, uuid.New(), uuid.New()
	pager := rawScalar[string](t, raw, `INSERT INTO service_accounts (workspace_id, name) VALUES ($1, 'pager') RETURNING id::text`, ws)
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO conversations (id, workspace_id, subject_kind, visibility) VALUES ($1, $2, 'home', 'shared')`: {conv, ws},
		`INSERT INTO messages (id, workspace_id, conversation_id, author_kind, author_id, author_name, body, refs)
		 VALUES ($1, $2, $3, 'user', $1, 'Ada', 'hi', '{"mentions":[{"kind":"agent","name":"pager"}]}')`: {message, ws, conv},
		`INSERT INTO thread_mentions (workspace_id, message_id, name, agent_service_account_id) VALUES ($1, $2, 'pager', $3)`: {ws, message, pager},
		`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($1, $2, $3, $2)`:            {ws, message, conv},
	})

	if err := db.MigrateTo(t.Context(), d, beforeTheDrop(t)); err != nil {
		t.Fatal(err)
	}
	agent := rawScalar[string](t, raw, `SELECT id::text FROM agents WHERE service_account_id = $1`, pager)
	if got := rawScalar[string](t, raw, `SELECT refs -> 'mentions' -> 0 ->> 'id' FROM messages WHERE id = $1`, message); got != agent {
		t.Errorf("the mention's agent id = %q, want the pager's agent %s", got, agent)
	}
}
