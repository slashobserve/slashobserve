package threads_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/findings"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/threads"
)

func (w *world) ended(t *testing.T, run pgtype.UUID) {
	t.Helper()
	err := w.db.InTx(t.Context(), func(q *dbsqlc.Queries) error {
		row, err := revisions.RunResult(q.GetAgentRequestByID(t.Context(), run))
		if err != nil {
			return err
		}
		return threads.NewRuns().RunEnded(t.Context(), q, row)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (w *world) asked(t *testing.T, as string, board pgtype.UUID, body string) (thread string, run pgtype.UUID) {
	t.Helper()
	got := w.open(t, as, `{"target":"dashboard:`+board.String()+`","body":"`+body+`"}`)
	if got.Message.Run == nil {
		t.Fatalf("no run: %+v", got.Message)
	}
	return got.Thread.ID, id(t, got.Message.Run.ID)
}

func TestAMentionRunPostsOneServerWrittenReplyThatSaysHowItEnded(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	w.saveVersion(t, ed, board, 1, "note", "other")

	for _, tc := range []struct {
		name, set, want string
		failed          bool
	}{
		{"a saved version", `state = 'succeeded', status = 'succeeded', result_kind = 'version', result_version = 2`, "Saved version 2 of this dashboard.", false},
		{"a proposal that is gone", `state = 'succeeded', status = 'succeeded', result_kind = 'proposal'`, "Opened a proposal.", false},
		{"an answer that was not saved", `state = 'succeeded', status = 'succeeded', result_kind = 'observation'`, "The run finished.", false},
		{"nothing to show", `state = 'succeeded', status = 'succeeded', result_kind = 'none'`, "The run finished.", false},
		{"a cancel", `state = 'canceled', status = 'failed', failure_code = 'canceled'`, "The run was stopped before it finished.", false},
		{"no agent claimed it", `state = 'failed', status = 'failed', failure_code = 'agent_unavailable'`, "No agent picked this up within 10 minutes.", true},
		{"the agent gave up", `state = 'failed', status = 'failed', failure_code = 'agent_failed', error = 'model text that is never shown'`, "The run failed: the agent reported that it could not finish.", true},
		{"a stated reason", `state = 'failed', status = 'failed', failure_code = 'internal', error = '  the query timed out...  '`, "The run failed: the query timed out...", true},
		{"a reason with a stop", `state = 'failed', status = 'failed', failure_code = 'internal', error = 'too slow.'`, "The run failed: too slow.", true},
		{"no reason", `state = 'failed', status = 'failed', failure_code = 'internal'`, "The run failed: the run did not finish.", true},
		// Last: its reply holds a restricted answer on the dashboard, so every later ask there inherits read_restricted.
		{"an answer only Admins may read", `state = 'succeeded', status = 'succeeded', result_kind = 'none', read_restricted = true`, "The run ended. Its answer read data only Admins can query, such as the audit trail, and people who are not Admins read this thread, so it is not shown here; only whoever asked and Admins read it, in the run.", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			thread, run := w.asked(t, "ed", board, "@observe "+tc.name)
			w.exec(t, `UPDATE agent_requests SET `+tc.set+`, finished_at = now() WHERE id = $1`, run)

			w.ended(t, run)
			w.ended(t, run)

			got := w.text(t, `SELECT string_agg(concat_ws('|', body, run_failed), ',') FROM thread_messages WHERE thread_id = $1 AND run_id = $2`, thread, run)
			if want := tc.want + map[bool]string{true: "|t", false: "|f"}[tc.failed]; got != want {
				t.Errorf("reply = %q, want %q", got, want)
			}
			if n := w.count(t, `SELECT count(*) FROM agent_requests WHERE id = $1 AND thread_replied_at IS NOT NULL`, run); n != 1 {
				t.Errorf("the run is not marked replied")
			}
		})
	}
}

func TestARunReplyIsWrittenByItsAgentAndNeverReopensAResolvedThread(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	thread, run := w.asked(t, "ed", board, "@observe why")
	wantStatus(t, w.api.do(t, "ed", "POST", "/api/v1/threads/"+thread+"/resolve", ""), http.StatusOK)
	w.exec(t, `UPDATE agent_requests SET state = 'canceled', status = 'failed', failure_code = 'canceled' WHERE id = $1`, run)

	w.ended(t, run)

	p := w.list(t, "ed", "target=dashboard:"+board.String())
	if len(p.Messages) != 2 || !strings.Contains(string(p.Threads[0]), `"status":"resolved"`) {
		t.Fatalf("page = %+v %s", p.Messages, p.Threads[0])
	}
	reply := p.Messages[1]
	if reply.Actor.RunID == nil || *reply.Actor.RunID != run.String() || reply.CanEdit || reply.CanDelete != false {
		t.Errorf("builtin reply = %+v", reply)
	}
	if n := w.count(t, `SELECT count(*) FROM activity WHERE type = 'thread.replied' AND target_id = $1`, thread); n != 1 {
		t.Errorf("thread.replied = %d", n)
	}
	wantError(t, w.api.do(t, "ed", "PATCH", "/api/v1/messages/"+reply.ID, `{"body":"edited"}`), http.StatusForbidden, "not_author", "")
	w.user(t, "ad", auth.RoleAdmin)
	wantStatus(t, w.api.do(t, "ad", "DELETE", "/api/v1/messages/"+reply.ID, ""), http.StatusNoContent)

	w2 := newWorld(t, false)
	ed2 := w2.user(t, "ed", auth.RoleEditor)
	board2 := w2.dashboard(t, ed2, w2.general, "Checkout")
	pager := w2.runner(t, "pager")
	thread2, run2 := w2.asked(t, "ed", board2, "@[P](service_account:"+pager.String()+") look")
	w2.exec(t, `UPDATE agent_requests SET state = 'succeeded', status = 'succeeded', result_kind = 'none' WHERE id = $1`, run2)
	w2.ended(t, run2)
	if got := w2.text(t, `SELECT concat_ws('|', author_kind, author_name, author_id::text) FROM thread_messages WHERE thread_id = $1 AND run_id IS NOT NULL`, thread2); got != "service_account|pager|"+pager.String() {
		t.Errorf("service account reply author = %q", got)
	}
	p2 := w2.list(t, "ed", "target=dashboard:"+board2.String())
	if p2.Messages[1].Actor.RunID != nil {
		t.Errorf("an outside agent's reply exposes its run: %+v", p2.Messages[1].Actor)
	}
}

func TestARunWithoutAThreadOrWhoseThreadIsGoneRepliesNowhere(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	plain := w.uuid(t, `INSERT INTO agent_requests (workspace_id, dashboard_id, prompt, base_version, requested_by_kind, requested_by_id, requested_by_name, intent, state, status)
		VALUES ('00000000-0000-0000-0000-000000000001', $1, 'x', 1, 'user', $2, 'ed', 'apply', 'queued', 'queued') RETURNING id`, board, ed.ID)
	w.exec(t, `UPDATE agent_requests SET state = 'canceled', status = 'failed', failure_code = 'canceled' WHERE id = $1`, plain)
	w.ended(t, plain)

	thread, run := w.asked(t, "ed", board, "@observe why")
	w.exec(t, `UPDATE agent_requests SET state = 'canceled', status = 'failed', failure_code = 'canceled' WHERE id = $1`, run)
	wantStatus(t, w.api.do(t, "ed", "DELETE", "/api/v1/messages/"+thread, ""), http.StatusNoContent)
	w.ended(t, run)

	if n := w.count(t, `SELECT count(*) FROM thread_messages`); n != 0 {
		t.Errorf("messages = %d, want none", n)
	}
}

func TestAnAnsweredRunShowsItsAnswerToTheReadersTheRunReadShowsItTo(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	w.user(t, "co", auth.RoleCommenter)
	board := w.dashboard(t, ed, w.general, "Checkout")
	thread, run := w.asked(t, "ed", board, "@observe why")
	w.exec(t, `UPDATE agent_requests SET state = 'succeeded', status = 'succeeded', result_kind = 'observation' WHERE id = $1`, run)
	if _, _, err := w.answers.Save(ctxAs(t, ed), ed, findings.SaveInput{AgentRequestID: run, AskDashboardID: board, Title: "Cache", Markdown: "The cache is cold.", From: from, To: to, SuggestedChange: "Add a cache panel"}); err != nil {
		t.Fatal(err)
	}

	w.ended(t, run)

	if body := w.text(t, `SELECT body FROM thread_messages WHERE thread_id = $1 AND run_id = $2`, thread, run); body != "Answered." {
		t.Errorf("reply = %q", body)
	}
	for _, as := range []string{"ed", "co"} {
		p := w.list(t, as, "target=dashboard:"+board.String())
		a := p.Messages[1].Answer
		if a == nil || !strings.Contains(string(a.Finding), `"title":"Cache"`) {
			t.Errorf("%s answer = %+v", as, a)
		}
	}
}
