package db_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const threadRootProblems = `SELECT count(*) FROM conversation_mirror_problems() AS p(what) WHERE what LIKE '%read differently from their thread_roots row%'`

func TestTheMirrorCheckNamesAThreadThatReadsDifferentlyFromItsThreadRootsRow(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	ws := workspace.DefaultID
	observation, conv, thread, ada := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	anchor := `{"kind":"text","pos":{"x":0.2,"y":0.2}}`
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO conversations (id, workspace_id, subject_kind, observation_id, visibility) VALUES ($1, $2, 'observation', $3, 'shared')`: {conv, ws, observation},
		`INSERT INTO threads (id, workspace_id, observation_id, anchor, created_at, updated_at)
		 VALUES ($1, $2, $3, $4::jsonb, '2026-12-01T10:00:00Z', '2026-12-01T10:00:00Z')`: {thread, ws, observation, anchor},
		`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($1, $2, $3, $2)`: {ws, thread, conv},
		`INSERT INTO messages (id, workspace_id, conversation_id, kind, state, author_kind, author_id, author_name, body, refs, created_at)
		 VALUES ($1, $2, $3, 'message', 'sent', 'user', $4, 'Ada', 'look', jsonb_build_object('anchor', $5::jsonb), '2026-12-01T10:00:00Z')`: {thread, ws, conv, ada, anchor},
	})

	if got := rawScalar[int64](t, raw, threadRootProblems); got != 0 {
		t.Fatalf("a thread that reads the same from both sides is named: %d", got)
	}

	if err := rawExec(raw, t, `UPDATE threads SET agent_kind = 'builtin' WHERE id = $1`, thread); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[int64](t, raw, threadRootProblems); got != 1 {
		t.Errorf("a thread whose agent differs from its thread_roots row is named %d times, want 1", got)
	}
}
