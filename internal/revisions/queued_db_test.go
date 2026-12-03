package revisions_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func chatWithAQueuedTurn(t *testing.T, svc *revisions.Service) pgtype.UUID {
	t.Helper()
	first, err := svc.SubmitObserve(reading(context.Background()), user, "which logs exist")
	if err != nil {
		t.Fatal(err)
	}
	return first.ChatID
}

func queue(t *testing.T, svc *revisions.Service, chat pgtype.UUID, prompt, kind string) {
	t.Helper()
	if err := svc.QueueTurn(context.Background(), user, chat, revisions.QueueTurnInput{Prompt: &prompt, Kind: &kind}); err != nil {
		t.Fatalf("queue %q: %v", prompt, err)
	}
}

func queuedOf(t *testing.T, svc *revisions.Service, chat pgtype.UUID) (*revisions.QueuedTurn, []dbsqlc.AgentRequest) {
	t.Helper()
	read, turns, err := svc.Chat(reading(context.Background()), user, chat)
	if err != nil {
		t.Fatal(err)
	}
	return read.QueuedTurn, turns
}

func TestAChatHoldsOneQueuedTurnThatItsOwnerReplacesOrRemoves(t *testing.T) {
	svc, d := newService(t, succeedWith(2))
	chat := chatWithAQueuedTurn(t, svc)

	queue(t, svc, chat, "and the errors?", revisions.KindAsk)
	queue(t, svc, chat, "  why did errors rise?  ", revisions.KindInvestigate)
	var rows int
	if err := d.SQLDB(t).QueryRowContext(t.Context(), `SELECT count(*) FROM chat_queued_turns WHERE chat_id = $1`, chat).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("%d queued turns (%v), want the second to replace the first", rows, err)
	}
	got, _ := queuedOf(t, svc, chat)
	if got == nil || got.Prompt != "why did errors rise?" || got.Kind != revisions.KindInvestigate || got.State != revisions.QueuedTurnWaiting {
		t.Fatalf("queued turn = %+v", got)
	}

	if err := svc.RemoveQueuedTurn(context.Background(), user, chat); err != nil {
		t.Fatal(err)
	}
	if got, _ := queuedOf(t, svc, chat); got != nil {
		t.Fatalf("queued turn after remove = %+v", got)
	}
	if err := svc.RemoveQueuedTurn(context.Background(), user, chat); !errors.Is(err, revisions.ErrNoQueuedTurn) {
		t.Fatalf("second remove: %v", err)
	}
	var actions []string
	for _, e := range chatEvents(t, d) {
		actions = append(actions, e.action)
	}
	if got := strings.Join(actions, ","); got != "chat.create,chat.turn,chat.queue_turn,chat.queue_turn,chat.unqueue_turn" {
		t.Fatalf("audit = %s", got)
	}
}

func TestOnlyTheOwnerQueuesAndOnlyWhileATurnIsActive(t *testing.T) {
	svc, d := newService(t, succeedWith(2))
	chat := chatWithAQueuedTurn(t, svc)
	prompt, revise := "add a panel", revisions.KindRevise

	other := auth.Principal{Kind: auth.KindUser, ID: "33333333-3333-4333-8333-333333333333", Name: "Bo", Role: auth.RoleEditor}
	if err := svc.QueueTurn(context.Background(), other, chat, revisions.QueueTurnInput{Prompt: &prompt}); !errors.Is(err, revisions.ErrChatNotFound) {
		t.Fatalf("someone else: %v", err)
	}
	admin := other
	admin.Role = auth.RoleAdmin
	if err := svc.QueueTurn(context.Background(), admin, chat, revisions.QueueTurnInput{Prompt: &prompt}); !errors.Is(err, revisions.ErrChatReadOnly) {
		t.Fatalf("an Admin: %v", err)
	}
	var invalid *revisions.StartError
	if err := svc.QueueTurn(context.Background(), user, chat, revisions.QueueTurnInput{Prompt: &prompt, Kind: &revise}); !errors.As(err, &invalid) {
		t.Fatalf("revise in a chat about no dashboard: %v", err)
	}

	d.Exec(t, `UPDATE agent_requests SET state = 'failed', status = 'failed', failure_code = 'no_finding' WHERE chat_id = $1`, chat)
	if err := svc.QueueTurn(context.Background(), user, chat, revisions.QueueTurnInput{Prompt: &prompt}); !errors.Is(err, revisions.ErrNoActiveTurn) {
		t.Fatalf("no active turn: %v", err)
	}
}

func TestAQueuedTurnStartsOnceWhenTheChatsTurnEnds(t *testing.T) {
	ends := map[string]func(t *testing.T, svc *revisions.Service, turn pgtype.UUID){
		"canceled": func(t *testing.T, svc *revisions.Service, turn pgtype.UUID) {
			if _, err := svc.Cancel(reading(context.Background()), turn, user); err != nil {
				t.Fatal(err)
			}
		},
		"failed": func(t *testing.T, svc *revisions.Service, turn pgtype.UUID) {
			claimed, _ := claimOne(t, svc)
			if _, err := svc.End(reading(context.Background()), claimed, revisions.Ending{Failure: revisions.FailureAgentFailed, Message: "no data"}); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			svc, _ := newService(t, succeedWith(2))
			chat := chatWithAQueuedTurn(t, svc)
			queue(t, svc, chat, "and the latency?", revisions.KindAsk)
			end(t, svc, chat)
			startsTheQueuedTurn(t, svc, chat, "and the latency?")
		})
	}
	for _, name := range []string{"answered", "concluded"} {
		t.Run(name, func(t *testing.T) {
			svc, d := newService(t, succeedWith(2))
			kind := revisions.KindInvestigate
			started, err := svc.Start(reading(context.Background()), user, revisions.StartRequest{Prompt: text("why are checkout errors up"), Kind: &kind})
			if err != nil {
				t.Fatal(err)
			}
			chat := started.ChatID
			queue(t, svc, chat, "and the latency?", revisions.KindAsk)
			claimed, _ := claimOne(t, svc)
			if name == "concluded" {
				if _, err := svc.Conclude(reading(context.Background()), claimed.ID, user); err != nil {
					t.Fatal(err)
				}
			}
			insertFindingFor(t, d, claimed.ID)
			if ended, err := svc.End(reading(context.Background()), claimed, revisions.Ending{}); err != nil || ended.State != string(revisions.StateSucceeded) {
				t.Fatalf("end: %+v, %v", ended.State, err)
			}
			startsTheQueuedTurn(t, svc, chat, "and the latency?")
		})
	}
}

func startsTheQueuedTurn(t *testing.T, svc *revisions.Service, chat pgtype.UUID, prompt string) {
	t.Helper()
	got, _ := queuedOf(t, svc, chat)
	if got == nil || got.State != revisions.QueuedTurnStarting {
		t.Fatalf("queued turn after the end = %+v, want starting", got)
	}
	ctx := reading(context.Background())
	if n, err := svc.StartDueQueuedTurns(ctx); err != nil || n != 1 {
		t.Fatalf("started %d (%v), want 1", n, err)
	}
	if n, err := svc.StartDueQueuedTurns(ctx); err != nil || n != 0 {
		t.Fatalf("started again %d (%v), want 0", n, err)
	}
	queued, turns := queuedOf(t, svc, chat)
	last := turns[len(turns)-1]
	if queued != nil || len(turns) != 2 || last.Prompt != prompt || last.State != string(revisions.StateQueued) || !last.ClientID.Valid {
		t.Fatalf("queued %+v, turns %d, last %q %s", queued, len(turns), last.Prompt, last.State)
	}
}

func TestARefusedQueuedTurnBecomesAFailedTurnOfTheChat(t *testing.T) {
	refusals := map[string]struct {
		opts  []revisions.Option
		agent bool
		want  revisions.FailureCode
	}{
		"owner gone": {opts: []revisions.Option{revisions.WithPrincipals(principalsFunc(func(context.Context, auth.PrincipalKind, string) (auth.Principal, error) {
			return auth.Principal{}, auth.ErrPrincipalGone
		}))}, agent: true, want: revisions.FailureRequesterGone},
		"no LLM": {want: revisions.FailureAgentUnavailable},
	}
	for name, tc := range refusals {
		t.Run(name, func(t *testing.T) {
			svc, d := newService(t, succeedWith(2))
			chat := chatWithAQueuedTurn(t, svc)
			queue(t, svc, chat, "and the latency?", revisions.KindAsk)
			if _, err := svc.Cancel(reading(context.Background()), chat, user); err != nil {
				t.Fatal(err)
			}
			var reviser revisions.Reviser
			if tc.agent {
				reviser = succeedWith(2)
			}
			starter := newTestService(d.DB, reviser, quietLogger(), tc.opts...)
			if n, err := starter.StartDueQueuedTurns(reading(context.Background())); err != nil || n != 1 {
				t.Fatalf("started %d (%v)", n, err)
			}
			queued, turns := queuedOf(t, svc, chat)
			last := turns[len(turns)-1]
			if queued != nil || len(turns) != 2 || last.Prompt != "and the latency?" || last.State != string(revisions.StateFailed) || last.FailureCode.String != string(tc.want) || last.Error.String == "" {
				t.Fatalf("queued %+v, last turn %q %s %q %q", queued, last.Prompt, last.State, last.FailureCode.String, last.Error.String)
			}
		})
	}
}

func TestAQueuedTurnCannotChangeOnceItIsStartingAndLeavesWithItsArchivedChat(t *testing.T) {
	svc, d := newService(t, succeedWith(2))
	chat := chatWithAQueuedTurn(t, svc)
	queue(t, svc, chat, "and the latency?", revisions.KindAsk)
	d.Exec(t, `UPDATE chat_queued_turns SET due_at = clock_timestamp() WHERE chat_id = $1`, chat)
	prompt := "something else"
	if err := svc.QueueTurn(context.Background(), user, chat, revisions.QueueTurnInput{Prompt: &prompt}); !errors.Is(err, revisions.ErrQueuedTurnStarting) {
		t.Fatalf("replace while starting: %v", err)
	}
	if err := svc.RemoveQueuedTurn(context.Background(), user, chat); !errors.Is(err, revisions.ErrQueuedTurnStarting) {
		t.Fatalf("remove while starting: %v", err)
	}
	if err := svc.ArchiveChat(context.Background(), user, chat); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := d.SQLDB(t).QueryRowContext(t.Context(), `SELECT count(*) FROM chat_queued_turns`).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("%d queued turns after archive (%v)", rows, err)
	}
}

func TestTheQueuedTurnRoutesMatchTheDocument(t *testing.T) {
	svc, d := newService(t, succeedWith(2))
	first := startTurn(t, svc, user, revisions.StartRequest{Prompt: text("which logs exist?")})
	owner := newDocumentedObserve(t, svc, user, nil)
	admin := newDocumentedObserve(t, svc, stranger, nil)
	queued := "/api/v1/chats/" + first.String() + "/queued-turn"

	var read struct {
		Chat struct {
			QueuedTurn *struct {
				Kind string `json:"kind"`
			} `json:"queued_turn"`
		} `json:"chat"`
	}
	var chat struct {
		QueuedTurn *struct {
			Prompt string `json:"prompt"`
			State  string `json:"state"`
		} `json:"queued_turn"`
	}
	if err := json.Unmarshal(owner.call(t, http.MethodPut, queued, `{"prompt":"and the traces?","kind":"investigate"}`, http.StatusOK).Body.Bytes(), &chat); err != nil || chat.QueuedTurn == nil || chat.QueuedTurn.Prompt != "and the traces?" || chat.QueuedTurn.State != "waiting" {
		t.Fatalf("queued %+v, %v", chat, err)
	}
	owner.call(t, http.MethodPut, queued, `{"prompt":"add a panel","kind":"revise"}`, http.StatusBadRequest)
	admin.call(t, http.MethodPut, queued, `{"prompt":"mine"}`, http.StatusForbidden)
	admin.call(t, http.MethodDelete, queued, "", http.StatusForbidden)
	if err := json.Unmarshal(admin.call(t, http.MethodGet, "/api/v1/chats/"+first.String(), "", http.StatusOK).Body.Bytes(), &read); err != nil || read.Chat.QueuedTurn == nil || read.Chat.QueuedTurn.Kind != "investigate" {
		t.Fatalf("an Admin read %+v, %v", read, err)
	}

	owner.call(t, http.MethodDelete, queued, "", http.StatusNoContent)
	owner.call(t, http.MethodDelete, queued, "", http.StatusNotFound)
	d.Exec(t, `UPDATE agent_requests SET state = 'failed', status = 'failed', failure_code = 'no_finding' WHERE chat_id = $1`, first)
	var refusal struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(owner.call(t, http.MethodPut, queued, `{"prompt":"and the traces?"}`, http.StatusConflict).Body.Bytes(), &refusal); err != nil || refusal.Code != revisions.CodeNoActiveTurn {
		t.Fatalf("refusal %+v, %v", refusal, err)
	}
}
