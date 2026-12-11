package studio

import "testing"

func TestASavedAgentNamesItsOneSharedChat(t *testing.T) {
	e := newEnv(t)
	created := e.create("Ed", basic("Checkout"))
	chat, err := e.d.DB.Queries().GetAgentConversation(t.Context(), e.id(created))
	if err != nil {
		t.Fatal(err)
	}

	got, err := e.service.Get(t.Context(), e.people["Ed"], e.id(created))
	if err != nil {
		t.Fatal(err)
	}
	if got.ChatID != chat.String() {
		t.Errorf("chat id = %q, want %q", got.ChatID, chat)
	}
	if sent := JSONOf(got).ChatID; sent == nil || *sent != chat.String() {
		t.Errorf("chat_id on the wire = %v", sent)
	}
	if bare := JSONOf(Agent{}).ChatID; bare != nil {
		t.Errorf("an agent with no chat sends chat_id %q, want null", *bare)
	}
}
