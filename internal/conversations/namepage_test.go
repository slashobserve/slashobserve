package conversations

import (
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestAConversationKeepsTheFirstPageThreadNamedForItAndRefusesAnother(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	q := d.Queries()
	conversation := pgtype.UUID{Bytes: uuid.New(), Valid: true}
	first, other := pgtype.UUID{Bytes: uuid.New(), Valid: true}, pgtype.UUID{Bytes: uuid.New(), Valid: true}
	if _, err := d.SQLDB(t).ExecContext(t.Context(), `INSERT INTO conversations (id, workspace_id, subject_kind, visibility) VALUES ($1, $2, 'home', 'shared')`, conversation, workspace.DefaultID); err != nil {
		t.Fatal(err)
	}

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
