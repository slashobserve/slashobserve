package conversations

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func TestAConversationKeepsTheFirstPageThreadNamedForItAndRefusesAnother(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	q := d.DB.Queries()
	conversation := pgtype.UUID{Bytes: uuid.New(), Valid: true}
	first, other := pgtype.UUID{Bytes: uuid.New(), Valid: true}, pgtype.UUID{Bytes: uuid.New(), Valid: true}
	d.Exec(t, `INSERT INTO conversations (id, subject_kind, visibility) VALUES ($1, 'home', 'shared')`, conversation)

	if err := namePageThread(t.Context(), q, first, conversation); err != nil {
		t.Fatal(err)
	}
	if err := namePageThread(t.Context(), q, first, conversation); err != nil {
		t.Errorf("naming the same page thread again = %v, want nil", err)
	}
	if err := namePageThread(t.Context(), q, other, conversation); err == nil {
		t.Error("naming a second page thread for the conversation succeeded")
	}
}
