package db_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const beforeThreadMirror = 86

func TestARunRefusalOfAThreadMessageMovesIntoItsMessageRefs(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeThreadMirror); err != nil {
		t.Fatal(err)
	}
	ws, conv, thread, user := workspace.DefaultID, uuid.New(), uuid.New(), uuid.New()
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($1, $2, $3, $2)`:                                                                                                          {ws, thread, conv},
		`INSERT INTO threads (id, workspace_id, observation_id) VALUES ($1, $2, gen_random_uuid())`:                                                                                                                         {thread, ws},
		`INSERT INTO conversations (id, workspace_id, subject_kind, visibility) VALUES ($1, $2, 'home', 'shared')`:                                                                                                          {conv, ws},
		`INSERT INTO thread_messages (id, workspace_id, thread_id, body, author_kind, author_id, author_name, run_refusal_code, run_refusal_message) VALUES ($1, $2, $1, 'hi', 'user', $3, 'Ada', 'budget', 'over budget')`: {thread, ws, user},
		`INSERT INTO messages (id, workspace_id, conversation_id, author_kind, author_id, author_name, body) VALUES ($1, $2, $3, 'user', $4, 'Ada', 'hi')`:                                                                  {thread, ws, conv, user},
	})
	if err := db.MigrateTo(t.Context(), d, beforeTheDrop(t)); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT refs #>> '{run_refusal,code}' || '/' || (refs #>> '{run_refusal,message}') FROM messages WHERE id = $1`, thread); got != "budget/over budget" {
		t.Errorf("refusal in refs = %q", got)
	}
}
