package a2adispatch

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/api/apitest"
	"github.com/slashobserve/slashobserve/internal/a2a"
	"github.com/slashobserve/slashobserve/internal/a2a/a2atest"
	"github.com/slashobserve/slashobserve/internal/agent/tools"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/claims"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/egress"
	"github.com/slashobserve/slashobserve/internal/egress/domains"
	"github.com/slashobserve/slashobserve/internal/egress/egresstest"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/links"
	"github.com/slashobserve/slashobserve/internal/llm/catalogue"
	"github.com/slashobserve/slashobserve/internal/logtest"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/studio"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestMain(m *testing.M) { os.Exit(dbtest.Main(m)) }

const secret = "a2a-bearer-secret" //nolint:gosec // a test credential

type allowHosts []string

func (a allowHosts) Allowed(context.Context) (domains.List, error) {
	var list domains.List
	for _, h := range a {
		p, err := domains.ParsePattern(h)
		if err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, nil
}

type agents struct {
	d     *dbtest.Database
	t     *testing.T
	auth  a2a.Auth
	mu    sync.Mutex
	moved []bool
}

func (a *agents) A2AAuth(context.Context, dbsqlc.Agent) (a2a.Auth, error) { return a.auth, nil }

func (a *agents) SetReachable(_ context.Context, id pgtype.UUID, reachable bool) error {
	a.mu.Lock()
	a.moved = append(a.moved, reachable)
	a.mu.Unlock()
	from, to := "active", "unreachable"
	if reachable {
		from, to = to, from
	}
	a.d.Exec(a.t, `UPDATE agents SET state = $1, updated_at = clock_timestamp() WHERE id = $2 AND state = $3`, to, id, from)
	return nil
}

type finisher struct{ runs *revisions.Service }

func (f finisher) Finish(ctx context.Context, req revisions.Request, in tools.RunFinish) (tools.RunFinished, error) {
	id, err := pgtypeUUID(req.ID)
	if err != nil {
		return tools.RunFinished{}, err
	}
	row, err := f.runs.GetByID(ctx, id)
	if err != nil {
		return tools.RunFinished{}, err
	}
	ending := revisions.Ending{}
	if in.Outcome == string(revisions.StateFailed) {
		ending = revisions.Ending{Failure: revisions.FailureAgentFailed, Message: in.Message}
	}
	ended, err := f.runs.End(ctx, row, ending)
	return tools.RunFinished{State: ended.State}, err
}

func pgtypeUUID(s string) (pgtype.UUID, error) {
	var id pgtype.UUID
	return id, id.Scan(s)
}

type world struct {
	t      *testing.T
	d      *dbtest.Database
	runs   *revisions.Service
	claims *claims.Service
	agents *agents
	fake   *a2atest.Agent
	out    *egress.Client
	disp   *Dispatcher
	owner  auth.Principal
	agent  pgtype.UUID

	mu     sync.Mutex
	now    time.Time
	onCall func()
}

func newWorld(t *testing.T, script a2atest.Script, allow ...string) *world {
	t.Helper()
	d := dbtest.New(t)
	logger, _ := logtest.New()
	principals, err := auth.New(auth.Config{PublicURL: &url.URL{Scheme: "https", Host: "so.example"}, IssuerURL: "https://idp.example"}, d.Queries(), logger)
	if err != nil {
		t.Fatal(err)
	}
	models := catalogue.New(catalogue.Input{Provider: "anthropic", Models: []string{"claude"}, Efforts: []string{"medium"}, Effort: "medium", QuestionEffort: "medium"})
	runs := revisions.NewService(d.DB, logger, revisions.WithPrincipals(principals), revisions.WithAccess(folders.NewAccess(d.DB)), revisions.WithBuiltInAgent(), revisions.WithClaimSweepEvery(0), revisions.WithCatalogue(models))
	cl := claims.New(claims.Config{DB: d.DB, Runs: runs, Listen: d.Listen, Served: workspace.NewServed(workspace.Default()), Links: links.NewBase(&url.URL{Scheme: "https", Host: "so.example"}, nil, false), InstanceID: "server-1", Logger: logger})
	fake := a2atest.New(t, script)
	if allow == nil {
		allow = []string{a2atest.Host}
	}
	w := &world{t: t, d: d, runs: runs, claims: cl, fake: fake, now: time.Now()}
	w.out = egresstest.NewClient(t, allowHosts(allow), http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		hook := w.onCall
		w.onCall = nil
		w.mu.Unlock()
		if hook != nil && r.URL.Path == a2atest.JSONRPCPath {
			hook()
		}
		fake.ServeHTTP(rw, r)
	}), a2atest.Host)
	w.agents = &agents{d: d, t: t}
	if script.Bearer != "" {
		w.agents.auth = a2a.Auth{Kind: a2a.AuthBearer, Secret: script.Bearer}
	}
	w.disp = New(Config{DB: d.DB, Claims: cl, Runs: runs, Agents: w.agents, Finisher: finisher{runs: runs}, Egress: w.out, Logger: logger, Now: w.clock})
	w.owner = w.user("Ada")
	card, err := json.Marshal(fake.Card("https://" + a2atest.Host))
	if err != nil {
		t.Fatal(err)
	}
	if err := d.SQLDB(t).QueryRowContext(t.Context(), `INSERT INTO agents (workspace_id, name, owner_kind, owner_id, instructions, cost_cap_usd, protocol, card_url, endpoint_url, card, allow_private, auth_kind)
		VALUES ('00000000-0000-0000-0000-000000000001', 'Pager bot', 'user', $1, '', 1, 'a2a', $2, $3, $4, true, $5) RETURNING id`,
		w.owner.ID, fake.CardURL(), "https://"+a2atest.Host+a2atest.JSONRPCPath, card, pgtype.Text{String: string(w.agents.auth.Kind), Valid: w.agents.auth.Kind != ""}).Scan(&w.agent); err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world) clock() time.Time {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.now
}

func (w *world) later() {
	w.mu.Lock()
	w.now = w.now.Add(PollEvery)
	w.mu.Unlock()
}

func (w *world) user(name string) auth.Principal {
	w.t.Helper()
	row, err := w.d.Queries().UpsertUser(w.t.Context(), dbsqlc.UpsertUserParams{OidcIssuer: "https://idp.example", OidcSubject: name, Email: strings.ToLower(name) + "@example.com", Name: name})
	if err != nil {
		w.t.Fatal(err)
	}
	w.d.Exec(w.t, `INSERT INTO workspace_members (workspace_id, user_id, role) SELECT id, $1, 'editor' FROM workspaces ON CONFLICT (workspace_id, user_id) DO UPDATE SET role = EXCLUDED.role`, row.ID)
	return auth.Principal{Kind: auth.KindUser, ID: row.ID.String(), Name: name, Email: row.Email, Role: auth.RoleEditor}
}

func (w *world) ask(by auth.Principal, prompt string) revisions.Run {
	w.t.Helper()
	ctx := revisions.WithAgent(w.t.Context(), revisions.AgentScope{ID: w.agent.String(), Name: "Pager bot", CostCapUSD: 1, A2A: true})
	started, err := w.runs.Start(ctx, by, revisions.StartRequest{Prompt: &prompt})
	if err != nil {
		w.t.Fatal(err)
	}
	return started.Run
}

func (w *world) pass() {
	w.t.Helper()
	if err := w.disp.Pass(w.t.Context()); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) state(id pgtype.UUID) revisions.Run {
	w.t.Helper()
	row, err := w.runs.GetByID(w.t.Context(), id)
	if err != nil {
		w.t.Fatal(err)
	}
	return row
}

func (w *world) settled(id pgtype.UUID) revisions.Run {
	w.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		w.later()
		w.pass()
		row := w.state(id)
		if revisions.State(row.State).Terminal() || time.Now().After(deadline) {
			return row
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (w *world) agentState() string {
	w.t.Helper()
	var state string
	if err := w.d.SQLDB(w.t).QueryRowContext(w.t.Context(), `SELECT state FROM agents WHERE id = $1`, w.agent).Scan(&state); err != nil {
		w.t.Fatal(err)
	}
	return state
}

func (w *world) taskOf(run revisions.Run) string {
	w.t.Helper()
	rec, err := w.disp.taskOf(w.t.Context(), w.state(run.ID))
	if err != nil {
		w.t.Fatal(err)
	}
	return rec.TaskID
}

func (w *world) saveFinding(run revisions.Run) {
	w.t.Helper()
	w.d.Exec(w.t, `INSERT INTO findings (workspace_id, answer_id, agent_request_id, title, markdown, time_from, time_to, created_by_kind, created_by_id, created_by_name)
		VALUES ('00000000-0000-0000-0000-000000000001', $1, $1, 'Slow checkout', 'The cache is cold.', now() - interval '1 hour', now(), 'user', $2, 'Ada')`, run.ID, run.RequestedByID)
}

func (w *world) dialFake() a2a.Agent {
	w.t.Helper()
	card, err := a2a.ParseCard(mustJSON(w.t, w.fake.Card("https://"+a2atest.Host)), true)
	if err != nil {
		w.t.Fatal(err)
	}
	agent, err := a2a.Dial(w.t.Context(), w.out, card, a2a.Options{Auth: w.agents.auth, AllowPrivate: true})
	if err != nil {
		w.t.Fatal(err)
	}
	return agent
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestAnA2AAgentIsHandedItsRunWithTheThreadTheCauseTheInputAndASession(t *testing.T) {
	t.Parallel()
	w := newWorld(t, a2atest.Script{States: []a2a.State{a2a.StateWorking}, Bearer: secret})
	run := w.ask(w.owner, "Why is checkout slow?")
	w.pass()

	got := w.fake.Received()
	if len(got) != 1 {
		t.Fatalf("the agent received %d messages", len(got))
	}
	held := w.state(run.ID)
	if held.State != string(revisions.StateRunning) || got[0].ContextID != threadOf(held) || got[0].Text != "Why is checkout slow?" {
		t.Errorf("run %s; message context %q, text %q", held.State, got[0].ContextID, got[0].Text)
	}
	var input map[string]any
	if err := json.Unmarshal(got[0].Data[a2a.SchemaRunInput], &input); err != nil {
		t.Fatal(err)
	}
	if err := apitest.Load(t).Components.Schemas["RunInputV1"].Value.VisitJSON(input); err != nil {
		t.Errorf("the run input breaks the contract: %v", err)
	}
	if input["run"].(map[string]any)["id"] != run.ID.String() || input["layers"].(map[string]any)["definition"].(map[string]any)["kind"] != "a2a" {
		t.Errorf("run input %v", input)
	}
	var session a2a.Session
	if err := json.Unmarshal(got[0].Data[a2a.SchemaMCPSession], &session); err != nil {
		t.Fatal(err)
	}
	access, found, err := w.claims.Authenticate(t.Context(), "Bearer "+session.Token)
	if err != nil || !found || access.Request.ID != run.ID.String() || session.URL != "https://so.example/mcp" || session.ExpiresAt.IsZero() {
		t.Errorf("session %s with expiry %v authenticates as %+v, %v, %v", session.URL, session.ExpiresAt, access.Request, found, err)
	}
	if w.taskOf(run) == "" {
		t.Error("the run keeps no task")
	}
	for _, r := range w.fake.Requests() {
		if r.Path == a2atest.JSONRPCPath && r.Header.Get("Authorization") != "Bearer "+secret {
			t.Errorf("a call without the agent's credential: %v", r.Header)
		}
	}
}

func TestEachTaskStateMovesTheRun(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		script  a2atest.Script
		saved   bool
		state   revisions.State
		failure revisions.FailureCode
		message string
	}{
		{name: "working", script: a2atest.Script{States: []a2a.State{a2a.StateWorking}}, state: revisions.StateRunning},
		{name: "input required", script: a2atest.Script{States: []a2a.State{a2a.StateInputRequired}}, state: revisions.StateRunning},
		{name: "auth required", script: a2atest.Script{States: []a2a.State{a2a.StateAuthRequired}}, state: revisions.StateFailed, failure: revisions.FailureA2AAuthRequired},
		{name: "completed with a finding", script: a2atest.Script{States: []a2a.State{a2a.StateWorking, a2a.StateCompleted}}, saved: true, state: revisions.StateSucceeded},
		{name: "completed with nothing saved", script: a2atest.Script{States: []a2a.State{a2a.StateWorking, a2a.StateCompleted}}, state: revisions.StateFailed, failure: revisions.FailureNoToolCall},
		{name: "failed", script: a2atest.Script{States: []a2a.State{a2a.StateFailed}, Message: "the database is down"}, state: revisions.StateFailed, failure: revisions.FailureAgentFailed, message: "the database is down"},
		{name: "rejected", script: a2atest.Script{States: []a2a.State{a2a.StateRejected}}, state: revisions.StateFailed, failure: revisions.FailureAgentFailed, message: messageAgentRejected},
		{name: "canceled by the agent", script: a2atest.Script{States: []a2a.State{a2a.StateCanceled}}, state: revisions.StateFailed, failure: revisions.FailureAgentFailed, message: messageAgentCanceled},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := newWorld(t, c.script)
			run := w.ask(w.owner, "Why is checkout slow?")
			if c.saved {
				w.onCall = func() { w.saveFinding(run) }
			}
			w.pass()
			var got revisions.Run
			if c.state == revisions.StateRunning {
				for range 3 {
					w.later()
					w.pass()
				}
				got = w.state(run.ID)
				if !got.LeaseUntil.Valid || !got.LeaseUntil.Time.After(time.Now().Add(30*time.Second)) {
					t.Errorf("lease until %v, want renewed", got.LeaseUntil.Time)
				}
			} else {
				got = w.settled(run.ID)
			}
			if got.State != string(c.state) || got.FailureCode.String != string(c.failure) {
				t.Errorf("run %s with failure %q, want %s %q", got.State, got.FailureCode.String, c.state, c.failure)
			}
			if c.message != "" && got.Error.String != c.message {
				t.Errorf("message %q, want %q", got.Error.String, c.message)
			}
		})
	}
}

func TestAnAgentThatCannotBeReachedIsMarkedAndItsRunHandedBack(t *testing.T) {
	t.Parallel()
	w := newWorld(t, a2atest.Script{States: []a2a.State{a2a.StateWorking}}, "elsewhere.example")
	run := w.ask(w.owner, "Why is checkout slow?")
	w.pass()
	if got := w.state(run.ID); got.State != string(revisions.StateQueued) || w.agentState() != string(studio.StateUnreachable) {
		t.Fatalf("run %s, agent %s; want the run queued again and the agent unreachable", got.State, w.agentState())
	}
	if _, found, err := w.claims.Take(t.Context(), claimerOf(dbsqlc.Agent{ID: w.agent})); found || err == nil {
		t.Errorf("an unreachable agent took a run: %v, %v", found, err)
	}

	back := New(Config{DB: w.d.DB, Claims: w.claims, Runs: w.runs, Agents: w.agents, Finisher: finisher{runs: w.runs}, Egress: w.fake.Serve(t, allowHosts{a2atest.Host}), Now: w.clock})
	if err := back.Pass(t.Context()); err != nil {
		t.Fatal(err)
	}
	if w.agentState() != string(studio.StateActive) {
		t.Fatalf("an agent that answers its card again is %s", w.agentState())
	}
	if err := back.Pass(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := w.state(run.ID); got.State != string(revisions.StateRunning) || len(w.fake.Received()) != 1 {
		t.Errorf("run %s after the agent answered, %d messages", got.State, len(w.fake.Received()))
	}
}

func TestAnAgentThatAnswersAboutItsTaskIsReachableAgain(t *testing.T) {
	t.Parallel()
	w := newWorld(t, a2atest.Script{States: []a2a.State{a2a.StateWorking}})
	run := w.ask(w.owner, "Why is checkout slow?")
	w.pass()
	w.d.Exec(t, `UPDATE agents SET state = 'unreachable', updated_at = clock_timestamp() WHERE id = $1`, w.agent)
	w.later()
	w.pass()
	if w.agentState() != string(studio.StateActive) || w.state(run.ID).State != string(revisions.StateRunning) {
		t.Errorf("agent %s, run %s", w.agentState(), w.state(run.ID).State)
	}
}

func TestRefusedCredentialsEndTheRun(t *testing.T) {
	t.Parallel()
	w := newWorld(t, a2atest.Script{States: []a2a.State{a2a.StateWorking}, Bearer: secret})
	w.agents.auth.Secret = "wrong"
	run := w.ask(w.owner, "Why is checkout slow?")
	w.pass()
	if got := w.state(run.ID); got.State != string(revisions.StateFailed) || got.FailureCode.String != string(revisions.FailureA2AAuthRequired) || w.agentState() != string(studio.StateActive) {
		t.Errorf("run %s %q, agent %s", got.State, got.FailureCode.String, w.agentState())
	}
}

func TestTwoPassesAtOnceHandARunOverOnce(t *testing.T) {
	t.Parallel()
	w := newWorld(t, a2atest.Script{States: []a2a.State{a2a.StateWorking}})
	run := w.ask(w.owner, "Why is checkout slow?")
	other := New(Config{DB: w.d.DB, Claims: w.claims, Runs: w.runs, Agents: w.agents, Finisher: finisher{runs: w.runs}, Egress: w.out, Now: w.clock})
	var wg sync.WaitGroup
	for _, d := range []*Dispatcher{w.disp, other} {
		wg.Go(func() {
			if err := d.Pass(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if got := w.state(run.ID); len(w.fake.Received()) != 1 || got.ClaimEpoch != 1 {
		t.Errorf("%d messages, claim epoch %d", len(w.fake.Received()), got.ClaimEpoch)
	}
}

func TestAPersonsCancelCancelsTheTask(t *testing.T) {
	t.Parallel()
	w := newWorld(t, a2atest.Script{States: []a2a.State{a2a.StateWorking}})
	run := w.ask(w.owner, "Why is checkout slow?")
	w.pass()
	task := w.taskOf(run)
	if _, err := w.runs.Cancel(t.Context(), run.ID, w.owner); err != nil {
		t.Fatal(err)
	}
	w.later()
	w.pass()
	if got := w.state(run.ID); got.State != string(revisions.StateCanceled) {
		t.Errorf("run %s, want canceled", got.State)
	}
	if got, err := w.dialFake().Get(t.Context(), task); err != nil || got.State != a2a.StateCanceled {
		t.Errorf("task %s, %v; want canceled", got.State, err)
	}
}

func TestAnEleventhRunWaitsForOneOfTen(t *testing.T) {
	t.Parallel()
	w := newWorld(t, a2atest.Script{States: []a2a.State{a2a.StateWorking}})
	ids := make([]pgtype.UUID, revisions.MaxA2AInFlight+1)
	for i := range ids {
		ids[i] = w.ask(w.user(fmt.Sprintf("Asker %d", i/3)), "Why is checkout slow?").ID
	}
	w.pass()
	if got := len(w.fake.Received()); got != revisions.MaxA2AInFlight {
		t.Fatalf("the agent received %d runs", got)
	}
	queued := 0
	for _, id := range ids {
		if w.state(id).State == string(revisions.StateQueued) {
			queued++
		}
	}
	if queued != 1 {
		t.Errorf("%d runs wait, want 1", queued)
	}
}

func TestFollowingARunAnswersForTheTaskItKeeps(t *testing.T) {
	t.Parallel()
	w := newWorld(t, a2atest.Script{States: []a2a.State{a2a.StateWorking}})
	lost, unknown, cut := w.ask(w.owner, "Lost task"), w.ask(w.owner, "Unknown task"), w.ask(w.owner, "Cut off")
	w.pass()
	w.d.Exec(t, `UPDATE runs SET session = session - 'a2a' WHERE id = $1`, lost.ID)
	w.d.Exec(t, `UPDATE runs SET session = jsonb_set(session, '{a2a,task_id}', '"no-such-task"') WHERE id = $1`, unknown.ID)

	blocked := New(Config{DB: w.d.DB, Claims: w.claims, Runs: w.runs, Agents: w.agents, Finisher: finisher{runs: w.runs}, Egress: w.fake.Serve(t, allowHosts{"elsewhere.example"}), Now: w.clock})
	if err := blocked.Pass(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := w.state(lost.ID); got.State != string(revisions.StateQueued) {
		t.Errorf("a run whose task was never kept is %s, want handed back", got.State)
	}
	if got := w.state(cut.ID); got.State != string(revisions.StateRunning) || w.agentState() != string(studio.StateUnreachable) {
		t.Errorf("a run whose agent cannot be reached is %s, agent %s", got.State, w.agentState())
	}
	w.d.Exec(t, `UPDATE agents SET state = 'active' WHERE id = $1`, w.agent)
	w.later()
	w.pass()
	if got := w.state(unknown.ID); got.State != string(revisions.StateFailed) || got.Error.String != messageUnknownTask {
		t.Errorf("a run whose task the agent does not know is %s: %q", got.State, got.Error.String)
	}
}

func TestTheRunInputNamesWhereTheRunAnswersAndWhatEndsIt(t *testing.T) {
	t.Parallel()
	thread, message, chat := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}, pgtype.UUID{Bytes: [16]byte{2}, Valid: true}, pgtype.UUID{Bytes: [16]byte{3}, Valid: true}
	run := revisions.Run{ID: pgtype.UUID{Bytes: [16]byte{4}, Valid: true}, ChatID: chat, Kind: "investigate", Intent: "ask", CreatedAt: pgtype.Timestamptz{Time: time.Unix(0, 0), Valid: true}}
	if threadOf(run) != run.ID.String() || messageOf(run) != run.ID.String() {
		t.Errorf("a run outside a thread answers at %s, %s", threadOf(run), messageOf(run))
	}
	run.MessageID = message
	if messageOf(run) != message.String() {
		t.Errorf("message %s, want the run's message", messageOf(run))
	}
	run.ThreadID, run.ThreadMessageID = thread, thread
	req := revisions.Request{Prompt: "Woken: p99 above 800ms", Source: revisions.SourceInvestigate, ObservationID: chat.String(), SavedAgent: &revisions.AgentScope{TriggerID: "trigger-1", Hop: 2}}
	in := runInput(run, req, dbsqlc.Agent{Name: "Pager bot"})
	if in.Run.Place.ThreadID == nil || *in.Run.Place.ThreadID != thread.String() || in.Run.Place.MessageID != thread.String() || threadOf(run) != thread.String() {
		t.Errorf("place %+v", in.Run.Place)
	}
	if in.Layers.Cause.Kind != "wake" || in.Layers.Cause.Wake == nil || in.Layers.Cause.Wake.Hop != 2 || *in.Layers.Cause.Pointer.ObservationID != chat.String() || in.Finish.Result != "save_answer" {
		t.Errorf("cause %+v, finish %+v", in.Layers.Cause, in.Finish)
	}
	for _, c := range []struct {
		req  revisions.Request
		want string
	}{
		{revisions.Request{Source: revisions.SourceSuggest}, "proposal"},
		{revisions.Request{Source: revisions.SourceObserve, Intent: revisions.IntentAsk}, "version"},
		{revisions.Request{Source: revisions.SourcePrompt, Intent: revisions.IntentAsk}, "save_answer"},
	} {
		if got := resultOf(c.req); got != c.want {
			t.Errorf("result of %+v = %s, want %s", c.req, got, c.want)
		}
	}
}
