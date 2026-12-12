package conversations

import (
	"errors"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func (r *ask) answerAsked(q *dbsqlc.Queries, thread Thread, message Message, agent revisions.Assignee, prompt string) (bool, error) {
	if agent.Kind != revisions.AssignA2A || !agent.ID.Valid {
		return false, nil
	}
	threadID, err := db.ParseUUID(thread.ID)
	if err != nil {
		return false, err
	}
	home, err := homeOf(r.ctx, q, threadID)
	if err != nil || !home.root.Valid {
		return false, err
	}
	waiting, err := r.asks.queue.LockAsked(r.ctx, q, r.by, agent.ID, home.conversation, home.root)
	switch {
	case errors.Is(err, revisions.ErrNothingAsked):
		return false, nil
	case errors.Is(err, revisions.ErrAssigneeUnavailable):
		r.refusal = &RunRefusal{Code: RefusalNotYourAgent, Message: notYourAgentMessage(agent)}
		return true, nil
	case err != nil:
		return false, err
	}
	messageID, err := db.ParseUUID(message.ID)
	if err != nil {
		return false, err
	}
	resumed, err := r.asks.queue.AnswerAsked(r.ctx, q, waiting, revisions.Answer{MessageID: messageID, Text: prompt})
	switch {
	case errors.Is(err, revisions.ErrNothingAsked):
		return false, nil
	case err != nil:
		return false, err
	}
	r.queuedRun = &StartedRun{ID: resumed.ID.String(), Status: resumed.Status, AssignedKind: resumed.AssignedKind}
	return true, nil
}
