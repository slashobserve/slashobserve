package conversations_test

import (
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/agentsview"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/workspacesettings"
)

func (w *world) wantPickedRun(t *testing.T, run string, agent pgtype.UUID, writer auth.Principal) {
	t.Helper()
	observer := w.text(t, `SELECT id::text FROM agents WHERE builtin AND owner_id IS NULL`)
	got := w.text(t, `SELECT concat_ws('|', r.agent_id::text, r.input ->> 'agent_id', coalesce(r.input #>> '{scope,agent,id}', '-'), r.requested_by_id::text, rr.assigned_kind, ra.kind, ra.agent_id::text)
		FROM runs r JOIN run_rows rr ON rr.id = r.id JOIN run_agents ra ON ra.run_id = r.id WHERE r.id = $1`, id(t, run))
	if want := observer + "|" + agent.String() + "|-|" + writer.ID + "|builtin|saved|" + agent.String(); got != want {
		t.Errorf("the picked run = %q, want %q", got, want)
	}
}

func (w *world) heldBySavedAgent(t *testing.T, agent pgtype.UUID) float64 {
	t.Helper()
	since := pgtype.Timestamptz{Time: time.Now().Add(-24 * time.Hour), Valid: true}
	rows, err := w.db.Queries().SavedAgentSpendSince(t.Context(), dbsqlc.SavedAgentSpendSinceParams{AgentIds: []pgtype.UUID{agent}, Since: since, CreatedSince: since})
	if err != nil || len(rows) != 1 {
		t.Fatalf("spend of the saved agent = %v, %v", rows, err)
	}
	return rows[0].HeldUsd
}

func TestASavedAgentPickedForAMessageOrSetAsResponderAnswersAsTheWriterAndIsBilledToObserver(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	saved := w.agentOfKind(t, ed, bylineCase{kind: "saved", agent: "Watcher"})
	first, err := w.queue.Start(ctxAs(t, ed), ed, revisions.StartRequest{Prompt: new("Why is checkout slow?"), NewChat: new(true)})
	if err != nil {
		t.Fatal(err)
	}
	chat := first.ChatID.String()
	named := func(posted deliveredBody) bool {
		return posted.delivery() == "run" && posted.Run != nil && posted.Agent != nil && posted.Agent.Kind == "saved" && posted.Agent.ID == saved.String() && posted.Agent.Name == "Watcher"
	}

	picked := w.postTo(t, "ed", chat, `{"body":"And payments?","agent":{"kind":"saved","id":"`+saved.String()+`"}}`, http.StatusCreated)
	if !named(picked) {
		t.Fatalf("a pick = %+v", picked)
	}
	w.wantPickedRun(t, picked.Run.ID, saved, ed)

	wantStatus(t, w.setResponder(t, "ed", chat, agentRefBody("saved", saved)), http.StatusOK)
	byResponder := w.postTo(t, "ed", chat, `{"body":"And carts?"}`, http.StatusCreated)
	if !named(byResponder) {
		t.Fatalf("by the chat's responder = %+v", byResponder)
	}
	w.wantPickedRun(t, byResponder.Run.ID, saved, ed)

	if held := w.heldBySavedAgent(t, saved); held != 0 {
		t.Errorf("the saved agent's budget holds %v for runs billed to Observer", held)
	}
	if n := w.count(t, `SELECT count(*) FROM run_rows WHERE agent_id = $1`, saved); n != 0 {
		t.Errorf("the saved agent's own runs hold %d picked runs", n)
	}
	w.exec(t, `UPDATE runs SET agent_id = $1::uuid, input = jsonb_build_object('scope', jsonb_build_object('agent', jsonb_build_object('id', $1::uuid::text, 'name', 'Watcher', 'tools', '[]'::jsonb, 'cost_cap_usd', 0.5))) WHERE id = $2`, saved, first.ID)
	if held := w.heldBySavedAgent(t, saved); held != 0.5 {
		t.Errorf("the saved agent's own scheduled run holds %v, want 0.5", held)
	}
	if n := w.count(t, `SELECT count(*) FROM run_rows WHERE agent_id = $1`, saved); n != 1 {
		t.Errorf("the saved agent's own runs hold %d runs, want its scheduled one", n)
	}
}

func TestAPickedSavedAgentNamesItselfOnItsAnswerInTheChat(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	saved := w.agentOfKind(t, ed, bylineCase{kind: "saved", agent: "Watcher"})
	first, err := w.queue.Start(ctxAs(t, ed), ed, revisions.StartRequest{Prompt: new("Why is checkout slow?"), NewChat: new(true)})
	if err != nil {
		t.Fatal(err)
	}
	chat := first.ChatID.String()
	picked := w.postTo(t, "ed", chat, `{"body":"And payments?","agent":{"kind":"saved","id":"`+saved.String()+`"}}`, http.StatusCreated)
	w.exec(t, `INSERT INTO messages (workspace_id, conversation_id, run_id, kind, author_kind, author_id, author_name, body) VALUES (`+workspaceLiteral+`, $1, $2, 'message', 'user', $3, 'ed', 'It is the cache.')`,
		first.ChatID, id(t, picked.Run.ID), id(t, ed.ID))

	read := decode[chatMessagesBody](t, w.api.do(t, "ed", http.MethodGet, "/api/v1/chats/"+chat+"/messages", ""))
	var found bool
	for _, m := range read.Messages {
		if m.Body == "It is the cache." {
			found = true
			wantByline(t, "a chat message", bylineCase{kind: "saved", wantKind: "saved", wantName: "Watcher", wantLabel: "Watcher"}, m.Actor)
		}
	}
	if !found {
		t.Fatalf("no answer in %+v", read.Messages)
	}
}

func TestASavedAgentTheWriterMayNotRunOrThatIsNotActiveIsRefused(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	bo := w.user(t, "bo", auth.RoleEditor)
	mine := w.agentOfKind(t, ed, bylineCase{kind: "saved", agent: "Watcher"})
	first, err := w.queue.Start(ctxAs(t, ed), ed, revisions.StartRequest{Prompt: new("Why is checkout slow?"), NewChat: new(true)})
	if err != nil {
		t.Fatal(err)
	}
	chat := first.ChatID.String()
	pick := func(agent pgtype.UUID) string {
		return `{"body":"And payments?","agent":{"kind":"saved","id":"` + agent.String() + `"}}`
	}
	boChat := w.uuid(t, `SELECT conversation_id FROM messages WHERE id = $1`, w.chatAsk(t, bo, nil, nil)).String()

	wantCode(t, w, "bo", "/api/v1/chats/"+boChat+"/messages", pick(mine), http.StatusUnprocessableEntity, "invalid_responder")
	wantError(t, w.setResponder(t, "bo", boChat, agentRefBody("saved", mine)), http.StatusUnprocessableEntity, "invalid_responder", "")

	for _, state := range []string{"paused", "paused_budget", "paused_admin", "stopped_lost_access", "unreachable"} {
		w.exec(t, `UPDATE agents SET state = $2 WHERE id = $1`, mine, state)
		wantCode(t, w, "ed", "/api/v1/chats/"+chat+"/messages", pick(mine), http.StatusUnprocessableEntity, "invalid_responder")
		wantError(t, w.setResponder(t, "ed", chat, agentRefBody("saved", mine)), http.StatusUnprocessableEntity, "invalid_responder", "")
	}

	w.exec(t, `UPDATE agents SET state = 'active' WHERE id = $1`, mine)
	wantStatus(t, w.setResponder(t, "ed", chat, agentRefBody("saved", mine)), http.StatusOK)
	w.exec(t, `UPDATE agents SET state = 'paused' WHERE id = $1`, mine)
	wantCode(t, w, "ed", "/api/v1/chats/"+chat+"/messages", `{"body":"hi"}`, http.StatusUnprocessableEntity, "responder_not_allowed")
	if n := w.count(t, `SELECT count(*) FROM runs WHERE input ->> 'agent_id' IS NOT NULL`); n != 0 {
		t.Errorf("%d runs were queued for a saved agent that may not answer", n)
	}
}

func TestAPickedRunIsNotInTheSavedAgentsLastRunRunListOrCosts(t *testing.T) {
	t.Parallel()
	w := newWorld(t, true)
	ed := w.user(t, "ed", auth.RoleEditor)
	saved := w.agentOfKind(t, ed, bylineCase{kind: "saved", agent: "Watcher"})
	first, err := w.queue.Start(ctxAs(t, ed), ed, revisions.StartRequest{Prompt: new("Why is checkout slow?"), NewChat: new(true)})
	if err != nil {
		t.Fatal(err)
	}
	picked := w.postTo(t, "ed", first.ChatID.String(), `{"body":"And payments?","agent":{"kind":"saved","id":"`+saved.String()+`"}}`, http.StatusCreated)
	w.exec(t, `UPDATE runs SET usage = '{"cost_usd": 2, "model_calls": 1}'::jsonb WHERE id = $1`, id(t, picked.Run.ID))
	quiet := slog.New(slog.DiscardHandler)
	agents := agentsview.NewHandler(w.db.DB, agentsview.Observe{Enabled: w.queue.BuiltIn, Provider: "anthropic", Model: "claude"}, workspacesettings.New(w.db.DB, quiet, nil), quiet)
	listed := func() (lastRun bool) {
		t.Helper()
		got, err := agents.List(ctxAs(t, ed), ed, agentsview.Filter{Kind: "saved"}, httpapi.OffsetPage{Limit: 50})
		if err != nil || len(got.Agents) != 1 {
			t.Fatalf("list = %+v, %v", got, err)
		}
		return got.Agents[0].LastRun != nil
	}
	own := func() (runs, costs int) {
		t.Helper()
		listedRuns, err := w.db.Queries().ListSavedAgentRuns(t.Context(), dbsqlc.ListSavedAgentRunsParams{AgentID: saved, RowLimit: 10})
		if err != nil {
			t.Fatal(err)
		}
		paid, err := w.db.Queries().AgentRunCosts(t.Context(), saved)
		if err != nil {
			t.Fatal(err)
		}
		return len(listedRuns), len(paid)
	}

	if runs, costs := own(); listed() || runs != 0 || costs != 0 {
		t.Errorf("after a pick the saved agent has a last run %v, %d runs and %d costs, want none", listed(), runs, costs)
	}
	w.exec(t, `UPDATE runs SET agent_id = $1::uuid, usage = '{"cost_usd": 1, "model_calls": 1}'::jsonb, input = jsonb_build_object('scope', jsonb_build_object('agent', jsonb_build_object('id', $1::uuid::text, 'name', 'Watcher', 'tools', '[]'::jsonb, 'cost_cap_usd', 0.5))) WHERE id = $2`, saved, first.ID)
	if runs, costs := own(); !listed() || runs != 1 || costs != 1 {
		t.Errorf("with a scheduled run the saved agent has a last run %v, %d runs and %d costs, want its own one", listed(), runs, costs)
	}
}
