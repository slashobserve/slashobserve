package db_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestAMessageNamesTheOldThreadItsRootOrRepliesOrPageBelongTo(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	ws, conv, user := workspace.DefaultID, uuid.New(), uuid.New()
	root, reply, pageThread, pageFirst, pageNext, stray := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	other := uuid.New()
	insert := func(id uuid.UUID, conversation uuid.UUID, thread any) []any {
		return []any{id, ws, conversation, thread, user}
	}
	const message = `INSERT INTO messages (id, workspace_id, conversation_id, thread_id, author_kind, author_id, author_name, body) VALUES ($1, $2, $3, $4, 'user', $5, 'Ada', 'hi')`
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO conversations (id, workspace_id, subject_kind, visibility) VALUES ($1, $2, 'home', 'shared')`:  {conv, ws},
		`INSERT INTO conversations (id, workspace_id, subject_kind, visibility) VALUES ($1, $2, 'home', 'private')`: {other, ws},
		message + ` /* root */`:  insert(root, conv, nil),
		message + ` /* reply */`: insert(reply, conv, root),
		`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($3, $1, $2, $1)`: {root, conv, ws},
	})
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO conversations (id, workspace_id, subject_kind, visibility) VALUES ($1, $2, 'home', 'shared')`: {pageThread, ws},
		message + ` /* page first */`: insert(pageFirst, pageThread, nil),
		message + ` /* page next */`:  insert(pageNext, pageThread, nil),
		`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($3, $1, $2, NULL)`: {pageFirst, pageThread, ws},
		message + ` /* stray */`: insert(stray, other, nil),
	})
	for name, c := range map[string]struct {
		id   uuid.UUID
		want string
	}{
		"a root is its own thread":                   {root, root.String()},
		"a reply is in its root's thread":            {reply, root.String()},
		"the first message of a page thread":         {pageFirst, pageFirst.String()},
		"a later message of a page thread":           {pageNext, pageFirst.String()},
		"a message of a conversation with no thread": {stray, ""},
	} {
		got := rawScalar[string](t, raw, `SELECT coalesce(message_thread_id(id, conversation_id, thread_id)::text, '') FROM messages WHERE id = $1`, c.id)
		if got != c.want {
			t.Errorf("%s: thread = %q, want %q", name, got, c.want)
		}
	}
}
