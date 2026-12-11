package conversations_test

import (
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
)

func TestADeletedSubjectTakesItsSharedConversationAndKeepsPrivateChats(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	proposal := w.proposal(t, ed, board)
	obs := w.observation(t, ed, w.general, "Cold cache")
	other := w.dashboard(t, ed, w.general, "Payments")

	discussed := func(target string) (conversation, root pgtype.UUID) {
		root = id(t, w.open(t, "ed", `{"target":"`+target+`","body":"Look"}`).Message.ID)
		w.reply(t, "ed", root.String(), `{"body":"Looking"}`)
		w.exec(t, `INSERT INTO message_reactions (workspace_id, message_id, actor_kind, actor_id, actor_name, emoji) VALUES ('00000000-0000-0000-0000-000000000001', $1, 'person', $2, 'ed', '👀')`, root, ed.ID)
		conversation = w.uuid(t, `SELECT conversation_id FROM messages WHERE id = $1`, root)
		w.exec(t, `INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id, read_at) VALUES ('00000000-0000-0000-0000-000000000001', $1, 'read', 'message', $2, now()), ('00000000-0000-0000-0000-000000000001', $1, 'read', 'conversation', $3, now()) ON CONFLICT DO NOTHING`, ed.ID, root, conversation)
		return conversation, root
	}
	onBoard, _ := discussed("dashboard:" + board.String())
	onProposal, _ := discussed("proposal:" + proposal.String())
	onObs, _ := discussed("observation:" + obs.String())
	kept, keptRoot := discussed("dashboard:" + other.String())
	note := w.annotation(t, ed, other)
	_, noteRoot := discussed("annotation:" + note.String())
	private := w.uuid(t, `INSERT INTO chats (workspace_id, owner_kind, owner_id, observation_id) VALUES ('00000000-0000-0000-0000-000000000001', 'user', $1, $2) RETURNING id`, ed.ID, obs)
	w.exec(t, `INSERT INTO conversations (id, workspace_id, subject_kind, observation_id, visibility, owner_kind, owner_id) VALUES ($1, '00000000-0000-0000-0000-000000000001', 'observation', $2, 'private', 'person', $3)`, private, obs, ed.ID)
	w.exec(t, `INSERT INTO messages (workspace_id, conversation_id, author_kind, author_id, author_name, body) VALUES ('00000000-0000-0000-0000-000000000001', $1, 'user', $2, 'ed', 'Why?')`, private, ed.ID)

	if err := w.dash.Delete(ctxAs(t, ed), ed, board); err != nil {
		t.Fatal(err)
	}
	if err := w.obs.Delete(ctxAs(t, ed), ed, obs); err != nil {
		t.Fatal(err)
	}
	if err := w.ann.Delete(ctxAs(t, ed), ed, note); err != nil {
		t.Fatal(err)
	}
	if n := w.count(t, `SELECT count(*) FROM person_state WHERE target_id = $1`, noteRoot); n != 0 {
		t.Errorf("the deleted annotation's read mark = %d, want 0", n)
	}

	gone := []pgtype.UUID{onBoard, onProposal, onObs}
	for _, q := range []string{
		`SELECT count(*) FROM conversations WHERE id = ANY($1::uuid[])`,
		`SELECT count(*) FROM messages WHERE conversation_id = ANY($1::uuid[])`,
		`SELECT count(*) FROM thread_id_map WHERE conversation_id = ANY($1::uuid[])`,
		`SELECT count(*) FROM person_state WHERE target_id = ANY($1::uuid[])`,
	} {
		if n := w.count(t, q, gone); n != 0 {
			t.Errorf("%s = %d, want 0", q, n)
		}
	}
	if n := w.count(t, `SELECT count(*) FROM person_state WHERE kind = 'read' AND user_id = $1`, ed.ID); n != 2 {
		t.Errorf("read marks left = %d, want the kept discussion's 2: %s", n, w.text(t, `SELECT string_agg(target_kind || ' ' || target_id::text, ', ') FROM person_state WHERE kind = 'read'`))
	}
	if n := w.count(t, `SELECT count(*) FROM message_reactions`); n != 1 {
		t.Errorf("reactions left = %d, want the kept discussion's 1", n)
	}
	if n := w.count(t, `SELECT count(*) FROM messages WHERE conversation_id = $1`, kept); n != 2 {
		t.Errorf("the other dashboard's discussion = %d messages, want 2", n)
	}
	if n := w.count(t, `SELECT count(*) FROM messages m JOIN conversations c ON c.id = m.conversation_id WHERE c.id = $1 AND c.observation_id IS NULL`, private); n != 1 {
		t.Errorf("the private chat about the observation = %d messages, want 1", n)
	}
	if n := w.count(t, `SELECT count(*) FROM thread_messages WHERE id = $1`, keptRoot); n != 1 {
		t.Errorf("the kept root's old row = %d", n)
	}
}
