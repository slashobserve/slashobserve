package tools

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/studio"
)

func (r *Registry) changeBase(ctx context.Context, principal auth.Principal, in AgentDraftInput, previous *AgentDraft) (*studio.Base, *AgentDraft, error) {
	agentID, version := in.AgentID, in.BaseVersion
	if previous != nil && previous.Change != nil {
		switch {
		case agentID == "":
			agentID = previous.Change.AgentID
		case agentID != previous.Change.AgentID:
			return nil, nil, invalidDraftf("previous is a change to another saved agent than agent_id")
		}
		if version == nil {
			version = &previous.Change.BaseVersion
		}
	}
	if agentID == "" {
		if version != nil {
			return nil, nil, invalidDraftf("base_version needs agent_id")
		}
		return nil, previous, nil
	}
	if in.BuildNew {
		return nil, nil, invalidDraftf("build_new is for a new agent, not a change to agent_id")
	}
	id, err := db.ParseUUID(agentID)
	if err != nil {
		return nil, nil, invalidDraftf("agent_id must be the id of a saved agent")
	}
	base, err := r.deps.SavedAgents.ChangeBase(ctx, principal, id)
	if err != nil {
		return nil, nil, err
	}
	if version != nil && *version != base.Agent.Version {
		return nil, nil, &studio.InvalidInputError{Code: studio.CodeVersionConflict, Message: fmt.Sprintf("%s moved from version %d to %d; draft the change again from version %d", base.Agent.Name, *version, base.Agent.Version, base.Agent.Version)}
	}
	if previous == nil {
		start := draftOf(base)
		previous = &start
	}
	return &base, previous, nil
}

func draftOf(base studio.Base) AgentDraft {
	a := base.Agent
	triggers := make([]studio.TriggerRequest, len(base.Triggers))
	for i, t := range base.Triggers {
		triggers[i] = studio.TriggerRequestOf(t)
	}
	return AgentDraft{
		Name: a.Name, Instructions: a.Instructions,
		DatasourceUIDs: nonNilStrings(a.DatasourceUIDs), FolderIDs: nonNilStrings(a.FolderIDs), Tools: nonNilStrings(a.Tools),
		Triggers: triggers, CostCapUSD: a.CostCapUSD, MonthlyCapUSD: a.MonthlyCapUSD,
		ActsAs:   AgentActsAs{Kind: string(a.Owner.Kind), ID: a.Owner.ID, Name: a.Owner.Name},
		WritesTo: AgentWritesTo{ObservationTitle: a.Name},
		Changed:  []string{}, LeftOut: []string{},
	}
}

func changeDraft(draft AgentDraft, previous *AgentDraft, base studio.Base) AgentDraftResult {
	draft.Number = previous.Number + 1
	draft.Changed = changedFields(*previous, draft)
	draft.ActsAs = AgentActsAs{Kind: string(base.Agent.Owner.Kind), ID: base.Agent.Owner.ID, Name: base.Agent.Owner.Name}
	proposal := base.Propose(draft.input())
	change := AgentChange{
		AgentID: base.Agent.ID, BaseVersion: proposal.Change.BaseVersion,
		Fields: nonNilStrings(proposal.Fields), AddTriggers: []studio.TriggerRequest{}, RemoveTriggers: []string{},
	}
	for _, i := range proposal.Added {
		change.AddTriggers = append(change.AddTriggers, draft.Triggers[i])
	}
	for _, id := range proposal.Change.RemoveTriggers {
		change.RemoveTriggers = append(change.RemoveTriggers, id.String())
	}
	draft.Change = &change
	return AgentDraftResult{Draft: &draft, Existing: []ExistingAgent{}}
}

func (r *Registry) checkDraft(ctx context.Context, principal auth.Principal, self pgtype.UUID, in studio.Input) error {
	if self.Valid {
		return r.deps.SavedAgents.CheckFor(ctx, principal, self, in)
	}
	return r.deps.SavedAgents.Check(ctx, principal, in)
}
