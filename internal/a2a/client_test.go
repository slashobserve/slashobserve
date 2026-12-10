package a2a_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/a2a"
	"github.com/slashobserve/slashobserve/internal/a2a/a2atest"
	"github.com/slashobserve/slashobserve/internal/egress"
	"github.com/slashobserve/slashobserve/internal/egress/domains"
)

type allowlist struct {
	mu   sync.Mutex
	list domains.List
}

func (a *allowlist) Allowed(context.Context) (domains.List, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.list, nil
}

func (a *allowlist) set(t *testing.T, patterns ...string) {
	t.Helper()
	var list domains.List
	for _, p := range patterns {
		pattern, err := domains.ParsePattern(p)
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, pattern)
	}
	a.mu.Lock()
	a.list = list
	a.mu.Unlock()
}

func allowing(t *testing.T, patterns ...string) *allowlist {
	t.Helper()
	a := &allowlist{}
	a.set(t, patterns...)
	return a
}

type served struct {
	fake  *a2atest.Agent
	out   *egress.Client
	card  a2a.Card
	agent a2a.Agent
}

func serve(t *testing.T, s a2atest.Script, auth a2a.Auth) served {
	t.Helper()
	fake := a2atest.New(t, s)
	out := fake.Serve(t, allowing(t, a2atest.Host))
	card, err := a2a.FetchCard(t.Context(), out, "https://"+a2atest.Host, true)
	if err != nil {
		t.Fatal(err)
	}
	agent, err := a2a.Dial(t.Context(), out, card, a2a.Options{Auth: auth})
	if err != nil {
		t.Fatal(err)
	}
	return served{fake: fake, out: out, card: card, agent: agent}
}

func settle(t *testing.T, fake *a2atest.Agent, taskID string) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case got := <-fake.Settled():
			if got == taskID {
				return
			}
		case <-timeout:
			t.Fatalf("task %s never settled", taskID)
		}
	}
}

var bindings = []a2a.Binding{a2a.BindingJSONRPC, a2a.BindingHTTPJSON}

func handoff() a2a.Handoff {
	return a2a.Handoff{
		ThreadID: "thread-1",
		Cause:    "Why is checkout slow?",
		RunInput: json.RawMessage(`{"version":"run_input.v1","layers":[]}`),
		Session:  a2a.Session{URL: "https://observe.example/mcp", Token: "sot_abc", ExpiresAt: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)},
	}
}

func TestAHandoffReachesTheAgentAndCompletesOnEitherBinding(t *testing.T) {
	t.Parallel()
	for _, binding := range bindings {
		t.Run(string(binding), func(t *testing.T) {
			t.Parallel()
			s := serve(t, a2atest.Script{Binding: binding, Artifact: "checkout waits on the payment call", Message: "done"}, a2a.Auth{})
			if s.card.Binding != binding || s.card.Name != "Fake agent" || len(s.card.Skills) != 1 || s.card.Skills[0].ID != "investigate" {
				t.Fatalf("card: %+v", s.card)
			}
			task, err := s.agent.Send(t.Context(), handoff().Message())
			if err != nil {
				t.Fatal(err)
			}
			if task.ID == "" || task.ContextID != "thread-1" || task.State == "" {
				t.Fatalf("send: %+v", task)
			}
			settle(t, s.fake, task.ID)
			got, err := s.agent.Get(t.Context(), task.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.State != a2a.StateCompleted || got.Message != "done" || !slices.Equal(got.Artifacts, []string{"checkout waits on the payment call"}) || got.At.IsZero() {
				t.Fatalf("get: %+v", got)
			}
			received := s.fake.Received()
			if len(received) != 1 || received[0].ContextID != "thread-1" || received[0].Text != "Why is checkout slow?" {
				t.Fatalf("received: %+v", received)
			}
			if string(received[0].Data[a2a.SchemaRunInput]) != `{"layers":[],"version":"run_input.v1"}` {
				t.Fatalf("run input: %s", received[0].Data[a2a.SchemaRunInput])
			}
			var session a2a.Session
			if err := json.Unmarshal(received[0].Data[a2a.SchemaMCPSession], &session); err != nil || session != handoff().Session {
				t.Fatalf("session: %s %v", received[0].Data[a2a.SchemaMCPSession], err)
			}
			requests := s.fake.Requests()
			if len(requests) < 2 {
				t.Fatalf("requests: %d", len(requests))
			}
			for _, r := range requests {
				if r.Header.Get("A2A-Version") != "1.0" {
					t.Fatalf("%s %s sent A2A-Version %q", r.Method, r.Path, r.Header.Get("A2A-Version"))
				}
			}
		})
	}
}

func TestStreamingFollowsEveryStatusUpdate(t *testing.T) {
	t.Parallel()
	for _, binding := range bindings {
		t.Run(string(binding), func(t *testing.T) {
			t.Parallel()
			s := serve(t, a2atest.Script{Binding: binding, Streaming: true, Artifact: "note"}, a2a.Auth{})
			var states []a2a.State
			var artifacts []string
			for ev, err := range s.agent.Stream(t.Context(), handoff().Message()) {
				if err != nil {
					t.Fatal(err)
				}
				if ev.ContextID != "thread-1" || ev.TaskID == "" {
					t.Fatalf("event: %+v", ev)
				}
				if ev.Artifact != "" {
					artifacts = append(artifacts, ev.Artifact)
					continue
				}
				states = append(states, ev.State)
			}
			if !slices.Equal(states, []a2a.State{a2a.StateSubmitted, a2a.StateWorking, a2a.StateCompleted}) || !slices.Equal(artifacts, []string{"note"}) {
				t.Fatalf("states %v, artifacts %v", states, artifacts)
			}
		})
	}
}

func TestStreamingToAnAgentWithoutItAnswersWithTheFinalTask(t *testing.T) {
	t.Parallel()
	s := serve(t, a2atest.Script{}, a2a.Auth{})
	var states []a2a.State
	for ev, err := range s.agent.Stream(t.Context(), handoff().Message()) {
		if err != nil {
			t.Fatal(err)
		}
		states = append(states, ev.State)
	}
	if !slices.Equal(states, []a2a.State{a2a.StateCompleted}) {
		t.Fatalf("states %v", states)
	}
}

func TestAReplyContinuesTheTaskThatAskedForInput(t *testing.T) {
	t.Parallel()
	s := serve(t, a2atest.Script{States: []a2a.State{a2a.StateWorking, a2a.StateInputRequired, a2a.StateWorking, a2a.StateCompleted}}, a2a.Auth{})
	task, err := s.agent.Send(t.Context(), handoff().Message())
	if err != nil {
		t.Fatal(err)
	}
	settle(t, s.fake, task.ID)
	if got, err := s.agent.Get(t.Context(), task.ID); err != nil || got.State != a2a.StateInputRequired {
		t.Fatalf("got %+v, %v", got, err)
	}
	if _, err := s.agent.Send(t.Context(), a2a.Message{ContextID: task.ContextID, TaskID: task.ID, Text: "the EU region"}); err != nil {
		t.Fatal(err)
	}
	settle(t, s.fake, task.ID)
	if got, err := s.agent.Get(t.Context(), task.ID); err != nil || got.State != a2a.StateCompleted {
		t.Fatalf("got %+v, %v", got, err)
	}
	received := s.fake.Received()
	if len(received) != 2 || received[1].TaskID != task.ID || received[1].Text != "the EU region" || len(received[1].Data) != 0 {
		t.Fatalf("received: %+v", received)
	}
}

func TestCancelEndsAWaitingTaskAndAnUnknownTaskIsNotFound(t *testing.T) {
	t.Parallel()
	for _, binding := range bindings {
		t.Run(string(binding), func(t *testing.T) {
			t.Parallel()
			s := serve(t, a2atest.Script{Binding: binding, States: []a2a.State{a2a.StateInputRequired}}, a2a.Auth{})
			task, err := s.agent.Send(t.Context(), handoff().Message())
			if err != nil {
				t.Fatal(err)
			}
			settle(t, s.fake, task.ID)
			got, err := s.agent.Cancel(t.Context(), task.ID)
			if err != nil || got.State != a2a.StateCanceled {
				t.Fatalf("cancel: %+v, %v", got, err)
			}
			if _, err := s.agent.Cancel(t.Context(), "missing"); !errors.Is(err, a2a.ErrTaskNotFound) {
				t.Fatalf("cancel missing: %v", err)
			}
			if _, err := s.agent.Get(t.Context(), "missing"); !errors.Is(err, a2a.ErrTaskNotFound) {
				t.Fatalf("get missing: %v", err)
			}
		})
	}
}

type pushes struct {
	mu   sync.Mutex
	got  []delivery
	srv  *httptest.Server
	push a2a.Push
}

type delivery struct {
	authorization string
	body          []byte
}

func receivePushes(t *testing.T) *pushes {
	t.Helper()
	p := &pushes{push: a2a.Push{Token: "run-token"}}
	p.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		p.mu.Lock()
		p.got = append(p.got, delivery{authorization: r.Header.Get("Authorization"), body: body})
		p.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(p.srv.Close)
	p.push.URL = p.srv.URL + "/a2a/push/run-1"
	return p
}

func (p *pushes) events(t *testing.T) []a2a.Event {
	t.Helper()
	p.mu.Lock()
	defer p.mu.Unlock()
	var events []a2a.Event
	for _, d := range p.got {
		if !a2a.VerifyPush(d.authorization, p.push.Token) {
			t.Fatalf("push authorization %q", d.authorization)
		}
		ev, err := a2a.ReadPush(d.body)
		if err != nil {
			t.Fatalf("push %s: %v", d.body, err)
		}
		events = append(events, ev)
	}
	return events
}

func TestPushesAreVerifiedAndADuplicateIsRecognised(t *testing.T) {
	t.Parallel()
	for _, binding := range bindings {
		t.Run(string(binding), func(t *testing.T) {
			t.Parallel()
			s := serve(t, a2atest.Script{Binding: binding, Push: true, DuplicatePush: true}, a2a.Auth{})
			p := receivePushes(t)
			m := handoff().Message()
			m.Push = &p.push
			task, err := s.agent.Send(t.Context(), m)
			if err != nil {
				t.Fatal(err)
			}
			settle(t, s.fake, task.ID)
			events := p.events(t)
			seen := map[string]bool{}
			var fresh []a2a.State
			for _, ev := range events {
				if ev.TaskID != task.ID {
					t.Fatalf("event for %q", ev.TaskID)
				}
				if seen[ev.Key()] {
					continue
				}
				seen[ev.Key()] = true
				fresh = append(fresh, ev.State)
			}
			if len(events) != 2*len(fresh) || fresh[len(fresh)-1] != a2a.StateCompleted {
				t.Fatalf("%d deliveries, fresh states %v", len(events), fresh)
			}
		})
	}
}

func TestAPushConfigSetLaterReceivesTheRestOfTheTask(t *testing.T) {
	t.Parallel()
	s := serve(t, a2atest.Script{Push: true, States: []a2a.State{a2a.StateInputRequired, a2a.StateCompleted}}, a2a.Auth{})
	p := receivePushes(t)
	task, err := s.agent.Send(t.Context(), handoff().Message())
	if err != nil {
		t.Fatal(err)
	}
	settle(t, s.fake, task.ID)
	if err := s.agent.SetPush(t.Context(), task.ID, p.push); err != nil {
		t.Fatal(err)
	}
	if _, err := s.agent.Send(t.Context(), a2a.Message{ContextID: task.ContextID, TaskID: task.ID, Text: "go on"}); err != nil {
		t.Fatal(err)
	}
	settle(t, s.fake, task.ID)
	events := p.events(t)
	if len(events) == 0 || events[len(events)-1].State != a2a.StateCompleted {
		t.Fatalf("events: %+v", events)
	}
}

func TestPushConfigToAnAgentWithoutPushIsRefused(t *testing.T) {
	t.Parallel()
	s := serve(t, a2atest.Script{States: []a2a.State{a2a.StateInputRequired}}, a2a.Auth{})
	task, err := s.agent.Send(t.Context(), handoff().Message())
	if err != nil {
		t.Fatal(err)
	}
	settle(t, s.fake, task.ID)
	if err := s.agent.SetPush(t.Context(), task.ID, a2a.Push{URL: "https://observe.example/a2a/push/run-1", Token: "t"}); !errors.Is(err, a2a.ErrPushNotSupported) {
		t.Fatalf("set push: %v", err)
	}
}

func TestEachAuthKindSendsItsCredentials(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		script a2atest.Script
		good   a2a.Auth
		bad    a2a.Auth
	}{
		{"bearer", a2atest.Script{Bearer: "agent-secret"}, a2a.Auth{Kind: a2a.AuthBearer, Secret: "agent-secret"}, a2a.Auth{Kind: a2a.AuthBearer, Secret: "wrong"}},
		{"api key", a2atest.Script{APIKey: "key-1"}, a2a.Auth{Kind: a2a.AuthAPIKey, Secret: "key-1"}, a2a.Auth{Kind: a2a.AuthAPIKey, Secret: "wrong"}},
		{
			"oauth2 client credentials",
			a2atest.Script{OAuth: &a2atest.OAuth{ClientID: "observe", Secret: "client-secret", Token: "access-1"}},
			a2a.Auth{Kind: a2a.AuthOAuth2ClientCredentials, ClientID: "observe", Secret: "client-secret"},
			a2a.Auth{Kind: a2a.AuthOAuth2ClientCredentials, ClientID: "observe", Secret: "wrong"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			s := serve(t, tc.script, tc.good)
			if _, err := s.agent.Send(t.Context(), handoff().Message()); err != nil {
				t.Fatalf("good credentials: %v", err)
			}
			bad, err := a2a.Dial(t.Context(), s.out, s.card, a2a.Options{Auth: tc.bad})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := bad.Send(t.Context(), handoff().Message()); !errors.Is(err, a2a.ErrUnauthenticated) {
				t.Fatalf("bad credentials: %v", err)
			}
		})
	}
}

func TestAnAuthKindTheCardDoesNotDeclareIsRefused(t *testing.T) {
	t.Parallel()
	s := serve(t, a2atest.Script{}, a2a.Auth{})
	for _, kind := range []a2a.AuthKind{a2a.AuthAPIKey, a2a.AuthOAuth2ClientCredentials, "magic"} {
		if _, err := a2a.Dial(t.Context(), s.out, s.card, a2a.Options{Auth: a2a.Auth{Kind: kind, Secret: "x"}}); !errors.Is(err, a2a.ErrNoAuthScheme) {
			t.Errorf("%s: got %v", kind, err)
		}
	}
	if _, err := a2a.Dial(t.Context(), s.out, a2a.Card{}, a2a.Options{}); !errors.Is(err, a2a.ErrInvalidCard) {
		t.Errorf("zero card: got %v", err)
	}
}

func TestAMetadataAddressIsRefusedForTheCardAndForCalls(t *testing.T) {
	t.Parallel()
	allow := allowing(t, a2atest.Host)
	out := egress.NewDialingTo(allow, egress.Options{}, "169.254.169.254:443", nil)
	for _, private := range []bool{false, true} {
		if _, err := a2a.FetchCard(t.Context(), out, a2atest.New(t, a2atest.Script{}).CardURL(), private); !errors.Is(err, egress.ErrBlockedAddress) {
			t.Errorf("card, allowPrivate %v: got %v", private, err)
		}
	}
	card, err := a2a.ParseCard(cardJSON(t, a2atest.New(t, a2atest.Script{}), "https://"+a2atest.Host))
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []bool{false, true} {
		agent, err := a2a.Dial(t.Context(), out, card, a2a.Options{AllowPrivate: private})
		if err != nil {
			t.Fatal(err)
		}
		_, err = agent.Send(t.Context(), handoff().Message())
		if !errors.Is(err, egress.ErrBlockedAddress) || !errors.Is(err, a2a.ErrUnreachable) {
			t.Errorf("call, allowPrivate %v: got %v", private, err)
		}
	}
}

func TestAPrivateAddressIsRefusedUnlessTheAgentAllowsIt(t *testing.T) {
	t.Parallel()
	fake := a2atest.New(t, a2atest.Script{})
	out := fake.Serve(t, allowing(t, a2atest.Host))
	if _, err := a2a.FetchCard(t.Context(), out, fake.CardURL(), false); !errors.Is(err, egress.ErrBlockedAddress) {
		t.Fatalf("card without allowPrivate: got %v", err)
	}

	if _, err := a2a.FetchCard(t.Context(), out, fake.CardURL(), true); err != nil {
		t.Fatalf("card with allowPrivate: %v", err)
	}
}

func TestAHostOffTheAllowlistIsRefused(t *testing.T) {
	t.Parallel()
	fake := a2atest.New(t, a2atest.Script{})
	allow := allowing(t, a2atest.Host)
	out := fake.Serve(t, allow)
	card, err := a2a.FetchCard(t.Context(), out, fake.CardURL(), true)
	if err != nil {
		t.Fatal(err)
	}
	agent, err := a2a.Dial(t.Context(), out, card, a2a.Options{})
	if err != nil {
		t.Fatal(err)
	}
	allow.set(t, "other.example")
	if _, err := a2a.FetchCard(t.Context(), out, fake.CardURL(), true); !errors.Is(err, egress.ErrNotAllowed) {
		t.Fatalf("card: got %v", err)
	}
	if _, err := agent.Send(t.Context(), handoff().Message()); !errors.Is(err, egress.ErrNotAllowed) || !errors.Is(err, a2a.ErrUnreachable) {
		t.Fatalf("send: got %v", err)
	}
	if _, err := agent.Get(t.Context(), "t"); !errors.Is(err, egress.ErrNotAllowed) {
		t.Fatalf("get: got %v", err)
	}
	for _, err := range agent.Stream(t.Context(), handoff().Message()) {
		if !errors.Is(err, egress.ErrNotAllowed) {
			t.Fatalf("stream: got %v", err)
		}
	}
}

func cardJSON(t *testing.T, fake *a2atest.Agent, base string) []byte {
	t.Helper()
	raw, err := json.Marshal(fake.Card(base))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
