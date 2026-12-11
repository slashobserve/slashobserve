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

const protocolA2A = "a2a"

func (a *Asks) postAgentChat(ctx context.Context, by auth.Principal, chat dbsqlc.GetPostConversationRow, in PostInput) (Posted, error) {
	observation, err := a.agentObservation(ctx, by, chat.AgentID)
	if err != nil {
		return Posted{}, err
	}
	switch {
	case in.ThreadID.Valid:
		return Posted{}, &InvalidInputError{Code: CodeChatNotPostable, Message: "a saved agent's chat takes questions at its top level; its run threads take no replies"}
	case in.Kind != nil:
		return Posted{}, fieldNotAllowed("kind applies only to a private chat; a question in a saved agent's chat is an ask")
	case in.BlockID != nil || in.ReplyToID != nil:
		return Posted{}, fieldNotAllowed("block_id and reply_to_id apply only to an observation's shared chat threads")
	case in.To == ToEveryone:
		return Posted{}, fieldNotAllowed("a message in a saved agent's chat is a question for Observer; to everyone is not supported")
	}
	id, kind := observation.String(), revisions.KindAsk
	req := revisions.StartRequest{
		Prompt: &in.Body, Kind: &kind, ObservationID: &id, TimeZone: in.TimeZone, Context: in.Context, Model: in.Model, Effort: in.Effort,
	}
	if in.ClientID.Valid {
		client := in.ClientID.String()
		req.ClientID = &client
	}
	started, err := a.queue.Start(revisions.WithPost(ctx, revisions.Post{ConversationID: chat.ID, Kind: revisions.PostMessage}), by, req)
	if err != nil {
		return Posted{}, &StartFailure{Err: err}
	}
	return Posted{
		ChatID:         chat.ID.String(),
		MessageID:      started.MessageID.String(),
		Run:            &PostedRun{ID: started.ID.String(), Status: started.Status, AssignedKind: started.AssignedKind},
		To:             ToAgent,
		Replayed:       started.Replayed,
		ContextDropped: started.ContextDropped,
	}, nil
}

func (a *Asks) agentObservation(ctx context.Context, by auth.Principal, agent pgtype.UUID) (pgtype.UUID, error) {
	row, err := a.service.db.Queries().GetSavedAgent(ctx, agent)
	if errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, ErrNotFound
	}
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("read the chat's saved agent: %w", err)
	}
	owner := string(by.Kind) == row.OwnerKind && by.ID == row.OwnerID.String()
	if !owner && by.Role != auth.RoleAdmin {
		if !row.ObservationID.Valid {
			return pgtype.UUID{}, ErrNotFound
		}
		placed, err := a.service.observations.Access(ctx, by, row.ObservationID)
		switch {
		case isHidden(err), err == nil && !placed.Abilities.View:
			return pgtype.UUID{}, ErrNotFound
		case err != nil:
			return pgtype.UUID{}, err
		}
	}
	if row.Protocol == protocolA2A || !row.ObservationID.Valid {
		return pgtype.UUID{}, &InvalidInputError{Code: CodeChatNotPostable, Message: "this agent's chat takes no questions: it answers through its own runs"}
	}
	return row.ObservationID, nil
}
