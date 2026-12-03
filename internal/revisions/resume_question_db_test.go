package revisions_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func failQuestion(t *testing.T, d *dbtest.Database, id pgtype.UUID, code string, steps string) {
	t.Helper()
	d.Exec(t, `UPDATE agent_requests SET state = 'failed', status = 'failed', failure_code = $2, error = 'x', finished_at = clock_timestamp(), steps = $3::jsonb WHERE id = $1`, id, code, steps)
}

const readStep = `[{"at":"2026-01-01T00:00:00Z","attempt":1,"phase":"read","tool":"query_range","status":"ok","message":"query_range","duration_ms":5}]`

func TestAFailedChatQuestionThatMadeCallsResumesInANewRunOfTheSameChat(t *testing.T) {
	_, d := newService(t, succeedWith(2))
	svc := newTestService(d.DB, succeedWith(2), quietLogger(), revisions.WithModels([]string{"default-m", "other-m"}))
	ctx := reading(context.Background())
	prompt, zone, from, to, model := "why is checkout slow", "Asia/Kolkata", "2026-01-01T10:00:00Z", "2026-01-01T11:00:00Z", "other-m"
	started, err := svc.Start(ctx, user, revisions.StartRequest{Prompt: &prompt, TimeZone: &zone, From: &from, To: &to, Model: &model})
	if err != nil {
		t.Fatal(err)
	}
	first := started.AgentRequest
	failQuestion(t, d, first.ID, "rate_limited", readStep)

	next, err := svc.Resume(ctx, first.ID, user, "")
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case next.ContinuesID != first.ID:
		t.Fatalf("the resumed run continues %v, want %v", next.ContinuesID, first.ID)
	case next.ChatID != first.ChatID:
		t.Fatalf("the resumed run is in chat %v, want %v", next.ChatID, first.ChatID)
	case next.Prompt != first.Prompt || next.TimeZone != first.TimeZone || next.ContextFrom != first.ContextFrom || next.ContextTo != first.ContextTo:
		t.Fatalf("the resumed run asks %q in %v from %v to %v, want the failed run's %q in %v from %v to %v",
			next.Prompt, next.TimeZone, next.ContextFrom, next.ContextTo, first.Prompt, first.TimeZone, first.ContextFrom, first.ContextTo)
	case next.Model != first.Model || first.Model.String != model:
		t.Fatalf("the resumed run runs on %+v, want the failed run's %+v (%s)", next.Model, first.Model, model)
	case string(next.Scope) != string(first.Scope):
		t.Fatalf("the resumed run's scope is %s, want %s", next.Scope, first.Scope)
	case revisions.SourceOf(next) != revisions.SourceObserve:
		t.Fatalf("the resumed run is a %s, want a chat question", revisions.SourceOf(next))
	}

	_, err = svc.Resume(ctx, first.ID, user, "")
	var refusal *lifecycle.Refusal
	if !errors.As(err, &refusal) || refusal.Reason != revisions.ReasonContinued {
		t.Fatalf("a second resume = %v, want a refusal because it was resumed", err)
	}
	someone := auth.Principal{Kind: auth.KindUser, ID: "22222222-2222-4222-8222-222222222222", Name: "Bo", Role: auth.RoleEditor}
	if _, err := svc.Resume(ctx, first.ID, someone, ""); err == nil {
		t.Fatal("someone else resumed the question")
	}
}

func TestAChatQuestionThatFailedBeforeAnyCallOrWasRefusedDoesNotResume(t *testing.T) {
	cases := []struct {
		name, code, steps, reason string
	}{
		{"no call", "provider_error", `[]`, revisions.ReasonNoCalls},
		{"refused", "refused", readStep, revisions.ReasonFailureCode},
		{"requester forbidden", "requester_forbidden", readStep, revisions.ReasonFailureCode},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, d := newService(t, succeedWith(2))
			ctx := reading(context.Background())
			prompt := "why is checkout slow"
			started, err := svc.Start(ctx, user, revisions.StartRequest{Prompt: &prompt})
			if err != nil {
				t.Fatal(err)
			}
			failQuestion(t, d, started.ID, tc.code, tc.steps)
			_, err = svc.Resume(ctx, started.ID, user, "")
			var refusal *lifecycle.Refusal
			if !errors.As(err, &refusal) || refusal.Reason != tc.reason {
				t.Fatalf("resume = %v, want a refusal with reason %q", err, tc.reason)
			}
		})
	}
}
