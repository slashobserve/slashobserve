package db_test

import (
	"strings"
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
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT refs #>> '{run_refusal,code}' || '/' || (refs #>> '{run_refusal,message}') FROM messages WHERE id = $1`, thread); got != "budget/over budget" {
		t.Errorf("refusal in refs = %q", got)
	}
}

func TestTheMirrorRulesNameWhereThreadsAndMessagesDisagree(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	ws, conv, thread, reply, user := workspace.DefaultID, uuid.New(), uuid.New(), uuid.New(), uuid.New()
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO conversations (id, workspace_id, subject_kind, visibility) VALUES ($1, $2, 'home', 'shared')`:                                                                                                   {conv, ws},
		`INSERT INTO threads (id, workspace_id, observation_id) VALUES ($1, $2, gen_random_uuid())`:                                                                                                                  {thread, ws},
		`INSERT INTO thread_messages (id, workspace_id, thread_id, body, author_kind, author_id, author_name, run_refusal_code, run_refusal_message) VALUES ($1, $2, $1, 'hi', 'user', $3, 'Ada', 'budget', 'over')`: {thread, ws, user},
		`INSERT INTO messages (id, workspace_id, conversation_id, author_kind, author_id, author_name, body) VALUES ($1, $2, $3, 'user', $4, 'Ada', 'hi')`:                                                           {thread, ws, conv, user},
		`INSERT INTO messages (id, workspace_id, conversation_id, thread_id, author_kind, author_id, author_name, body) VALUES ($1, $2, $3, $4, 'user', $5, 'Ada', 'later')`:                                         {reply, ws, conv, thread, user},
	})
	got := schemaProblems(t, raw)
	for _, want := range []string{
		"threads without a thread_id_map row",
		"messages of a shared conversation that no thread_messages row mirrors",
		"thread_messages whose run refusal differs from the run_refusal of their message",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the problems lack %q:\n%s", want, got)
		}
	}
}
