package db_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

type inboxMessages struct {
	t      *testing.T
	raw    *dbtest.Database
	reader uuid.UUID
	other  uuid.UUID
}

func (m inboxMessages) conversation() uuid.UUID {
	id := uuid.New()
	execWithoutKeys(m.t, m.raw, map[string][]any{
		`INSERT INTO conversations (id, workspace_id, subject_kind, visibility) VALUES ($1, $2, 'home', 'shared')`: {id, workspace.DefaultID},
	})
	return id
}

func (m inboxMessages) message(conversation uuid.UUID, thread any, author uuid.UUID, minutesAgo int, run any) uuid.UUID {
	id := uuid.New()
	execWithoutKeys(m.t, m.raw, map[string][]any{
		`INSERT INTO messages (id, workspace_id, conversation_id, thread_id, run_id, kind, author_kind, author_id, author_name, body, created_at)
		 VALUES ($1, $2, $3, $4, $5, CASE WHEN $5::uuid IS NULL THEN 'message' ELSE 'run' END, 'user', $6, 'Someone', 'hi', now() - make_interval(mins => $7))`: {id, workspace.DefaultID, conversation, thread, run, author, minutesAgo},
	})
	return id
}

func (m inboxMessages) thread(id, conversation uuid.UUID, root any) {
	execWithoutKeys(m.t, m.raw, map[string][]any{
		`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($1, $2, $3, $4)`: {workspace.DefaultID, id, conversation, root},
	})
}

func (m inboxMessages) run(state string) uuid.UUID {
	id := uuid.New()
	execWithoutKeys(m.t, m.raw, map[string][]any{
		`INSERT INTO runs (id, workspace_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin, state)
		 VALUES ($1, $2, 'ask', 'ask', 'user', $3, 'Reader', 'person', $4)`: {id, workspace.DefaultID, m.reader, state},
	})
	return id
}

func (m inboxMessages) replied(thread, message uuid.UUID) int64 {
	return rawScalar[int64](m.t, m.raw, `INSERT INTO activity (workspace_id, type, target_kind, target_id, actor_kind, actor_id, actor_name, data)
		VALUES ($1, 'thread.replied', 'thread', $2, 'user', $3, 'Other', jsonb_build_object('message_id', $4::text)) RETURNING seq`, workspace.DefaultID, thread, m.other, message.String())
}

func (m inboxMessages) reason(seq int64) string {
	return rawScalar[string](m.t, m.raw, `SELECT coalesce(inbox_reason(a, $2::uuid, '{}', 'repair'), 'none') FROM activity a WHERE seq = $1`, seq, m.reader)
}

func (m inboxMessages) superseded(seq int64) bool {
	return rawScalar[bool](m.t, m.raw, `SELECT inbox_superseded(a, $2::uuid) FROM activity a WHERE seq = $1`, seq, m.reader)
}

func TestAReplyReachesTheInboxOfWhoeverSpokeEarlierInTheSameThread(t *testing.T) {
	t.Parallel()
	m := inboxMessages{t: t, raw: dbtest.New(t), reader: uuid.New(), other: uuid.New()}
	conv, otherConv := m.conversation(), m.conversation()

	anchored, anchoredRoot := uuid.New(), m.message(conv, nil, m.reader, 10, nil)
	m.thread(anchored, conv, anchoredRoot)
	anchoredReply := m.message(conv, anchoredRoot, m.other, 5, nil)

	page := uuid.New()
	m.message(conv, nil, m.reader, 20, nil)
	m.thread(page, conv, nil)
	pageReply := m.message(conv, nil, m.other, 3, nil)

	strangers, strangersRoot := uuid.New(), m.message(conv, nil, m.other, 9, nil)
	m.thread(strangers, conv, strangersRoot)
	strangersReply := m.message(conv, strangersRoot, m.other, 2, nil)

	pageOnly := uuid.New()
	m.message(otherConv, nil, m.other, 30, nil)
	m.thread(pageOnly, otherConv, nil)
	ownRoot, ownRootThread := m.message(otherConv, nil, m.reader, 25, nil), uuid.New()
	m.thread(ownRootThread, otherConv, ownRoot)
	pageOnlyReply := m.message(otherConv, nil, m.other, 1, nil)

	for name, c := range map[string]struct {
		thread, message uuid.UUID
		want            string
	}{
		"a thread whose id is not its root message, the reader wrote the root":  {anchored, anchoredReply, "reply"},
		"a page thread the reader spoke in earlier":                             {page, pageReply, "reply"},
		"a thread of the same conversation the reader never spoke in":           {strangers, strangersReply, "none"},
		"a page thread where the reader only started an anchored thread beside": {pageOnly, pageOnlyReply, "none"},
	} {
		if got := m.reason(m.replied(c.thread, c.message)); got != c.want {
			t.Errorf("%s: reason = %s, want %s", name, got, c.want)
		}
	}
}

func TestAReplyThatReportsAFailedRunSupersedesItsInboxItemOnlyForTheRunsRequester(t *testing.T) {
	t.Parallel()
	m := inboxMessages{t: t, raw: dbtest.New(t), reader: uuid.New(), other: uuid.New()}
	conv := m.conversation()
	thread, root := uuid.New(), m.message(conv, nil, m.reader, 10, nil)
	m.thread(thread, conv, root)

	failed, succeeded := m.run("failed"), m.run("succeeded")
	for name, c := range map[string]struct {
		run  any
		want bool
	}{
		"a failed run's reply":    {failed, true},
		"a succeeded run's reply": {succeeded, false},
		"a reply no run wrote":    {nil, false},
	} {
		reply := m.message(conv, root, m.other, 1, c.run)
		if got := m.superseded(m.replied(thread, reply)); got != c.want {
			t.Errorf("%s: superseded = %v, want %v", name, got, c.want)
		}
	}

	retry := m.run("failed")
	execWithoutKeys(t, m.raw, map[string][]any{`UPDATE runs SET continues_id = $1 WHERE id = $2`: {failed, retry}})
	reply := m.message(conv, root, m.other, 1, failed)
	if got := m.superseded(m.replied(thread, reply)); got {
		t.Error("a failed run that a later run continues still supersedes its reply")
	}
}
