package subject_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/conversations/subject"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func TestADeletedSubjectForgetsItsThreadsInItsConversation(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		start func(*dbsqlc.Queries) (subject.Deletion, error)
		kind  subject.Kind
		id    pgtype.UUID
		want  string
	}{
		{"a dashboard keeps its messages", func(q *dbsqlc.Queries) (subject.Deletion, error) {
			return subject.Deleting(t.Context(), q, subject.Dashboard, id(1))
		}, subject.Dashboard, id(1), "-- name: DeleteMapOfDeletedThreads"},
		{"an annotation drops its messages", func(q *dbsqlc.Queries) (subject.Deletion, error) {
			return subject.DeletingAnnotation(t.Context(), q, id(1))
		}, subject.Dashboard, id(1), "-- name: DeleteMessagesOfDeletedThreads"},
		{"an annotation off any dashboard is Home's", func(q *dbsqlc.Queries) (subject.Deletion, error) {
			return subject.DeletingAnnotation(t.Context(), q, pgtype.UUID{})
		}, subject.Home, pgtype.UUID{}, "-- name: DeleteMessagesOfDeletedThreads"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := &recorder{}
			q := dbsqlc.New(r)
			d, err := tc.start(q)
			if err != nil {
				t.Fatal(err)
			}
			if err := d.Done(t.Context(), q); err != nil {
				t.Fatal(err)
			}
			if len(r.args) != 1 || r.args[0][0] != string(tc.kind) || r.args[0][1] != tc.id {
				t.Errorf("looked up %v, want %s %v", r.args, tc.kind, tc.id)
			}
			if len(r.execs) != 1 || !strings.HasPrefix(r.execs[0], tc.want) {
				t.Errorf("ran %q, want %s", r.execs, tc.want)
			}
		})
	}
}

func TestASubjectWithNoConversationHasNothingToForget(t *testing.T) {
	t.Parallel()
	r := &recorder{missing: "conversations"}
	q := dbsqlc.New(r)
	d, err := subject.Deleting(t.Context(), q, subject.Observation, id(1))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Done(t.Context(), q); err != nil || len(r.execs) != 0 {
		t.Errorf("done = %v, ran %q", err, r.execs)
	}
}

func TestADeletionReportsAFailedReadOrWrite(t *testing.T) {
	t.Parallel()
	if _, err := subject.Deleting(t.Context(), dbsqlc.New(&recorder{broken: true}), subject.Dashboard, id(1)); err == nil {
		t.Error("a failed read was not reported")
	}
	r := &recorder{execFails: true}
	q := dbsqlc.New(r)
	d, err := subject.Deleting(t.Context(), q, subject.Dashboard, id(1))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Done(t.Context(), q); err == nil {
		t.Error("a failed write was not reported")
	}
}
