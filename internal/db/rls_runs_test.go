package db_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/opaquetoken"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func runOnDashboardIn(ctx context.Context, q *dbsqlc.Queries, dashboard, by pgtype.UUID) (dbsqlc.RunRow, error) {
	id, err := q.InsertRun(ctx, dbsqlc.InsertRunParams{
		Kind: "revise", Intent: "apply", RequestedByKind: "user", RequestedByID: by, RequestedByName: "Ada", Origin: "person",
		DashboardID: dashboard, Input: []byte(`{"prompt": "why", "base_version": 1}`),
	})
	if err != nil {
		return dbsqlc.RunRow{}, err
	}
	return q.GetRun(ctx, id)
}

func chatTurnIn(ctx context.Context, q *dbsqlc.Queries, chat, by pgtype.UUID, client string) (dbsqlc.RunRow, error) {
	id := pgUUID2()
	message, err := q.InsertChatTurnMessage(ctx, dbsqlc.InsertChatTurnMessageParams{
		ID: id, ConversationID: chat, AuthorKind: "user", AuthorID: by, AuthorName: "Ada", Body: "why", Refs: []byte(`{}`),
		ClientID: pgtype.Text{String: client, Valid: true},
	})
	if err != nil {
		return dbsqlc.RunRow{}, err
	}
	if _, err := q.InsertRun(ctx, dbsqlc.InsertRunParams{
		ID: id, ConversationID: chat, MessageID: message, Kind: "build", Intent: "ask",
		RequestedByKind: "user", RequestedByID: by, RequestedByName: "Ada", Origin: "person", Input: []byte(`{}`),
	}); err != nil {
		return dbsqlc.RunRow{}, err
	}
	return q.GetRun(ctx, id)
}

func chatIn(ctx context.Context, q *dbsqlc.Queries, by, dashboard, observation pgtype.UUID) (dbsqlc.Chat, error) {
	id := pgUUID2()
	if err := q.InsertChatConversation(ctx, dbsqlc.InsertChatConversationParams{ID: id, OwnerKind: "user", OwnerID: by, DashboardID: dashboard, ObservationID: observation}); err != nil {
		return dbsqlc.Chat{}, err
	}
	return q.CreateChat(ctx, dbsqlc.CreateChatParams{ID: id, OwnerKind: "user", OwnerID: by, DashboardID: dashboard, ObservationID: observation})
}

func pgUUID2() pgtype.UUID {
	return pgtype.UUID{Bytes: uuid.New(), Valid: true}
}

func proposalIn(ctx context.Context, q *dbsqlc.Queries, dashboard, by, run pgtype.UUID) (dbsqlc.InsertProposalRow, error) {
	return q.InsertProposal(ctx, dbsqlc.InsertProposalParams{DashboardID: dashboard, Title: "Change", AuthorKind: "user", AuthorID: by, AuthorName: "Ada", RunID: run, Awaits: "requester"})
}

func TestRunsChatsAndProposalsOfTwoWorkspacesStayApart(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	opsA := folderIn(w.a, t, q, "Ops")
	opsB := folderIn(w.b, t, q, "Ops")
	boardA := dashboardIn(w.a, t, q, opsA.ID, w.user, "Board")
	boardB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Board")
	obsA := observationIn(w.a, t, q, opsA.ID, w.user, "Outage")
	obsB := observationIn(w.b, t, q, opsB.ID, w.user, "Outage")

	runA, err := runOnDashboardIn(w.a, q, boardA.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	runB, err := runOnDashboardIn(w.b, q, boardB.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM runs WHERE id = $1`, runB.ID); got != w.bID {
		t.Errorf("a run enqueued in workspace B landed in %s", got)
	}
	if _, err := q.GetRun(w.a, runB.ID); err == nil {
		t.Error("workspace A reads workspace B's run")
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM runs`); n != 1 {
		t.Errorf("workspace A sees %d runs, want its own 1", n)
	}
	tag, err := db.ScopedPool(w.d).Exec(w.a, `UPDATE runs SET title = 'changed' WHERE id = $1`, runB.ID)
	if err != nil || tag.RowsAffected() != 0 {
		t.Errorf("workspace A updated workspace B's run: %v, %v", tag, err)
	}
	if _, err := runOnDashboardIn(w.a, q, boardB.ID, w.user); sqlState(err) != foreignKeyViolation {
		t.Errorf("a run of workspace A on workspace B's dashboard = %v, want a foreign key refusal", err)
	}

	chatB, err := chatIn(w.b, q, w.user, boardB.ID, pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM chats WHERE id = $1`, chatB.ID); got != w.bID {
		t.Errorf("a chat created in workspace B landed in %s", got)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM chats`); n != 0 {
		t.Errorf("workspace A sees %d chats of workspace B", n)
	}
	if _, err := chatIn(w.a, q, w.user, boardB.ID, pgtype.UUID{}); sqlState(err) != foreignKeyViolation {
		t.Errorf("a chat of workspace A on workspace B's dashboard = %v, want a foreign key refusal", err)
	}
	if _, err := chatIn(w.a, q, w.user, pgtype.UUID{}, obsB.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a chat of workspace A on workspace B's observation = %v, want a foreign key refusal", err)
	}
	if _, err := chatIn(w.a, q, w.user, boardA.ID, pgtype.UUID{}); err != nil {
		t.Errorf("workspace A makes a chat on its own dashboard: %v", err)
	}
	if _, err := chatIn(w.a, q, w.user, pgtype.UUID{}, obsA.ID); err != nil {
		t.Errorf("workspace A makes a chat on its own observation: %v", err)
	}
	raw.Exec(t, `UPDATE runs SET conversation_id = $1 WHERE id = $2`, chatB.ID, runB.ID)
	if _, err := db.ScopedPool(w.d).Exec(w.a, `UPDATE runs SET conversation_id = $1 WHERE id = $2`, chatB.ID, runA.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a run of workspace A joined to workspace B's chat = %v, want a foreign key refusal", err)
	}
	if _, err := q.UpsertChatQueuedTurn(w.a, dbsqlc.UpsertChatQueuedTurnParams{ChatID: chatB.ID, Prompt: "next", Kind: "ask", RequestedByName: "Ada"}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("a queued turn of workspace A on workspace B's chat = %v, want no row", err)
	}
	if _, err := q.UpsertChatQueuedTurn(w.b, dbsqlc.UpsertChatQueuedTurnParams{ChatID: chatB.ID, Prompt: "next", Kind: "ask", RequestedByName: "Ada"}); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM messages WHERE conversation_id = $1 AND state = 'queued'`, chatB.ID); got != w.bID {
		t.Errorf("a queued turn made in workspace B landed in %s", got)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM messages WHERE state = 'queued'`); n != 0 {
		t.Errorf("workspace A sees %d queued turns of workspace B", n)
	}

	proposer, err := runOnDashboardIn(w.b, q, boardB.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	proposalB, err := proposalIn(w.b, q, boardB.ID, w.user, proposer.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM proposals WHERE id = $1`, proposalB.ID); got != w.bID {
		t.Errorf("a proposal made in workspace B landed in %s", got)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM run_outputs WHERE run_id = $1 AND kind = 'proposal' AND ref_id = $2`, proposer.ID, proposalB.ID); got != w.bID {
		t.Errorf("the proposal's run output landed in %s", got)
	}
	if _, err := proposalIn(w.a, q, boardB.ID, w.user, pgtype.UUID{}); sqlState(err) != foreignKeyViolation {
		t.Errorf("a proposal of workspace A on workspace B's dashboard = %v, want a foreign key refusal", err)
	}
	if _, err := proposalIn(w.a, q, boardA.ID, w.user, runB.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a proposal of workspace A from workspace B's run = %v, want a foreign key refusal", err)
	}
	revision := func(ctx context.Context, proposal pgtype.UUID) error {
		return q.InsertProposalRevision(ctx, dbsqlc.InsertProposalRevisionParams{ProposalID: proposal, Revision: 1, BaseVersion: 1, Spec: []byte(`{}`), Summary: "s"})
	}
	if err := revision(w.b, proposalB.ID); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM proposal_revisions WHERE proposal_id = $1`, proposalB.ID); got != w.bID {
		t.Errorf("a revision made in workspace B landed in %s", got)
	}
	revisionTwo := func(ctx context.Context, proposal pgtype.UUID) error {
		return q.InsertProposalRevision(ctx, dbsqlc.InsertProposalRevisionParams{ProposalID: proposal, Revision: 2, BaseVersion: 1, Spec: []byte(`{}`), Summary: "s"})
	}
	if err := revisionTwo(w.a, proposalB.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a revision of workspace A on workspace B's proposal = %v, want a foreign key refusal", err)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM proposals`) + w.countIn(w.a, t, `SELECT count(*) FROM proposal_revisions`); n != 0 {
		t.Errorf("workspace A sees %d proposal rows of workspace B", n)
	}

	raw.Exec(t, `UPDATE runs SET state = 'running', attempt = 1, lease_until = now() + interval '1 hour' WHERE id = $1`, runB.ID)
	build := func(ctx context.Context, run pgtype.UUID) error {
		_, err := q.InsertAgentRequestBuild(ctx, dbsqlc.InsertAgentRequestBuildParams{AgentRequestID: run, Spec: []byte(`{}`), PlannedPanels: 1, Summary: "s", Panels: 1})
		return err
	}
	if err := build(w.b, runB.ID); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM run_outputs WHERE run_id = $1 AND kind = 'draft'`, runB.ID); got != w.bID {
		t.Errorf("a build made in workspace B landed in %s", got)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM run_outputs WHERE kind = 'draft'`); n != 0 {
		t.Errorf("workspace A sees %d build drafts of workspace B", n)
	}
	raw.Exec(t, `DELETE FROM run_outputs WHERE run_id = $1 AND kind = 'draft'`, runB.ID)
	raw.Exec(t, `UPDATE runs SET state = 'running', attempt = 1, lease_until = now() + interval '1 hour' WHERE id = $1`, runA.ID)
	if err := build(w.a, runB.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("a build of workspace A on workspace B's run = %v, want no row", err)
	}
	if err := build(w.b, runB.ID); err != nil {
		t.Errorf("workspace B builds on its own run again: %v", err)
	}
	folderB := pgUUID(t, rawScalar[string](t, raw, `SELECT id::text FROM folders WHERE workspace_id = $1 LIMIT 1`, w.bID))
	for name, params := range map[string]dbsqlc.InsertAgentRequestBuildParams{
		"dashboard": {AgentRequestID: runA.ID, DashboardID: boardB.ID, BaseVersion: pgtype.Int4{Int32: 1, Valid: true}},
		"folder":    {AgentRequestID: runA.ID, FolderID: folderB},
	} {
		params.Spec, params.PlannedPanels, params.Summary, params.Panels, params.ClaimEpoch = []byte(`{}`), 1, "s", 1, runA.ClaimEpoch
		if _, err := q.InsertAgentRequestBuild(w.a, params); !errors.Is(err, pgx.ErrNoRows) {
			t.Errorf("a build of workspace A naming workspace B's %s = %v, want no row", name, err)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM run_outputs WHERE run_id = $1 AND kind = 'draft'`, runA.ID); n != 0 {
		t.Errorf("%d drafts landed from a build that named another workspace", n)
	}

	if n, err := q.StoreRunSession(w.b, dbsqlc.StoreRunSessionParams{ID: runB.ID, Attempt: 1, ClaimEpoch: runB.ClaimEpoch, State: []byte(`{}`)}); err != nil || n != 1 {
		t.Fatalf("workspace B stores its run's session: %d, %v", n, err)
	}
	if n, err := q.StoreRunSession(w.b, dbsqlc.StoreRunSessionParams{ID: runB.ID, Attempt: 1, ClaimEpoch: runB.ClaimEpoch - 1, State: []byte(`{"stale": true}`)}); err != nil || n != 0 {
		t.Errorf("a holder of an older claim epoch stored the session: %d, %v", n, err)
	}
	if n, err := q.StoreRunSession(w.a, dbsqlc.StoreRunSessionParams{ID: runB.ID, Attempt: 1, ClaimEpoch: runB.ClaimEpoch, State: []byte(`{"stray": true}`)}); err != nil || n != 0 {
		t.Errorf("workspace A stored workspace B's run session: %d, %v", n, err)
	}
	if _, err := q.GetRunSession(w.a, dbsqlc.GetRunSessionParams{ID: runB.ID, Attempt: 1}); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("workspace A reads workspace B's run session = %v, want no rows", err)
	}

	token := func(ctx context.Context, run pgtype.UUID, secret string) error {
		return q.InsertRunToken(ctx, dbsqlc.InsertRunTokenParams{TokenHash: opaquetoken.Hash(secret), RunID: run, Attempt: 1, ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true}})
	}
	if err := token(w.b, runB.ID, "sot_b"); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM run_tokens WHERE run_id = $1`, runB.ID); got != w.bID {
		t.Errorf("a run token made in workspace B landed in %s", got)
	}
	if err := token(w.a, runB.ID, "sot_stray"); sqlState(err) != foreignKeyViolation {
		t.Errorf("a run token of workspace A on workspace B's run = %v, want a foreign key refusal", err)
	}
	if _, err := q.GetRunTokenRun(w.a, opaquetoken.Hash("sot_b")); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("workspace A looks up workspace B's run token = %v, want no rows", err)
	}
	if got, err := q.GetRunTokenRun(w.b, opaquetoken.Hash("sot_b")); err != nil || got.RunRow.ID != runB.ID {
		t.Errorf("workspace B looks up its run token = %v, %v", got.RunRow.ID, err)
	}

	if !enforced(t, w.d) {
		t.Error("row security reads as not enforced")
	}
}

func TestACommittedBuildKeepsItsDashboardAndChatKeysInOneWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	opsA := folderIn(w.a, t, q, "Ops")
	opsB := folderIn(w.b, t, q, "Ops")
	boardA := dashboardIn(w.a, t, q, opsA.ID, w.user, "Board")
	boardB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Board")
	runA, err := runOnDashboardIn(w.a, q, boardA.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	runB, err := runOnDashboardIn(w.b, q, boardB.ID, w.user)
	if err != nil {
		t.Fatal(err)
	}
	scoped := db.ScopedPool(w.d)
	if _, err := scoped.Exec(w.a, `UPDATE dashboard_versions SET run_id = $1 WHERE dashboard_id = $2`, runB.ID, boardA.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a version of workspace A saved by workspace B's run = %v, want a foreign key refusal", err)
	}
	if _, err := scoped.Exec(w.a, `UPDATE dashboard_versions SET run_id = $1 WHERE dashboard_id = $2`, runA.ID, boardA.ID); err != nil {
		t.Errorf("a version of workspace A saved by its own run: %v", err)
	}
	if _, err := scoped.Exec(w.a, `UPDATE dashboards SET created_run_id = $1 WHERE id = $2`, runB.ID, boardA.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a dashboard of workspace A created by workspace B's run = %v, want a foreign key refusal", err)
	}
	obsA := observationIn(w.a, t, q, opsA.ID, w.user, "Outage")
	if _, err := scoped.Exec(w.a, `UPDATE observations SET run_id = $1 WHERE id = $2`, runB.ID, obsA.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("an observation of workspace A made by workspace B's run = %v, want a foreign key refusal", err)
	}
	if _, err := scoped.Exec(w.a, `UPDATE runs SET continues_id = $1 WHERE id = $2`, runB.ID, runA.ID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a run of workspace A continuing workspace B's run = %v, want a foreign key refusal", err)
	}
}

func TestTheClientKeyOfARunIsPerWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	client := pgUUID2().String()
	chatA, err := chatIn(w.a, q, w.user, pgtype.UUID{}, pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}
	chatB, err := chatIn(w.b, q, w.user, pgtype.UUID{}, pgtype.UUID{})
	if err != nil {
		t.Fatal(err)
	}

	first, err := chatTurnIn(w.a, q, chatA.ID, w.user, client)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := chatTurnIn(w.a, q, chatA.ID, w.user, client); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("the same client id twice in workspace A = %v, want the second to be a no-op", err)
	}
	other, err := chatTurnIn(w.b, q, chatB.ID, w.user, client)
	if err != nil {
		t.Fatalf("the same client id in workspace B: %v", err)
	}
	if other.ID == first.ID {
		t.Error("workspace B returned workspace A's run for the same client id")
	}
	if got, err := q.GetRunByClient(w.b, dbsqlc.GetRunByClientParams{RequestedByKind: "user", RequestedByID: w.user, ClientID: client}); err != nil || got.ID != other.ID {
		t.Errorf("workspace B finds its run by client id as %v, %v", got.ID, err)
	}
	if got, err := q.GetRunByClient(w.a, dbsqlc.GetRunByClientParams{RequestedByKind: "user", RequestedByID: w.user, ClientID: client}); err != nil || got.ID != first.ID {
		t.Errorf("workspace A finds its run by client id as %v, %v", got.ID, err)
	}
}

func TestRunLockKeysOfTwoWorkspacesNeverShareAKey(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	mine := workspace.With(t.Context(), workspace.Default())
	theirs := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	held := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- d.InTx(mine, func(q *dbsqlc.Queries) error {
			if err := q.LockRunQueue(mine, workspace.LockKey(mine, "agent_requests:claim")); err != nil {
				return err
			}
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	if err := d.InTx(theirs, func(q *dbsqlc.Queries) error {
		return q.LockRunQueue(theirs, workspace.LockKey(theirs, "agent_requests:claim"))
	}); err != nil {
		t.Errorf("the claim lock of another workspace waited: %v", err)
	}
	short, cancel := context.WithTimeout(mine, 200*time.Millisecond)
	defer cancel()
	err := d.InTx(short, func(q *dbsqlc.Queries) error {
		return q.LockRunQueue(short, workspace.LockKey(short, "agent_requests:claim"))
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the claim lock of the same workspace = %v, want to wait", err)
	}
	for _, name := range []string{"agent_requests:observe", "agent_requests:suggest"} {
		if workspace.LockKey(mine, name) == workspace.LockKey(theirs, name) {
			t.Errorf("%s has the same key in two workspaces", name)
		}
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestDeletingARunWritesInTheRunsWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	scoped := db.ScopedPool(w.d)

	type world struct {
		ctx             context.Context
		id              string
		run             pgtype.UUID
		board, observed pgtype.UUID
		unsaved, saved  string
	}
	build := func(ctx context.Context, id string) world {
		ops := folderIn(ctx, t, q, "Ops")
		board := dashboardIn(ctx, t, q, ops.ID, w.user, "Board")
		obs := observationIn(ctx, t, q, ops.ID, w.user, "Outage")
		run, err := runOnDashboardIn(ctx, q, board.ID, w.user)
		if err != nil {
			t.Fatal(err)
		}
		raw.Exec(t, `UPDATE runs SET read_restricted = true WHERE id = $1`, run.ID)
		raw.Exec(t, `UPDATE dashboards SET created_run_id = $1 WHERE id = $2`, run.ID, board.ID)
		raw.Exec(t, `INSERT INTO observation_blocks (workspace_id, observation_id, kind, position, body, run_id, created_by_kind, created_by_id, created_by_name)
			VALUES ($1, $2, 'text', 0, '{}', $3, 'user', $4, 'Ada')`, id, obs.ID, run.ID, w.user)
		insert := func(run pgtype.UUID, observation any) string {
			return rawScalar[string](t, raw, `INSERT INTO findings (workspace_id, answer_id, agent_request_id, dashboard_id, observation_id, title, markdown, time_from, time_to, created_by_kind, created_by_id, created_by_name)
				VALUES ($1, $2, $2, $3, $4, 'Cause', 'text', now() - interval '1 hour', now(), 'user', $5, 'Ada') RETURNING id::text`, id, run, board.ID, observation, w.user)
		}
		other, err := runOnDashboardIn(ctx, q, board.ID, w.user)
		if err != nil {
			t.Fatal(err)
		}
		return world{ctx: ctx, id: id, run: run.ID, board: board.ID, observed: obs.ID, unsaved: insert(run.ID, nil), saved: insert(other.ID, obs.ID)}
	}
	a := build(w.a, w.aID)
	b := build(w.b, w.bID)

	if _, err := scoped.Exec(b.ctx, `DELETE FROM runs WHERE id = $1`, b.run); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[bool](t, raw, `SELECT copied_restricted_answer FROM dashboards WHERE id = $1`, b.board); !got {
		t.Error("deleting a restricted run in workspace B did not mark its dashboard as holding a copy")
	}
	if got := rawScalar[bool](t, raw, `SELECT copied_restricted_answer FROM observations WHERE id = $1`, b.observed); !got {
		t.Error("deleting a restricted run in workspace B did not mark its observation as holding a copy")
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM findings WHERE id = $1`, b.unsaved); n != 0 {
		t.Error("deleting a run in workspace B left its unsaved finding")
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM findings WHERE id = $1`, b.saved); n != 1 {
		t.Error("deleting a run in workspace B removed a finding kept on an observation")
	}
	if got := rawScalar[bool](t, raw, `SELECT copied_restricted_answer FROM dashboards WHERE id = $1`, a.board); got {
		t.Error("deleting a run in workspace B marked workspace A's dashboard")
	}
	if got := rawScalar[bool](t, raw, `SELECT copied_restricted_answer FROM observations WHERE id = $1`, a.observed); got {
		t.Error("deleting a run in workspace B marked workspace A's observation")
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM findings WHERE id = $1`, a.unsaved); n != 1 {
		t.Error("deleting a run in workspace B removed workspace A's unsaved finding")
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM runs WHERE id = $1`, a.run); n != 1 {
		t.Error("deleting a run in workspace B removed workspace A's run")
	}

}

func TestRunsOfAnOlderDatabaseLandInTheOneWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 35); err != nil {
		t.Fatal(err)
	}
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'ed', 'ed@example.com', 'Ed', 'editor', '{}') RETURNING id::text`)
	general := rawScalar[string](t, raw, `SELECT id::text FROM folders WHERE general`)
	dash := rawScalar[string](t, raw, `INSERT INTO dashboards (workspace_id, title, folder_id, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
		VALUES ($1, 'Board', $2, 1, 'user', $3, 'Ed', 'direct') RETURNING id::text`, workspace.DefaultID, general, user)
	chat := rawScalar[string](t, raw, `INSERT INTO chats (owner_kind, owner_id) VALUES ('user', $1) RETURNING id::text`, user)
	run := rawScalar[string](t, raw, `INSERT INTO agent_requests (dashboard_id, prompt, intent, requested_by_kind, requested_by_id, requested_by_name, chat_id, state, status, client_id)
		VALUES ($1, 'why', 'apply', 'user', $2, 'Ed', $3, 'running', 'running', gen_random_uuid()) RETURNING id::text`, dash, user, chat)
	raw.Exec(t, `INSERT INTO agent_request_builds (agent_request_id, spec, planned_panels, summary, panels) VALUES ($1, '{}', 1, 's', 1)`, run)
	raw.Exec(t, `INSERT INTO run_sessions (agent_request_id, attempt, state) VALUES ($1, 1, '{}')`, run)
	raw.Exec(t, `INSERT INTO run_tokens (token_hash, agent_request_id, attempt, claim_epoch, expires_at, time_limited) VALUES (sha256('sot_old'), $1, 1, 0, now() + interval '1 hour', false)`, run)
	raw.Exec(t, `INSERT INTO chat_queued_turns (chat_id, prompt, kind, requested_by_name) VALUES ($1, 'next', 'ask', 'Ed')`, chat)
	proposal := rawScalar[string](t, raw, `INSERT INTO proposals (dashboard_id, title, author_kind, author_id, author_name, run_id, awaits) VALUES ($1, 'Change', 'user', $2, 'Ed', $3, 'requester') RETURNING id::text`, dash, user, run)
	raw.Exec(t, `INSERT INTO proposal_revisions (proposal_id, revision, base_version, spec, summary) VALUES ($1, 1, 1, '{}', 's')`, proposal)

	tables := []string{"agent_requests", "agent_request_builds", "run_sessions", "run_tokens", "chats", "chat_queued_turns", "proposals", "proposal_revisions"}
	quoted := "'" + strings.Join(tables, "', '") + "'"
	files := `SELECT string_agg(relname || ':' || relfilenode, ',' ORDER BY relname) FROM pg_class WHERE relname IN (` + quoted + `)`
	before := rawScalar[string](t, raw, files)

	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := rawScalar[string](t, raw, files); after != before {
		t.Errorf("the migration rewrote a table: %s, then %s", before, after)
	}
	for _, table := range tables {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table+` WHERE workspace_id = $1`, workspace.DefaultID); n != 1 {
			t.Errorf("%s has %d rows in the one workspace, want 1", table, n)
		}
	}
	for _, check := range []struct{ index, want string }{
		{"agent_requests_client_idx", "(workspace_id, requested_by_kind, requested_by_id, client_id)"},
		{"agent_requests_listed_intent_idx", "(workspace_id, created_at DESC, id DESC)"},
		{"agent_requests_builtin_spend_idx", "(workspace_id, finished_at)"},
		{"agent_requests_claim_idx", "(workspace_id, created_at)"},
		{"agent_requests_awaiting_reply_idx", "(workspace_id, finished_at DESC, id)"},
		{"run_tokens_expires_idx", "(workspace_id, expires_at)"},
		{"agent_requests_requester_idx", "(workspace_id, requested_by_id, created_at DESC, id DESC)"},
		{"agent_requests_create_active_idx", "(workspace_id, requested_by_id)"},
		{"agent_requests_investigation_active_idx", "(workspace_id, requested_by_id)"},
		{"agent_requests_suggest_intent_active_idx", "(workspace_id, requested_by_id)"},
		{"chats_owner_recent_idx", "(workspace_id, owner_id, last_turn_at DESC, id DESC)"},
		{"chats_owner_dashboard_idx", "(workspace_id, owner_id, dashboard_id)"},
		{"chats_owner_observation_idx", "(workspace_id, owner_id, observation_id)"},
		{"agent_requests_workspace_id_id_idx", "(workspace_id, id)"},
	} {
		index, want := check.index, check.want
		if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef($1::regclass)`, index); !strings.Contains(got, want) {
			t.Errorf("%s is %s, want %s", index, got, want)
		}
	}
	for _, table := range []string{"chats", "proposals", "findings"} {
		if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef($1::regclass)`, table+"_workspace_id_id_key"); !strings.Contains(got, "(workspace_id, id)") {
			t.Errorf("the unique key of %s is %s, want it on (workspace_id, id)", table, got)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_indexes WHERE tablename = ANY($1) AND indexname LIKE '%\_ws\_idx'`, tables); n != 0 {
		t.Errorf("%d build indexes were left under their temporary names", n)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_index WHERE NOT indisvalid AND indrelid::regclass::text = ANY($1)`, tables); n != 0 {
		t.Errorf("%d invalid indexes after the migration", n)
	}
	ctx := workspace.With(t.Context(), workspace.Default())
	q := d.Queries()
	if got, err := q.GetRun(ctx, pgUUID(t, run)); err != nil || got.Prompt != "why" {
		t.Errorf("the one workspace reads its run as %q, %v", got.Prompt, err)
	}
	other := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	if _, err := q.GetRun(other, pgUUID(t, run)); err == nil {
		t.Error("another workspace reads the run")
	}
	if !enforced(t, d) {
		t.Error("row security reads as not enforced after the upgrade")
	}
}

func TestTakingTheRunsMigrationBackLeavesOnlyTheDefaultWorkspacesRows(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	if err := db.MigrateDownTo(t.Context(), raw.DB, 80); err != nil {
		t.Fatal(err)
	}
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	opsA := folderIn(w.a, t, q, "Kept")
	boardA := dashboardIn(w.a, t, q, opsA.ID, w.user, "Kept")
	opsB := folderIn(w.b, t, q, "Ops")
	boardB := dashboardIn(w.b, t, q, opsB.ID, w.user, "Gone")
	legacyRun := func(ctx context.Context, dashboard pgtype.UUID) pgtype.UUID {
		var id pgtype.UUID
		if err := db.ScopedPool(w.d).QueryRow(ctx, `INSERT INTO agent_requests (dashboard_id, prompt, intent, requested_by_kind, requested_by_id, requested_by_name)
			VALUES ($1, 'why', 'apply', 'user', $2, 'Ada') RETURNING id`, dashboard, w.user).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	runA, runB := legacyRun(w.a, boardA.ID), legacyRun(w.b, boardB.ID)
	if _, err := chatIn(w.a, q, w.user, boardA.ID, pgtype.UUID{}); err != nil {
		t.Fatal(err)
	}
	if _, err := chatIn(w.b, q, w.user, boardB.ID, pgtype.UUID{}); err != nil {
		t.Fatal(err)
	}
	proposalB, err := proposalIn(w.b, q, boardB.ID, w.user, runB)
	if err != nil {
		t.Fatal(err)
	}
	if err := q.InsertProposalRevision(w.b, dbsqlc.InsertProposalRevisionParams{ProposalID: proposalB.ID, Revision: 1, BaseVersion: 1, Spec: []byte(`{}`), Summary: "s"}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ScopedPool(w.d).Exec(w.b, `INSERT INTO run_tokens (token_hash, agent_request_id, attempt, claim_epoch, expires_at) VALUES ($1, $2, 1, 0, now() + interval '1 hour')`, opaquetoken.Hash("sot_gone"), runB); err != nil {
		t.Fatal(err)
	}

	if err := db.MigrateDownTo(t.Context(), raw.DB, 35); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"agent_requests": 1, "chats": 1, "proposals": 0, "proposal_revisions": 0, "run_tokens": 0} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table); n != want {
			t.Errorf("%d rows in %s after the way back, want %d", n, table, want)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM agent_requests WHERE id = $1`, runA); n != 1 {
		t.Error("the default workspace's run is gone after the way back")
	}
	for index, want := range map[string]string{
		"agent_requests_client_idx":                "(requested_by_kind, requested_by_id, client_id)",
		"agent_requests_listed_intent_idx":         "(created_at DESC, id DESC)",
		"agent_requests_builtin_spend_idx":         "(finished_at)",
		"agent_requests_claim_idx":                 "(created_at)",
		"agent_requests_awaiting_reply_idx":        "(finished_at DESC, id)",
		"run_tokens_expires_idx":                   "(expires_at)",
		"agent_requests_requester_idx":             "(requested_by_id, created_at DESC, id DESC)",
		"agent_requests_create_active_idx":         "(requested_by_id)",
		"agent_requests_investigation_active_idx":  "(requested_by_id)",
		"agent_requests_suggest_intent_active_idx": "(requested_by_id)",
		"chats_owner_recent_idx":                   "(owner_id, last_turn_at DESC, id DESC)",
		"chats_owner_dashboard_idx":                "(owner_id, dashboard_id)",
		"chats_owner_observation_idx":              "(owner_id, observation_id)",
	} {
		if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef($1::regclass)`, index); !strings.Contains(got, want) || strings.Contains(got, "workspace_id") {
			t.Errorf("%s after the way back is %s, want %s", index, got, want)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_indexes WHERE tablename IN ('agent_requests', 'chats', 'proposals', 'findings') AND (indexname LIKE '%\_ws\_idx' OR indexname LIKE '%\_workspace\_id\_id\_%')`); n != 0 {
		t.Errorf("%d workspace indexes are left after the way back", n)
	}
	for _, problem := range isolationProblemsExcept(t, raw, []string{"access_requests", "activity", "agent_request_builds", "agent_requests", "audit_events", "chat_queued_turns", "chats", "inbox_cursors", "inbox_item_states", "oauth_codes", "oauth_grants", "oauth_requests", "oauth_tokens", "proposal_revisions", "proposals", "run_sessions", "run_tokens", "thread_mentions", "thread_messages", "thread_reads", "threads", "user_invites"}) {
		t.Errorf("after the way back: %s", problem)
	}
}
