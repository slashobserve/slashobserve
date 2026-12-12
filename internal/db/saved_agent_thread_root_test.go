package db_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestASavedAgentOnAThreadRootReadsAsTheThreadsAgentAndAsNoAgentOnTheWayDown(t *testing.T) {
	t.Parallel()
	version := mustVersion(t, "read_a_saved_agent_as_a_threads_agent")
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, version-1); err != nil {
		t.Fatal(err)
	}
	ws, conversation, root, owner := workspace.DefaultID, uuid.New(), uuid.New(), uuid.New()
	saved := rawScalar[string](t, raw, `INSERT INTO agents (workspace_id, name, owner_kind, owner_id, instructions, cost_cap_usd) VALUES ($1, 'Watcher', 'user', $2, 'x', 1) RETURNING id::text`, ws, owner)
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO conversations (id, workspace_id, subject_kind, visibility) VALUES ($1, $2, 'home', 'shared')`: {conversation, ws},
		`INSERT INTO messages (id, workspace_id, conversation_id, kind, author_kind, author_id, author_name, body, agent_id)
		 VALUES ($1, $2, $3, 'message', 'user', $4, 'Ada', 'look', $5)`: {root, ws, conversation, owner, saved},
	})
	read := func() string {
		return rawScalar[string](t, raw, `SELECT concat_ws('|', coalesce(agent_kind, '-'), coalesce(agent_id::text, '-')) FROM thread_roots WHERE id = $1`, root)
	}

	if got := read(); got != "-|-" {
		t.Fatalf("before the migration the saved agent reads as %s, want no agent", got)
	}
	if err := db.MigrateTo(t.Context(), d, version); err != nil {
		t.Fatal(err)
	}
	if got := read(); got != "saved|"+saved {
		t.Errorf("after the migration the saved agent reads as %s, want saved|%s", got, saved)
	}
	if err := db.MigrateDownTo(t.Context(), d, version-1); err != nil {
		t.Fatalf("migrating down: %v", err)
	}
	if got := read(); got != "-|-" {
		t.Errorf("after the way down the saved agent reads as %s, want no agent", got)
	}
}
