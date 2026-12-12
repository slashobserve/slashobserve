package db_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

type answerThread struct {
	finding, root, reply uuid.UUID
}

type answerThreads struct {
	t    *testing.T
	raw  *dbtest.Database
	ws   string
	user uuid.UUID
	chat uuid.UUID
}

func newAnswerThreads(t *testing.T) (answerThreads, twoWorkspaces) {
	t.Helper()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	chat := uuid.New()
	raw.Exec(t, `INSERT INTO conversations (id, workspace_id, subject_kind, visibility, owner_kind, owner_id) VALUES ($1, $2, 'home', 'private', 'person', $3)`, chat, w.aID, w.user)
	return answerThreads{t: t, raw: raw, ws: w.aID, user: uuid.UUID(w.user.Bytes), chat: chat}, w
}

func (a answerThreads) inWorkspace(ws string) answerThreads {
	a.t.Helper()
	chat := uuid.New()
	a.raw.Exec(a.t, `INSERT INTO conversations (id, workspace_id, subject_kind, visibility, owner_kind, owner_id) VALUES ($1, $2, 'home', 'private', 'person', $3)`, chat, ws, a.user)
	a.ws, a.chat = ws, chat
	return a
}

func (a answerThreads) answer(dashboard, observation, folder any) answerThread {
	a.t.Helper()
	run, finding := uuid.New(), uuid.New()
	a.raw.Exec(a.t, `INSERT INTO runs (id, workspace_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin, dashboard_id)
VALUES ($1, $2, 'ask', 'ask', 'user', $3, 'Ada', 'person', $4)`, run, a.ws, a.user, dashboard)
	a.raw.Exec(a.t, `INSERT INTO findings (id, workspace_id, answer_id, agent_request_id, dashboard_id, observation_id, folder_id, title, markdown, evidence, time_from, time_to, created_by_kind, created_by_id, created_by_name)
VALUES ($1, $2, $3, $3, $4, $5, $6, 'Cause', 'text', '[]', now() - interval '1 hour', now(), 'user', $7, 'Ada')`, finding, a.ws, run, dashboard, observation, folder, a.user)
	a.raw.Exec(a.t, dbtest.AnswersOfFindings)
	return a.thread(finding, run)
}

func (a answerThreads) thread(finding, run uuid.UUID) answerThread {
	a.t.Helper()
	th := answerThread{finding: finding, root: uuid.New(), reply: uuid.New()}
	a.raw.Exec(a.t, `INSERT INTO messages (id, workspace_id, conversation_id, kind, state, author_kind, author_id, author_name, body, refs)
VALUES ($1, $2, $3, 'message', 'sent', 'user', $4, 'Ada', 'Where from?', jsonb_build_object('anchor', jsonb_build_object('kind', 'answer', 'run_id', $5::text, 'finding_id', $6::text)))`,
		th.root, a.ws, a.chat, a.user, run, finding)
	a.raw.Exec(a.t, `INSERT INTO messages (id, workspace_id, conversation_id, thread_id, reply_to_id, kind, state, author_kind, author_id, author_name, body, refs)
VALUES ($1, $2, $3, $4, $4, 'message', 'sent', 'user', $5, 'Ada', 'Here', '{}')`, th.reply, a.ws, a.chat, th.root, a.user)
	a.raw.Exec(a.t, `INSERT INTO message_reactions (workspace_id, message_id, actor_kind, actor_id, actor_name, emoji) VALUES ($1, $2, 'user', $3, 'Ada', 'eyes')`, a.ws, th.reply, a.user)
	return th
}

func (a answerThreads) requireGone(th answerThread) {
	a.t.Helper()
	if got := rawScalar[int](a.t, a.raw, `SELECT count(*)::int FROM messages WHERE id = ANY($1::uuid[]) OR refs #>> '{anchor,finding_id}' = $2`, []string{th.root.String(), th.reply.String()}, th.finding.String()); got != 0 {
		a.t.Errorf("%d messages anchored to the answer %s are left", got, th.finding)
	}
	if got := rawScalar[int](a.t, a.raw, `SELECT count(*)::int FROM message_reactions WHERE message_id = $1`, th.reply); got != 0 {
		a.t.Errorf("%d reactions on the thread of the answer %s are left", got, th.finding)
	}
}

func (a answerThreads) requireKept(th answerThread) {
	a.t.Helper()
	if got := rawScalar[int](a.t, a.raw, `SELECT count(*)::int FROM messages WHERE id = ANY($1::uuid[])`, []string{th.root.String(), th.reply.String()}); got != 2 {
		a.t.Errorf("the thread of the answer %s has %d of its 2 messages, want both", th.finding, got)
	}
}

func TestDeletingADashboardDeletesTheThreadsOfItsAnswers(t *testing.T) {
	t.Parallel()
	a, w := newAnswerThreads(t)
	q := a.raw.Queries()
	board := dashboardIn(w.a, t, q, folderIn(w.a, t, q, "Ops").ID, w.user, "CPU")
	other := dashboardIn(w.a, t, q, folderIn(w.a, t, q, "Ops 2").ID, w.user, "Memory")
	gone, kept := a.answer(board.ID, nil, nil), a.answer(other.ID, nil, nil)

	a.raw.Exec(t, `DELETE FROM dashboards WHERE id = $1`, board.ID)

	a.requireGone(gone)
	a.requireKept(kept)
}

func TestDeletingAnObservationDeletesTheThreadsOfItsAnswers(t *testing.T) {
	t.Parallel()
	a, w := newAnswerThreads(t)
	q := a.raw.Queries()
	folder := folderIn(w.a, t, q, "Ops").ID
	obs := observationIn(w.a, t, q, folder, w.user, "Checkout")
	other := observationIn(w.a, t, q, folder, w.user, "Search")
	gone, kept := a.answer(nil, obs.ID, nil), a.answer(nil, other.ID, nil)

	a.raw.Exec(t, `DELETE FROM observations WHERE id = $1`, obs.ID)

	a.requireGone(gone)
	a.requireKept(kept)
}

func TestDeletingARunDeletesTheThreadOfItsUnsavedAnswerOnly(t *testing.T) {
	t.Parallel()
	a, w := newAnswerThreads(t)
	q := a.raw.Queries()
	obs := observationIn(w.a, t, q, folderIn(w.a, t, q, "Ops").ID, w.user, "Checkout")
	unsaved, saved := a.answer(nil, nil, nil), a.answer(nil, obs.ID, nil)

	a.raw.Exec(t, `DELETE FROM runs WHERE id = (SELECT run_id FROM run_outputs WHERE kind = 'answer' AND body ->> 'finding_id' = $1)`, unsaved.finding.String())
	a.raw.Exec(t, `DELETE FROM runs WHERE id = (SELECT run_id FROM run_outputs WHERE kind = 'answer' AND body ->> 'finding_id' = $1)`, saved.finding.String())

	a.requireGone(unsaved)
	a.requireKept(saved)
}

func TestDeletingAPersonDeletesTheThreadsOfAnswersInTheirPersonalFolder(t *testing.T) {
	t.Parallel()
	a, w := newAnswerThreads(t)
	bea := rawScalar[string](t, a.raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'bea', 'bea@example.com', 'Bea', 'editor', '{}') RETURNING id::text`)
	a.raw.Exec(t, `INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'editor')`, w.aID, bea)
	personal := rawScalar[string](t, a.raw, `SELECT id::text FROM folders WHERE owner_id = $1`, bea)
	q := a.raw.Queries()
	ops := folderIn(w.a, t, q, "Ops").ID
	gone, kept := a.answer(nil, nil, personal), a.answer(nil, nil, uuid.UUID(ops.Bytes).String())

	a.raw.Exec(t, `DELETE FROM users WHERE id = $1`, bea)

	a.requireGone(gone)
	a.requireKept(kept)
}

func TestTheMigrationLeavesThreadsOfAnswersThatAreAlreadyGone(t *testing.T) {
	t.Parallel()
	version := mustVersion(t, "delete_messages_anchored_to_a_deleted_answer")
	raw := dbtest.NewAtVersion(t, version-1)
	const ws = "00000000-0000-0000-0000-000000000001"
	user := uuid.New()
	chat, run, live, orphan := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	raw.Exec(t, `INSERT INTO users (id, oidc_issuer, oidc_subject, email, name, role, groups) VALUES ($1, 'test', 'ada', 'ada@example.com', 'Ada', 'editor', '{}')`, user)
	raw.Exec(t, `INSERT INTO conversations (id, workspace_id, subject_kind, visibility, owner_kind, owner_id) VALUES ($1, $2, 'home', 'private', 'person', $3)`, chat, ws, user)
	raw.Exec(t, `INSERT INTO runs (id, workspace_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin, last_output_seq)
VALUES ($1, $2, 'ask', 'ask', 'user', $3, 'Ada', 'person', 1)`, run, ws, user)
	raw.Exec(t, `INSERT INTO run_outputs (workspace_id, run_id, seq, kind, body) VALUES ($1, $2, 1, 'answer', jsonb_build_object('finding_id', $3::text))`, ws, run, live)
	a := answerThreads{t: t, raw: raw, ws: ws, user: user, chat: chat}
	kept, gone := a.thread(live, run), a.thread(orphan, run)

	if err := raw.MigrateTo(t.Context(), version); err != nil {
		t.Fatal(err)
	}

	a.requireKept(kept)
	a.requireKept(gone)
}

func TestDeletingADashboardDeletesTheThreadOfEveryAnswerOnIt(t *testing.T) {
	t.Parallel()
	a, w := newAnswerThreads(t)
	q := a.raw.Queries()
	board := dashboardIn(w.a, t, q, folderIn(w.a, t, q, "Ops").ID, w.user, "CPU")
	var gone []answerThread
	for range 5 {
		gone = append(gone, a.answer(board.ID, nil, nil))
	}

	a.raw.Exec(t, `DELETE FROM dashboards WHERE id = $1`, board.ID)

	for _, th := range gone {
		a.requireGone(th)
	}
}

func TestPurgingAWorkspaceInBatchesDeletesTheThreadsOfItsAnswers(t *testing.T) {
	t.Parallel()
	a, w := newAnswerThreads(t)
	purged, beside := a.inWorkspace(w.bID), a
	var gone, kept []answerThread
	for range 4 {
		gone = append(gone, purged.answer(nil, nil, nil))
		kept = append(kept, beside.answer(nil, nil, nil))
	}

	for {
		n, err := a.raw.DB.DeleteWorkspaceRows(t.Context(), "run_outputs", uuid.MustParse(w.bID), 3)
		if err != nil {
			t.Fatal(err)
		}
		if n < 3 {
			break
		}
	}

	for i := range gone {
		a.requireGone(gone[i])
		a.requireKept(kept[i])
	}
}
