package revisions

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
)

func TestARefusedStartBecomesTheFailureCodeOfANewTurn(t *testing.T) {
	tests := []struct {
		err  error
		want FailureCode
		ok   bool
	}{
		{ErrUnavailable, FailureAgentUnavailable, true},
		{fmt.Errorf("enqueue: %w", ErrTooManyRequests), FailureTooManyRequests, true},
		{ErrAgentBusy, FailureTooManyRequests, true},
		{ErrTooManyRevisions, FailureTooManyRequests, true},
		{ErrForbidden, FailureRequesterForbidden, true},
		{ErrDashboardNotFound, FailureRequesterForbidden, true},
		{folders.ErrProvisioned, FailureRequesterForbidden, true},
		{refused("kind revise needs dashboard_id"), FailureInvalidTask, true},
		{ErrClientIDReused, FailureInvalidTask, true},
		{errors.New("connection reset"), "", false},
	}
	for _, tt := range tests {
		got, ok := queuedRefusalOf(tt.err)
		if ok != tt.ok || got.failure != tt.want || ok && got.message == "" {
			t.Errorf("%v: %+v %v, want %s %v", tt.err, got, ok, tt.want, tt.ok)
		}
	}
}

func TestARefusedTurnKeepsTheShapeOfTheTurnItWouldHaveBeen(t *testing.T) {
	dash := pgtype.UUID{Bytes: [16]byte{1}, Valid: true}
	obs := pgtype.UUID{Bytes: [16]byte{2}, Valid: true}
	tests := []struct {
		name                string
		kind                string
		chat                dbsqlc.GetChatOfQueuedTurnRow
		intent, rowKind     string
		investigation       bool
		dashboard, observed pgtype.UUID
	}{
		{"ask about nothing", KindAsk, dbsqlc.GetChatOfQueuedTurnRow{}, "ask", "build", false, pgtype.UUID{}, pgtype.UUID{}},
		{"ask about a dashboard", KindAsk, dbsqlc.GetChatOfQueuedTurnRow{DashboardID: dash}, "ask", "investigate", false, dash, pgtype.UUID{}},
		{"ask about an observation", KindAsk, dbsqlc.GetChatOfQueuedTurnRow{ObservationID: obs}, "ask", "investigate", false, pgtype.UUID{}, obs},
		{"investigate", KindInvestigate, dbsqlc.GetChatOfQueuedTurnRow{}, "ask", "investigate", true, pgtype.UUID{}, pgtype.UUID{}},
		{"revise", KindRevise, dbsqlc.GetChatOfQueuedTurnRow{DashboardID: dash}, "apply", "build", false, dash, pgtype.UUID{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := refusedTurnParams(dbsqlc.ChatQueuedTurn{Kind: tt.kind, Prompt: "p"}, tt.chat, queuedRefusal{failure: FailureRequesterGone, message: "m"})
			if p.Intent != tt.intent || p.Kind != tt.rowKind || p.Investigation != tt.investigation || p.DashboardID != tt.dashboard || p.SubjectObservationID != tt.observed || p.FailureCode.String != "requester_gone" {
				t.Fatalf("params = %+v", p)
			}
		})
	}
}

func TestAQueuedTurnStartsOnceItIsDueOrClaimed(t *testing.T) {
	now := pgtype.Timestamptz{Valid: true}
	for _, tt := range []struct {
		row  dbsqlc.ChatQueuedTurn
		want QueuedTurnState
	}{
		{dbsqlc.ChatQueuedTurn{}, QueuedTurnWaiting},
		{dbsqlc.ChatQueuedTurn{DueAt: now}, QueuedTurnStarting},
		{dbsqlc.ChatQueuedTurn{StartingUntil: now}, QueuedTurnStarting},
	} {
		if got := queuedTurnStateOf(tt.row); got != tt.want || !QueuedTurnStates.Has(string(got)) {
			t.Errorf("%+v: %s, want %s", tt.row, got, tt.want)
		}
	}
}

func TestAQueuedTurnTakesTheKindsOfANewTurn(t *testing.T) {
	text := func(s string) *string { return &s }
	dashboardChat := dbsqlc.GetOwnChatForQueueRow{DashboardID: pgtype.UUID{Valid: true}}
	for _, tt := range []struct {
		in   QueueTurnInput
		chat dbsqlc.GetOwnChatForQueueRow
		kind string
		ok   bool
	}{
		{QueueTurnInput{Prompt: text(" why ")}, dbsqlc.GetOwnChatForQueueRow{}, KindAsk, true},
		{QueueTurnInput{Prompt: text("why"), Kind: text(KindInvestigate)}, dbsqlc.GetOwnChatForQueueRow{}, KindInvestigate, true},
		{QueueTurnInput{Prompt: text("add"), Kind: text(KindRevise)}, dashboardChat, KindRevise, true},
		{QueueTurnInput{Prompt: text("add"), Kind: text(KindRevise)}, dbsqlc.GetOwnChatForQueueRow{}, "", false},
		{QueueTurnInput{Prompt: text("why"), Kind: text("suggest")}, dbsqlc.GetOwnChatForQueueRow{}, "", false},
		{QueueTurnInput{Prompt: text("   ")}, dbsqlc.GetOwnChatForQueueRow{}, "", false},
		{QueueTurnInput{}, dbsqlc.GetOwnChatForQueueRow{}, "", false},
	} {
		prompt, kind, err := checkQueueTurn(tt.in, tt.chat)
		var invalid *StartError
		if tt.ok != (err == nil) || kind != tt.kind || err != nil && !errors.As(err, &invalid) || tt.ok && prompt == "" {
			t.Errorf("%+v: %q %q %v", tt.in, prompt, kind, err)
		}
	}
}
