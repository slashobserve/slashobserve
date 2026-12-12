package conversations

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

const (
	visibilityPrivate   = "private"
	CodeFieldNotAllowed = "field_not_allowed"
	CodeChatNotPostable = "chat_not_postable"
)

type PostInput struct {
	ChatID    pgtype.UUID
	ThreadID  pgtype.UUID
	Body      string
	Kind      *string
	BlockID   *string
	ReplyToID *string
	To        To
	ClientID  pgtype.UUID
	Model     *string
	Effort    *string
	TimeZone  *string
	Context   []revisions.ContextRef
}

type Posted struct {
	ChatID         string
	MessageID      string
	ThreadID       string
	Run            *PostedRun
	Refusal        *RunRefusal
	To             To
	Replayed       bool
	ContextDropped int
}

type PostedRun struct {
	ID           string
	Status       string
	AssignedKind string
}

type StartFailure struct{ Err error }

func (e *StartFailure) Error() string { return e.Err.Error() }

func (e *StartFailure) Unwrap() error { return e.Err }

func (a *Asks) Post(ctx context.Context, by auth.Principal, in PostInput) (Posted, error) {
	q := a.service.db.Queries()
	chatID := in.ChatID
	if !chatID.Valid {
		place, err := q.GetMessagePlace(ctx, in.ThreadID)
		if errors.Is(err, pgx.ErrNoRows) {
			return Posted{}, ErrNotFound
		}
		if err != nil {
			return Posted{}, fmt.Errorf("read the thread's chat: %w", err)
		}
		chatID = place.ConversationID
	}
	chat, err := q.GetPostConversation(ctx, chatID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Posted{}, ErrNotFound
	}
	if err != nil {
		return Posted{}, fmt.Errorf("read the chat: %w", err)
	}
	if chat.Visibility == visibilityPrivate {
		return a.postPrivate(ctx, by, chat.ID, in)
	}
	return a.postShared(ctx, by, chat, in)
}

func (a *Asks) postPrivate(ctx context.Context, by auth.Principal, chatID pgtype.UUID, in PostInput) (Posted, error) {
	if in.BlockID != nil || in.ReplyToID != nil {
		return Posted{}, fieldNotAllowed("block_id and reply_to_id apply only to a shared chat's threads")
	}
	id := chatID.String()
	req := revisions.StartRequest{Prompt: &in.Body, ChatID: &id, Kind: in.Kind, TimeZone: in.TimeZone, Context: in.Context, Model: in.Model, Effort: in.Effort}
	if in.ThreadID.Valid {
		thread := in.ThreadID.String()
		req.ThreadID = &thread
	}
	if in.ClientID.Valid {
		client := in.ClientID.String()
		req.ClientID = &client
	}
	started, err := a.queue.Start(ctx, by, req)
	if err != nil {
		return Posted{}, &StartFailure{Err: err}
	}
	out := Posted{
		ChatID:         id,
		MessageID:      started.MessageID.String(),
		Run:            &PostedRun{ID: started.ID.String(), Status: started.Status, AssignedKind: started.AssignedKind},
		To:             ToAgent,
		Replayed:       started.Replayed,
		ContextDropped: started.ContextDropped,
	}
	if in.ThreadID.Valid {
		out.ThreadID = in.ThreadID.String()
	}
	return out, nil
}

func (a *Asks) postShared(ctx context.Context, by auth.Principal, chat dbsqlc.GetPostConversationRow, in PostInput) (Posted, error) {
	if chat.AgentID.Valid {
		return a.postAgentChat(ctx, by, chat, in)
	}
	target, ok := sharedTargetOf(chat)
	if !ok {
		return Posted{}, &InvalidInputError{Code: CodeChatNotPostable, Message: "messages are posted only in a dashboard's, observation's or proposal's shared chat"}
	}
	if in.Kind != nil {
		return Posted{}, fieldNotAllowed("kind applies only to a private chat; in a shared chat, mention the agent that should answer")
	}
	var replyTo pgtype.UUID
	if in.ThreadID.Valid {
		root, err := a.service.db.Queries().GetThreadRootInChat(ctx, dbsqlc.GetThreadRootInChatParams{MessageID: in.ThreadID, ConversationID: chat.ID})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Posted{}, fmt.Errorf("check the thread: %w", err)
		}
		if !root.Valid {
			return Posted{}, &InvalidInputError{Code: CodeWrongThread, Message: "thread_id is not a thread of this chat"}
		}
		in.ThreadID = root
		replyTo = root
		if threadID, err := a.service.db.Queries().GetThreadIDOfRoot(ctx, root); err == nil {
			replyTo = threadID
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return Posted{}, fmt.Errorf("read the thread's id: %w", err)
		}
	}
	ctx, err := a.withChoice(ctx, by, target, in)
	if err != nil {
		return Posted{}, &StartFailure{Err: err}
	}
	var sent Sent
	if in.ThreadID.Valid {
		sent, err = a.Reply(ctx, by, replyTo, ReplyInput{Body: in.Body, BlockID: in.BlockID, ReplyToID: in.ReplyToID, ClientID: in.ClientID}, in.To)
	} else {
		sent, err = a.Open(ctx, by, OpenInput{Target: target, BlockID: in.BlockID, ClientID: in.ClientID, Body: in.Body}, in.To)
	}
	if err != nil {
		return Posted{}, err
	}
	out := Posted{
		ChatID:         chat.ID.String(),
		MessageID:      sent.Message.ID,
		Refusal:        sent.Refusal,
		To:             sent.To,
		Replayed:       sent.Replayed,
		ContextDropped: revisions.ContextDroppedOf(ctx),
	}
	if in.ThreadID.Valid {
		out.ThreadID = in.ThreadID.String()
	}
	if sent.Run != nil {
		out.Run = &PostedRun{ID: sent.Run.ID, Status: sent.Run.Status, AssignedKind: sent.Run.AssignedKind}
	}
	return out, nil
}

func (a *Asks) withChoice(ctx context.Context, by auth.Principal, target Target, in PostInput) (context.Context, error) {
	if in.TimeZone != nil {
		ctx = withRequestZone(ctx, in.TimeZone)
	}
	if in.Model == nil && in.Effort == nil && len(in.Context) == 0 {
		return ctx, nil
	}
	ctx, err := a.queue.WithRequestedChoice(ctx, in.Model, in.Effort)
	if err != nil || len(in.Context) == 0 {
		return ctx, err
	}
	return a.queue.WithRequestedContext(revisions.WithContextSubject(ctx, string(target.Kind), target.ID), by, in.Context)
}

func sharedTargetOf(chat dbsqlc.GetPostConversationRow) (Target, bool) {
	switch {
	case chat.DashboardID.Valid:
		return Target{Kind: KindDashboard, ID: chat.DashboardID}, true
	case chat.ObservationID.Valid:
		return Target{Kind: KindObservation, ID: chat.ObservationID}, true
	case chat.ProposalID.Valid:
		return Target{Kind: KindProposal, ID: chat.ProposalID}, true
	}
	return Target{}, false
}

func fieldNotAllowed(message string) error {
	return &InvalidInputError{Code: CodeFieldNotAllowed, Message: message}
}
