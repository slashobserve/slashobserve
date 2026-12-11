package conversations_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/conversations"
)

func (w *world) readAgentChatsAsTheirOwnersAdminsAndObservationReaders(t *testing.T) {
	t.Helper()
	w.svc.ReadAgentChatsWith(func(ctx context.Context, by auth.Principal, agent pgtype.UUID) (conversations.Place, error) {
		if by.Role == auth.RoleAdmin || w.text(t, `SELECT owner_id::text FROM agents WHERE id = $1`, agent) == by.ID {
			return conversations.Place{}, nil
		}
		observation := w.uuid(t, `SELECT observation_id FROM agents WHERE id = $1`, agent)
		placed, err := w.obs.Access(ctx, by, observation)
		if err != nil || !placed.Abilities.View {
			return conversations.Place{}, conversations.ErrNotFound
		}
		return conversations.Place{}, nil
	})
}

func (w *world) sharedMessage(t *testing.T, chat pgtype.UUID, author auth.Principal, body string) {
	t.Helper()
	w.exec(t, `INSERT INTO messages (workspace_id, conversation_id, author_kind, author_id, author_name, body) VALUES (`+workspaceLiteral+`, $1, 'user', $2, $3, $4)`, chat, id(t, author.ID), author.Name, body)
}

func TestASharedChatReadsAsMessagesForWhoeverReadsItsSubjectAndNobodyElse(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	w.readAgentChatsAsTheirOwnersAdminsAndObservationReaders(t)
	ada := w.user(t, "Ada", auth.RoleEditor, "sre")
	w.user(t, "Bob", auth.RoleEditor)
	w.user(t, "Root", auth.RoleAdmin)
	secret := w.restricted(t, "Secret", "sre")
	board := w.dashboard(t, ada, secret, "Checkout")
	first := w.open(t, "Ada", `{"target":"dashboard:`+board.String()+`","body":"Looks off"}`)
	root := w.uuid(t, `SELECT message_id FROM thread_id_map WHERE thread_id = $1`, id(t, first.Thread.ID))
	dashboardChat := w.uuid(t, `SELECT conversation_id FROM messages WHERE id = $1`, root)

	_, agentChat := w.savedAgent(t, "Watcher", ada, w.observation(t, ada, secret, "Watcher"))
	w.sharedMessage(t, agentChat, ada, "What moved overnight?")

	for name, chat := range map[string]pgtype.UUID{"a dashboard's chat": dashboardChat, "a saved agent's chat": agentChat} {
		path := "/api/v1/chats/" + chat.String() + "/messages"
		read := decode[chatMessagesBody](t, w.api.do(t, "Ada", http.MethodGet, path, ""))
		if read.ChatID != chat.String() || read.ReadOnly || read.TotalCount != 1 || len(read.Messages) != 1 {
			t.Errorf("Ada reads %s as %+v", name, read)
		}
		if got := decode[chatMessagesBody](t, w.api.do(t, "Root", http.MethodGet, path, "")); got.ReadOnly || len(got.Messages) != 1 {
			t.Errorf("an Admin reads %s as %+v", name, got)
		}
		wantError(t, w.api.do(t, "Bob", http.MethodGet, path, ""), http.StatusNotFound, "not_found", "")
	}
	if got := decode[chatMessagesBody](t, w.api.do(t, "Ada", http.MethodGet, "/api/v1/chats/"+agentChat.String()+"/messages", "")); got.Messages[0].Body != "What moved overnight?" {
		t.Errorf("the agent chat's message = %+v", got.Messages[0])
	}
}

func TestAPrivateChatOfSomeoneElseStaysClosedToANonAdminEvenWithItsSubjectReadable(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	w.readAgentChatsAsTheirOwnersAdminsAndObservationReaders(t)
	ada := w.user(t, "Ada", auth.RoleEditor)
	w.user(t, "Grace", auth.RoleEditor)
	_, agentChat := w.savedAgent(t, "Watcher", ada, w.observation(t, ada, w.general, "Watcher"))
	private := w.uuid(t, `INSERT INTO conversations (workspace_id, subject_kind, agent_id, visibility, owner_kind, owner_id) VALUES (`+workspaceLiteral+`, 'agent', (SELECT agent_id FROM conversations WHERE id = $1), 'private', 'person', $2) RETURNING id`, agentChat, id(t, ada.ID))

	wantError(t, w.api.do(t, "Grace", http.MethodGet, "/api/v1/chats/"+private.String()+"/messages", ""), http.StatusNotFound, "not_found", "")
}
