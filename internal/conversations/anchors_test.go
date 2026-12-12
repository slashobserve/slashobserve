package conversations_test

import (
	"net/http"
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func TestAnOldThreadOnAnAnswerStaysOutOfTheDashboardsThreads(t *testing.T) {
	t.Parallel()
	w := newWorld(t, false)
	ed := w.user(t, "ed", auth.RoleEditor)
	w.user(t, "ad", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	run := w.uuid(t, `INSERT INTO runs (workspace_id, dashboard_id, kind, intent, input, requested_by_kind, requested_by_id, requested_by_name, origin, state)
		VALUES ('00000000-0000-0000-0000-000000000001', $1, 'ask', 'ask', '{}', 'user', $2, 'ed', 'person', 'succeeded') RETURNING id`, board, ed.ID)
	finding := w.uuid(t, `INSERT INTO findings (workspace_id, answer_id, agent_request_id, title, markdown, time_from, time_to, created_by_kind, created_by_id, created_by_name)
		VALUES ('00000000-0000-0000-0000-000000000001', $1, $1, 'Cache', 'The cache is cold.', now() - interval '1 hour', now(), 'user', $2, 'ed') RETURNING id`, run, ed.ID)
	conv := w.uuid(t, `INSERT INTO conversations (workspace_id, subject_kind, dashboard_id, visibility) VALUES ('00000000-0000-0000-0000-000000000001', 'dashboard', $1, 'shared') RETURNING id`, board)
	thread := w.uuid(t, `INSERT INTO threads (workspace_id, finding_id) VALUES ('00000000-0000-0000-0000-000000000001', $1) RETURNING id`, finding)
	w.exec(t, `INSERT INTO thread_messages (id, workspace_id, thread_id, body, author_kind, author_id, author_name) VALUES ($1, '00000000-0000-0000-0000-000000000001', $1, 'is this right?', 'user', $2, 'ed')`, thread, ed.ID)
	w.exec(t, `INSERT INTO messages (id, workspace_id, conversation_id, author_kind, author_id, author_name, body, refs, created_at)
		SELECT $1, '00000000-0000-0000-0000-000000000001', $2, 'user', $3, 'ed', 'is this right?',
			jsonb_build_object('anchor', jsonb_build_object('kind', 'answer', 'run_id', $4::uuid, 'finding_id', $5::uuid)), tm.created_at
		FROM thread_messages tm WHERE tm.id = $1`, thread, conv, ed.ID, run, finding)
	w.exec(t, `INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ('00000000-0000-0000-0000-000000000001', $1, $2, $1)`, thread, conv)

	for _, who := range []string{"ed", "ad"} {
		if listed := w.list(t, who, "target=dashboard:"+board.String()); len(listed.Threads) != 0 || len(listed.Messages) != 0 {
			t.Errorf("%s's dashboard threads = %+v, want none", who, listed)
		}
		wantStatus(t, w.api.do(t, who, "POST", "/api/v1/threads/"+thread.String()+"/messages", `{"body":"me too","to":"everyone"}`), http.StatusNotFound)
	}
	dbtest.RequireMirrorAgrees(t, w.db)
}
