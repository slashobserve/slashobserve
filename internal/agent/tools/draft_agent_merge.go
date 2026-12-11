package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/studio"
)

const (
	nameMergeAgentDraft = "merge_agent_draft"

	descMergeAgentDraft = "Merge a drafted change into its saved agent, as one new version: the fields the draft moves, the triggers it adds and the triggers it removes, all or nothing. " +
		"Send the draft as it was drafted for this agent, or as edited; the server compares it with the agent again and checks everything the way update_saved_agent and create_agent_trigger do. " +
		"Send every field of the draft, since one left out would clear it, and name in change.remove_triggers every existing trigger the draft leaves out. " +
		"When the agent or one of its triggers moved after the draft was made it answers version_conflict and changes nothing; draft the change again. " +
		"A removed trigger loses its rule state and wake history. Needs the agent's owner or an Admin. Returns the agent."

	schemaMergeAgentDraft = `{"type":"object","properties":{` +
		`"agent_id":{"type":"string","format":"uuid","description":"The saved agent the draft changes."},` +
		`"draft":{"type":"object","description":"A draft that carries a change for this agent."}},` +
		`"required":["agent_id","draft"],"additionalProperties":false}`
)

type BadDraftError struct{ Message string }

func (e *BadDraftError) Error() string { return e.Message }

var ErrNotAChange = &BadDraftError{"this draft is not a change to that saved agent; draft the change for this agent first"}

func init() { registerEntries((*Registry).mergeAgentDraftEntries) }

func (r *Registry) mergeAgentDraftEntries() []entry {
	return []entry{
		{Tool{Name: nameMergeAgentDraft, Description: descMergeAgentDraft, InputSchema: json.RawMessage(schemaMergeAgentDraft), Destructive: true, MinRole: auth.RoleViewer}, r.mergeAgentDraftTool},
	}
}

func (r *Registry) mergeAgentDraftTool(ctx context.Context, input json.RawMessage) (Result, error) {
	var in struct {
		AgentID string     `json:"agent_id"`
		Draft   AgentDraft `json:"draft"`
	}
	if res, ok := decodeInput(input, &in); !ok {
		return res, nil
	}
	saved, err := r.ApplyAgentDraft(ctx, in.AgentID, in.Draft)
	var bad *BadDraftError
	switch {
	case errors.As(err, &bad):
		return invalid("%s", bad.Message), nil
	case errors.Is(err, studio.ErrTriggerNotFound):
		return toolError(studio.CodeVersionConflict, errTriggersMoved.Error()), nil
	case errors.Is(err, studio.ErrNothingChanged):
		return invalid("the draft changes nothing on this agent"), nil
	case err != nil:
		return savedAgentFailure(ctx, err)
	}
	return success(fmt.Sprintf("Merged the change into %s as version %d", saved.Name, saved.Version), studio.JSONOf(saved)), nil
}

func (r *Registry) ApplyAgentDraft(ctx context.Context, agentID string, draft AgentDraft) (studio.Agent, error) {
	if r.deps.SavedAgents == nil {
		return studio.Agent{}, errSavedAgentsNotConfigured
	}
	id, err := db.ParseUUID(agentID)
	if err != nil {
		return studio.Agent{}, studio.ErrNotFound
	}
	if err := draft.mergeable(id); err != nil {
		return studio.Agent{}, err
	}
	principal, _ := auth.FromContext(ctx)
	base, err := r.deps.SavedAgents.ChangeBase(ctx, principal, id)
	if err != nil {
		return studio.Agent{}, err
	}
	if base.Agent.Version != draft.Change.BaseVersion {
		return studio.Agent{}, &studio.InvalidInputError{Code: studio.CodeVersionConflict, Message: fmt.Sprintf("%s moved from version %d to %d after this change was drafted; draft it again", base.Agent.Name, draft.Change.BaseVersion, base.Agent.Version)}
	}
	change := base.Propose(draft.input()).Change
	if removed := draft.Change.RemoveTriggers; slices.ContainsFunc(change.RemoveTriggers, func(t pgtype.UUID) bool { return !slices.Contains(removed, t.String()) }) {
		return studio.Agent{}, errTriggersMoved
	}
	change.BaseVersion = draft.Change.BaseVersion
	return r.deps.SavedAgents.Apply(ctx, principal, id, change)
}

var errTriggersMoved = &studio.InvalidInputError{Code: studio.CodeVersionConflict, Message: "a trigger of the agent changed after this change was drafted, or the draft leaves out a trigger its remove_triggers does not name; draft it again"}

func (d AgentDraft) mergeable(id pgtype.UUID) error {
	if d.Change == nil {
		return ErrNotAChange
	}
	if named, err := db.ParseUUID(d.Change.AgentID); err != nil || named != id {
		return ErrNotAChange
	}
	if strings.TrimSpace(d.Name) == "" || strings.TrimSpace(d.Instructions) == "" || d.DatasourceUIDs == nil || d.FolderIDs == nil || d.Tools == nil || d.Triggers == nil {
		return &BadDraftError{"send the whole draft: name, instructions, datasource_uids, folder_ids, tools and triggers, since a field left out would clear it"}
	}
	for _, folder := range d.FolderIDs {
		if _, err := db.ParseUUID(folder); err != nil {
			return &BadDraftError{fmt.Sprintf("folder id %q is not a uuid", folder)}
		}
	}
	return nil
}
