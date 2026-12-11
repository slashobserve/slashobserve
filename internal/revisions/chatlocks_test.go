package revisions

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

const deadlockDetected = "40P01"

func TestATurnOnAChatNeverDeadlocksWithItsScopeOrTitleBeingChanged(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada := w.user("Ada", auth.RoleEditor)
	chat := w.start(ada, map[string]any{"prompt": "Why is checkout slow?"})["chat_id"].(string)
	id := pgtype.UUID{Bytes: uuid.MustParse(chat), Valid: true}
	owner := pgtype.UUID{Bytes: uuid.MustParse(ada.ID), Valid: true}

	const rounds, writers = 20, 4
	var failures sync.Map
	run := func(wg *sync.WaitGroup, start <-chan struct{}, fn func(*dbsqlc.Queries) error) {
		defer wg.Done()
		<-start
		if err := w.d.InTx(context.Background(), fn); err != nil {
			failures.Store(err.Error(), err)
		}
	}
	for range rounds {
		var wg sync.WaitGroup
		start := make(chan struct{})
		for range writers {
			wg.Add(3)
			go run(&wg, start, func(q *dbsqlc.Queries) error {
				_, err := takeChat(context.Background(), q, ada, chatChoice{mode: givenChat, id: id}, chatSubject{})
				return err
			})
			go run(&wg, start, func(q *dbsqlc.Queries) error {
				_, err := q.SetChatScope(context.Background(), dbsqlc.SetChatScopeParams{ID: id, OwnerKind: "user", OwnerID: owner, Scope: []byte(`{}`)})
				return err
			})
			go run(&wg, start, func(q *dbsqlc.Queries) error {
				_, err := q.UpdateRunListFields(context.Background(), dbsqlc.UpdateRunListFieldsParams{ID: id, SetTitle: true, Title: pgtype.Text{String: "Renamed", Valid: true}})
				return err
			})
		}
		close(start)
		wg.Wait()
	}
	failures.Range(func(_, v any) bool {
		var pgErr *pgconn.PgError
		if errors.As(v.(error), &pgErr) && pgErr.Code == deadlockDetected {
			t.Errorf("deadlock between a chat turn and a chat edit: %v", v)
		} else {
			t.Errorf("unexpected failure: %v", v)
		}
		return true
	})
}
