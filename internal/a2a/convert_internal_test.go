package a2a

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	wire "github.com/a2aproject/a2a-go/v2/a2a"

	"github.com/slashobserve/slashobserve/internal/egress"
)

func TestAgentErrorsBecomeOursWithoutTheAgentsText(t *testing.T) {
	t.Parallel()
	hostErr := &egress.HostError{Host: "a.example", Err: egress.ErrBlockedAddress}
	cases := []struct {
		in   error
		want error
	}{
		{nil, nil},
		{context.Canceled, context.Canceled},
		{fmt.Errorf("send: %w", context.DeadlineExceeded), context.DeadlineExceeded},
		{wire.NewError(wire.ErrUnauthenticated, "secret detail"), ErrUnauthenticated},
		{wire.NewError(wire.ErrUnauthorized, "secret detail"), ErrUnauthenticated},
		{wire.NewError(wire.ErrTaskNotFound, "secret detail"), ErrTaskNotFound},
		{wire.NewError(wire.ErrTaskNotCancelable, "x"), ErrNotCancelable},
		{wire.NewError(wire.ErrPushNotificationNotSupported, "x"), ErrPushNotSupported},
		{wire.NewError(wire.ErrUnsupportedOperation, "x"), ErrUnsupported},
		{wire.NewError(wire.ErrMethodNotFound, "x"), ErrUnsupported},
		{wire.NewError(wire.ErrServerError, "secret detail"), ErrFailed},
		{errors.New("decode: secret detail"), ErrFailed},
		{fmt.Errorf("send: %w", hostErr), ErrUnreachable},
		{fmt.Errorf("send: %w", egress.ErrNotAllowed), egress.ErrNotAllowed},
		{ErrUnauthenticated, ErrUnauthenticated},
	}
	for _, tc := range cases {
		got := classify(tc.in)
		if !errors.Is(got, tc.want) {
			t.Errorf("%v: got %v, want %v", tc.in, got, tc.want)
		}
		if got != nil && strings.Contains(got.Error(), "secret detail") {
			t.Errorf("%v: kept the agent's text: %v", tc.in, got)
		}
	}
	if got := classify(fmt.Errorf("send: %w", hostErr)); !errors.Is(got, egress.ErrBlockedAddress) {
		t.Errorf("host error lost: %v", got)
	}
}

func TestATokenFailureIsUnauthenticatedUnlessEgressRefusedIt(t *testing.T) {
	t.Parallel()
	if err := tokenError(errors.New("oauth2: invalid_client")); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("got %v", err)
	}
	if err := tokenError(fmt.Errorf("post: %w", &egress.HostError{Host: "a", Err: egress.ErrNotAllowed})); !errors.Is(err, ErrUnreachable) || !errors.Is(err, egress.ErrNotAllowed) {
		t.Errorf("got %v", err)
	}
	if err := classify(tokenError(errors.New("x"))); !errors.Is(err, ErrUnauthenticated) {
		t.Errorf("classified token error: %v", err)
	}
}

func TestAMessageReplyIsACompletedTask(t *testing.T) {
	t.Parallel()
	reply := &wire.Message{ID: "m", ContextID: "c1", Role: wire.MessageRoleAgent, Parts: wire.ContentParts{wire.NewTextPart("hello"), nil, wire.NewDataPart(map[string]any{"a": 1})}}
	task := replyTask(reply)
	if task.State != StateCompleted || task.ContextID != "c1" || task.Message != "hello" {
		t.Fatalf("task %+v", task)
	}
	if ev := eventOf(reply); ev.State != StateCompleted || ev.Message != "hello" {
		t.Fatalf("event %+v", ev)
	}
	if ev := eventOf(nil); ev.State != StateUnknown {
		t.Fatalf("nil event %+v", ev)
	}
	if got := stateOf("TASK_STATE_SOMETHING_NEW"); got != StateUnknown {
		t.Fatalf("state %s", got)
	}
	withNil := taskOf(&wire.Task{ID: "t", Artifacts: []*wire.Artifact{nil, {Parts: wire.ContentParts{wire.NewDataPart(1)}}}})
	if len(withNil.Artifacts) != 0 || withNil.Message != "" {
		t.Fatalf("task %+v", withNil)
	}
}

func TestOnlyAnAgentThatAllowsPrivateAddressesGetsThePrivateTripper(t *testing.T) {
	t.Parallel()
	out := egress.New(nil, egress.Options{})
	if tripper(out, false) != out.CallTripper() || tripper(out, true) != out.PrivateCallTripper() || out.CallTripper() == out.PrivateCallTripper() {
		t.Fatal("wrong tripper")
	}
}
