package revisions

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

type AgentPick struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

type ChosenAgent struct {
	Kind     string
	ID       pgtype.UUID
	Name     string
	Ref      []byte
	Assignee Assignee
}

type AgentRefusal struct {
	Code    string
	Message string
}

func (e *AgentRefusal) Error() string { return e.Message }

type Responders interface {
	ChooseResponder(ctx context.Context, by auth.Principal, pick AgentPick) (context.Context, ChosenAgent, error)
}

func (s *Service) RespondersWith(r Responders) {
	s.responders = r
}

func (s *Service) chooseResponder(ctx context.Context, by auth.Principal, pick AgentPick) (context.Context, ChosenAgent, error) {
	if s.responders == nil {
		return ctx, ChosenAgent{}, ErrAssigneeUnavailable
	}
	return s.responders.ChooseResponder(ctx, by, pick)
}

func (s *Service) rememberResponder(ctx context.Context, started Started, chosen ChosenAgent) error {
	if started.Replayed || !started.ChatID.Valid {
		return nil
	}
	params := dbsqlc.SetChatResponderParams{ID: started.ChatID, ResponderID: chosen.ID, ResponderRef: chosen.Ref}
	if err := s.db.Queries().SetChatResponder(ctx, params); err != nil {
		return fmt.Errorf("set the new chat's responder: %w", err)
	}
	return nil
}

func refusalReplyFor(err error) (Reply, bool) {
	var refusal *AgentRefusal
	if !errors.As(err, &refusal) {
		return Reply{}, false
	}
	return Reply{Status: http.StatusUnprocessableEntity, Code: refusal.Code, Message: refusal.Message}, true
}

type startedAgentJSON struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

type agentRequestStartedJSON struct {
	Request  agentRequestJSON  `json:"request"`
	Delivery string            `json:"delivery"`
	Agent    *startedAgentJSON `json:"agent"`
}

const (
	deliveryRun           = "run"
	deliveryWaitsForAgent = "waits_for_agent"
)

func newStartedJSON(view agentRequestJSON, started Started, chosen *ChosenAgent) agentRequestStartedJSON {
	out := agentRequestStartedJSON{Request: view, Delivery: deliveryRun}
	if !assigneeOf(started.Run).builtin() {
		out.Delivery = deliveryWaitsForAgent
	}
	if chosen != nil {
		out.Agent = &startedAgentJSON{Kind: chosen.Kind, ID: chosen.ID.String(), Name: chosen.Name}
	}
	return out
}
