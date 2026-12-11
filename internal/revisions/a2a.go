package revisions

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/httpapi"
)

const runOriginA2A = "a2a"

var ErrNotA2ATask = errors.New("no such A2A task of the caller")

type a2aTaskKey struct{}

func WithA2ATask(ctx context.Context) context.Context {
	return context.WithValue(ctx, a2aTaskKey{}, true)
}

func a2aTask(ctx context.Context) bool {
	on, _ := ctx.Value(a2aTaskKey{}).(bool)
	return on
}

type A2AQuery struct {
	ThreadID pgtype.UUID
	States   []string
	After    time.Time
	Limit    int
	Cursor   string
}

type A2APage struct {
	Runs  []Run
	Total int
	Next  string
}

func (s *Service) GetA2ATask(ctx context.Context, by auth.Principal, id pgtype.UUID) (Run, error) {
	row, err := s.GetByID(ctx, id)
	if errors.Is(err, ErrRequestNotFound) || err == nil && (row.RunOrigin != runOriginA2A || !isRequester(row, by)) {
		return Run{}, ErrNotA2ATask
	}
	return row, err
}

func (s *Service) CancelA2ATask(ctx context.Context, by auth.Principal, id pgtype.UUID) (Run, error) {
	if _, err := s.GetA2ATask(ctx, by, id); err != nil {
		return Run{}, err
	}
	return s.Cancel(ctx, id, by)
}

func (s *Service) ListA2ATasks(ctx context.Context, by auth.Principal, in A2AQuery) (A2APage, error) {
	requester, err := db.ParseUUID(by.ID)
	if err != nil {
		return A2APage{}, ErrNotA2ATask
	}
	cursor, ok := httpapi.DecodeTimeCursor(in.Cursor)
	if !ok {
		return A2APage{}, refused("the page token is not one this server gave")
	}
	var after pgtype.Timestamptz
	if !in.After.IsZero() {
		after = pgtype.Timestamptz{Time: in.After, Valid: true}
	}
	var states []string
	if len(in.States) > 0 {
		states = in.States
	}
	list := dbsqlc.ListA2ARunsParams{
		RequestedByKind: string(by.Kind), RequestedByID: requester, ThreadID: in.ThreadID, States: states, After: after,
		RowLimit: int32(min(max(in.Limit, 1), 100)) + 1,
	}
	if cursor != nil {
		list.CursorCreatedAt, list.CursorID = pgtype.Timestamptz{Time: cursor.Time, Valid: true}, cursor.ID
	}
	var page A2APage
	err = s.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		ids, err := q.ListA2ARuns(ctx, list)
		if err != nil {
			return fmt.Errorf("list A2A tasks: %w", err)
		}
		total, err := q.CountA2ARuns(ctx, dbsqlc.CountA2ARunsParams{
			RequestedByKind: list.RequestedByKind, RequestedByID: requester, ThreadID: in.ThreadID, States: states, After: after,
		})
		if err != nil {
			return fmt.Errorf("count A2A tasks: %w", err)
		}
		more := len(ids) == int(list.RowLimit)
		if more {
			ids = ids[:len(ids)-1]
		}
		runs, err := getRuns(ctx, q, ids)
		if err != nil {
			return err
		}
		page = A2APage{Runs: newestFirst(runs), Total: int(total)}
		if more && len(page.Runs) > 0 {
			last := page.Runs[len(page.Runs)-1]
			page.Next = httpapi.EncodeTimeCursor(last.CreatedAt.Time, last.ID.String())
		}
		return nil
	})
	return page, err
}

func newestFirst(runs []Run) []Run {
	out := make([]Run, len(runs))
	for i, run := range runs {
		out[len(runs)-1-i] = run
	}
	return out
}
