package subject_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/conversations/subject"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

type recorder struct {
	statements []string
	args       [][]any
	execs      []string
	missing    string
	broken     bool
	execFails  bool
	page       bool
}

func (r *recorder) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	r.execs = append(r.execs, sql)
	if r.execFails {
		return pgconn.CommandTag{}, errors.New("connection reset")
	}
	return pgconn.CommandTag{}, nil
}

func (r *recorder) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("no queries expected")
}

func (r *recorder) QueryRow(_ context.Context, sql string, args ...any) pgx.Row {
	r.statements = append(r.statements, sql)
	r.args = append(r.args, args)
	return row{missing: r.missing != "" && strings.Contains(sql, r.missing), broken: r.broken, page: r.page && strings.Contains(sql, "FROM thread_id_map")}
}

type row struct{ missing, broken, page bool }

func (r row) Scan(dest ...any) error {
	if r.broken {
		return errors.New("connection reset")
	}
	if r.missing {
		return pgx.ErrNoRows
	}
	for i, d := range dest {
		if u, ok := d.(*pgtype.UUID); ok && (!r.page || i == 0) {
			*u = id(9)
		}
	}
	return nil
}

func id(b byte) pgtype.UUID { return pgtype.UUID{Bytes: [16]byte{b}, Valid: true} }

func locked(r *recorder) []string {
	out := make([]string, len(r.statements))
	for i, sql := range r.statements {
		_, afterFrom, _ := strings.Cut(sql, "FROM ")
		table := strings.Fields(afterFrom)[0]
		out[i] = table
		if _, clause, ok := strings.Cut(sql, "FOR "); ok {
			out[i] += ":FOR " + strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(clause), ";"))
		}
	}
	return out
}

func TestLocksTakeSubjectThenChatThenThread(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		place subject.Place
		mode  subject.Mode
		want  []string
		page  bool
	}{
		{"an observation thread", subject.Place{Kind: subject.Observation, ID: id(1), Thread: id(3)}, subject.Shared, []string{"observations:FOR KEY SHARE", "thread_id_map", "messages:FOR NO KEY UPDATE", "thread_roots"}, false},
		{"a dashboard annotation thread", subject.Place{Kind: subject.Annotation, ID: id(1), Dashboard: id(2), Thread: id(3)}, subject.Shared, []string{"dashboards:FOR KEY SHARE", "annotations:FOR KEY SHARE", "thread_id_map", "messages:FOR NO KEY UPDATE", "thread_roots"}, false},
		{"a proposal thread", subject.Place{Kind: subject.Proposal, ID: id(1), Dashboard: id(2), Thread: id(3)}, subject.Shared, []string{"dashboards:FOR KEY SHARE", "proposals:FOR KEY SHARE", "thread_id_map", "messages:FOR NO KEY UPDATE", "thread_roots"}, false},
		{"a dashboard chat", subject.Place{Kind: subject.Dashboard, ID: id(2), Conversation: id(4)}, subject.Shared, []string{"dashboards:FOR KEY SHARE", "conversations:FOR NO KEY UPDATE"}, false},
		{"an observation chat", subject.Place{Kind: subject.Observation, ID: id(1), Conversation: id(4)}, subject.Run, []string{"observations:FOR UPDATE", "conversations:FOR NO KEY UPDATE"}, false},
		{"everything at once", subject.Place{Kind: subject.Observation, ID: id(1), Dashboard: id(2), Conversation: id(4), Thread: id(3)}, subject.Run, []string{"dashboards:FOR KEY SHARE", "observations:FOR UPDATE", "conversations:FOR NO KEY UPDATE", "thread_id_map", "messages:FOR NO KEY UPDATE", "thread_roots"}, false},
		{"a Home chat", subject.Place{Conversation: id(4)}, subject.Shared, []string{"conversations:FOR NO KEY UPDATE"}, false},
		{"an observation's page discussion", subject.Place{Kind: subject.Observation, ID: id(1), Thread: id(3)}, subject.Shared, []string{"observations:FOR KEY SHARE", "thread_id_map", "conversations:FOR NO KEY UPDATE", "thread_roots"}, true},
		{"an observation's page discussion in its locked chat", subject.Place{Kind: subject.Observation, ID: id(1), Conversation: id(9), Thread: id(3)}, subject.Shared, []string{"observations:FOR KEY SHARE", "conversations:FOR NO KEY UPDATE", "thread_id_map", "thread_roots"}, true},
	} {
		r := &recorder{page: tc.page}
		if _, err := subject.Lock(t.Context(), dbsqlc.New(r), tc.place, tc.mode); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if got := locked(r); !slices.Equal(got, tc.want) {
			t.Errorf("%s locked %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestALockedReplySubjectIsSkippedAndAGoneOneIsReported(t *testing.T) {
	t.Parallel()
	r := &recorder{}
	if _, err := subject.Lock(t.Context(), dbsqlc.New(r), subject.Place{Kind: subject.Dashboard, ID: id(2)}, subject.SkipLocked); err != nil || !strings.Contains(r.statements[0], "SKIP LOCKED") {
		t.Errorf("dashboard = %v, %v", r.statements, err)
	}
	r = &recorder{missing: "SKIP LOCKED"}
	if _, err := subject.Lock(t.Context(), dbsqlc.New(r), subject.Place{Kind: subject.Observation, ID: id(1)}, subject.SkipLocked); !errors.Is(err, subject.ErrUnavailable) {
		t.Errorf("a locked observation = %v", err)
	}
	if _, err := subject.Lock(t.Context(), dbsqlc.New(&recorder{}), subject.Place{Kind: subject.Annotation, ID: id(1)}, subject.SkipLocked); !errors.Is(err, subject.ErrUnavailable) {
		t.Errorf("an annotation = %v", err)
	}
	for _, from := range []string{"dashboards", "annotations", "conversations"} {
		r = &recorder{missing: "FROM " + from}
		place := subject.Place{Kind: subject.Annotation, ID: id(1), Dashboard: id(2), Conversation: id(4), Thread: id(3)}
		if _, err := subject.Lock(t.Context(), dbsqlc.New(r), place, subject.Shared); !errors.Is(err, subject.ErrNotFound) {
			t.Errorf("%s gone = %v", from, err)
		}
	}
	for _, from := range []string{"thread_id_map", "messages", "thread_roots"} {
		r = &recorder{missing: "FROM " + from}
		_, err := subject.Lock(t.Context(), dbsqlc.New(r), subject.Place{Kind: subject.Dashboard, ID: id(2), Thread: id(3)}, subject.Shared)
		if !errors.Is(err, pgx.ErrNoRows) || errors.Is(err, subject.ErrNotFound) {
			t.Errorf("a gone thread at %s = %v", from, err)
		}
	}
}

func TestALockThatFailsForAnyOtherReasonKeepsItsCause(t *testing.T) {
	t.Parallel()
	for _, mode := range []subject.Mode{subject.Shared, subject.SkipLocked} {
		_, err := subject.Lock(t.Context(), dbsqlc.New(&recorder{broken: true}), subject.Place{Kind: subject.Dashboard, ID: id(2)}, mode)
		if err == nil || errors.Is(err, subject.ErrNotFound) || errors.Is(err, subject.ErrUnavailable) || !strings.Contains(err.Error(), "connection reset") {
			t.Errorf("mode %d = %v", mode, err)
		}
	}
	_, err := subject.Lock(t.Context(), dbsqlc.New(&recorder{broken: true}), subject.Place{Thread: id(3)}, subject.Shared)
	if err == nil || !strings.Contains(err.Error(), "connection reset") {
		t.Errorf("thread = %v", err)
	}
}
