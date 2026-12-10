package a2a_test

import (
	"errors"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/a2a"
)

func TestEveryTaskStateMapsAsTheBriefSays(t *testing.T) {
	t.Parallel()
	for state, want := range map[a2a.State]a2a.RunMove{
		a2a.StateSubmitted:     a2a.MoveWorking,
		a2a.StateWorking:       a2a.MoveWorking,
		a2a.StateInputRequired: a2a.MoveInputRequired,
		a2a.StateAuthRequired:  a2a.MoveFailedAuth,
		a2a.StateCompleted:     a2a.MoveCompleted,
		a2a.StateFailed:        a2a.MoveFailed,
		a2a.StateRejected:      a2a.MoveFailed,
		a2a.StateCanceled:      a2a.MoveCanceled,
		a2a.StateUnknown:       a2a.MoveFailed,
		"":                     a2a.MoveFailed,
	} {
		if got := a2a.Outcome(state); got != want {
			t.Errorf("%q: got %s, want %s", state, got, want)
		}
	}
}

func TestOnlyTheRunsBearerTokenVerifiesAPush(t *testing.T) {
	t.Parallel()
	for header, want := range map[string]bool{
		"Bearer run-token":  true,
		"bearer run-token":  true,
		"BEARER run-token":  true,
		"Bearer run-token2": false,
		"Bearer run-toke":   false,
		"Bearer ":           false,
		"Basic run-token":   false,
		"run-token":         false,
		"":                  false,
	} {
		if got := a2a.VerifyPush(header, "run-token"); got != want {
			t.Errorf("%q: got %v", header, got)
		}
	}
	if a2a.VerifyPush("Bearer ", "") {
		t.Error("an empty token verified")
	}
}

func TestAPushIsReadIntoAnEventWithAStableKey(t *testing.T) {
	t.Parallel()
	status := []byte(`{"statusUpdate":{"taskId":"t1","contextId":"c1","status":{"state":"TASK_STATE_WORKING","timestamp":"2026-12-10T12:00:00.000Z","message":{"messageId":"m","role":"ROLE_AGENT","parts":[{"text":"looking"}]}}}}`)
	ev, err := a2a.ReadPush(status)
	if err != nil {
		t.Fatal(err)
	}
	if ev.TaskID != "t1" || ev.ContextID != "c1" || ev.State != a2a.StateWorking || ev.Message != "looking" || !ev.At.Equal(time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("event %+v", ev)
	}
	again, err := a2a.ReadPush(status)
	if err != nil || again.Key() != ev.Key() {
		t.Fatalf("duplicate key %q vs %q (%v)", again.Key(), ev.Key(), err)
	}
	later, _ := a2a.ReadPush([]byte(`{"statusUpdate":{"taskId":"t1","contextId":"c1","status":{"state":"TASK_STATE_WORKING","timestamp":"2026-12-10T12:00:01.000Z"}}}`))
	done, _ := a2a.ReadPush([]byte(`{"task":{"id":"t1","contextId":"c1","status":{"state":"TASK_STATE_COMPLETED"},"artifacts":[{"artifactId":"a1","parts":[{"text":"x"}]}]}}`))
	art1, _ := a2a.ReadPush([]byte(`{"artifactUpdate":{"taskId":"t1","contextId":"c1","artifact":{"artifactId":"a1","parts":[{"text":"one"}]}}}`))
	art2, _ := a2a.ReadPush([]byte(`{"artifactUpdate":{"taskId":"t1","contextId":"c1","artifact":{"artifactId":"a2","parts":[{"text":"two"}]}}}`))
	if art1.Artifact != "one" || art1.ArtifactID != "a1" || done.State != a2a.StateCompleted {
		t.Fatalf("artifact %+v, done %+v", art1, done)
	}
	keys := map[string]bool{}
	for _, e := range []a2a.Event{ev, later, done, art1, art2} {
		keys[e.Key()] = true
	}
	if len(keys) != 5 {
		t.Fatalf("keys collide: %d", len(keys))
	}
	for _, body := range []string{`not json`, `{}`, `{"statusUpdate":{"contextId":"c1","status":{"state":"TASK_STATE_WORKING"}}}`} {
		if _, err := a2a.ReadPush([]byte(body)); !errors.Is(err, a2a.ErrInvalidPush) {
			t.Errorf("%s: got %v", body, err)
		}
	}
}

func TestAHandoffCarriesTheThreadCauseRunInputAndSession(t *testing.T) {
	t.Parallel()
	h := handoff()
	h.Session.ExpiresAt = time.Date(2026, 12, 10, 17, 30, 0, 0, time.FixedZone("IST", 5*3600+1800))
	h.Push = &a2a.Push{URL: "https://observe.example/a2a/push/run-1", Token: "t"}
	m := h.Message()
	if m.ContextID != "thread-1" || m.TaskID != "" || m.Text != h.Cause || m.Push != h.Push || len(m.Data) != 2 {
		t.Fatalf("message %+v", m)
	}
	if m.Data[0].Schema != a2a.SchemaRunInput || m.Data[1].Schema != a2a.SchemaMCPSession {
		t.Fatalf("schemas %s %s", m.Data[0].Schema, m.Data[1].Schema)
	}
	if s, ok := m.Data[1].Value.(a2a.Session); !ok || s.ExpiresAt.Location() != time.UTC || !s.ExpiresAt.Equal(h.Session.ExpiresAt) {
		t.Fatalf("session %+v", m.Data[1].Value)
	}
}
