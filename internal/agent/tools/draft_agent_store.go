package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/studio"
)

type storedAgentDraft struct {
	Agent AgentDraft `json:"agent"`
}

type AgentDraftEdit struct {
	Name           *string                  `json:"name"`
	Instructions   *string                  `json:"instructions"`
	DatasourceUIDs *[]string                `json:"datasource_uids"`
	FolderIDs      *[]string                `json:"folder_ids"`
	Tools          *[]string                `json:"tools"`
	TellUserIDs    *[]string                `json:"tell_user_ids"`
	TellTeamIDs    *[]string                `json:"tell_team_ids"`
	Model          *string                  `json:"model"`
	Effort         *string                  `json:"effort"`
	Triggers       *[]studio.TriggerRequest `json:"triggers"`
	CostCapUSD     *float64                 `json:"cost_cap_usd"`
	MonthlyCapUSD  *float64                 `json:"monthly_cap_usd"`
	WindowSeconds  *int64                   `json:"window_seconds"`
}

func (e AgentDraftEdit) empty() bool {
	return e.Name == nil && e.Instructions == nil && e.DatasourceUIDs == nil && e.FolderIDs == nil && e.Tools == nil &&
		e.TellUserIDs == nil && e.TellTeamIDs == nil && e.Model == nil && e.Effort == nil && e.Triggers == nil &&
		e.CostCapUSD == nil && e.MonthlyCapUSD == nil
}

func (e AgentDraftEdit) applyTo(d *AgentDraft) {
	if e.Name != nil {
		d.Name = strings.TrimSpace(*e.Name)
		d.WritesTo = AgentWritesTo{ObservationTitle: d.Name}
	}
	if e.Instructions != nil {
		d.Instructions = strings.TrimSpace(*e.Instructions)
	}
	if e.DatasourceUIDs != nil {
		d.DatasourceUIDs = nonNilStrings(*e.DatasourceUIDs)
	}
	if e.FolderIDs != nil {
		d.FolderIDs = nonNilStrings(*e.FolderIDs)
	}
	if e.Tools != nil {
		d.Tools = nonNilStrings(*e.Tools)
	}
	if e.TellUserIDs != nil {
		d.TellUserIDs = nonNilStrings(*e.TellUserIDs)
	}
	if e.TellTeamIDs != nil {
		d.TellTeamIDs = nonNilStrings(*e.TellTeamIDs)
	}
	if e.Model != nil {
		model := *e.Model
		d.Model = &model
	}
	if e.Effort != nil {
		effort := *e.Effort
		d.Effort = &effort
	}
	if e.Triggers != nil {
		d.Triggers = make([]studio.TriggerRequest, len(*e.Triggers))
		for i, t := range *e.Triggers {
			t.State = nil
			d.Triggers[i] = t
		}
	}
	if e.CostCapUSD != nil {
		d.CostCapUSD = *e.CostCapUSD
	}
	if e.MonthlyCapUSD != nil {
		d.MonthlyCapUSD = *e.MonthlyCapUSD
	}
}

func (r *Registry) recordAgentDraft(ctx context.Context, principal auth.Principal, draft *AgentDraft, stats draftStats) error {
	body, err := json.Marshal(storedAgentDraft{Agent: *draft})
	if err != nil {
		return fmt.Errorf("encode the draft: %w", err)
	}
	usage, err := json.Marshal(revisions.Usage{
		InputTokens: stats.usage.InputTokens, OutputTokens: stats.usage.OutputTokens,
		CacheReadTokens: stats.usage.CacheReadTokens, CacheWriteTokens: stats.usage.CacheWriteTokens,
		ModelCalls: stats.calls, CostUSD: stats.costUSD(),
	})
	if err != nil {
		return fmt.Errorf("encode the draft usage: %w", err)
	}
	record := studio.NewDraft{Body: body, Usage: usage}
	if draft.Change != nil {
		agent, err := db.ParseUUID(draft.Change.AgentID)
		if err != nil {
			return fmt.Errorf("draft agent id: %w", err)
		}
		record.AgentID, record.BaseVersion = agent, draft.Change.BaseVersion
	}
	runID, err := r.deps.SavedAgents.RecordDraft(ctx, principal, record)
	if err != nil {
		return err
	}
	draft.RunID = runID
	return nil
}

func (r *Registry) storedDraft(ctx context.Context, principal auth.Principal, runID string) (studio.StoredDraft, AgentDraft, error) {
	id, err := db.ParseUUID(runID)
	if err != nil {
		return studio.StoredDraft{}, AgentDraft{}, studio.ErrDraftNotFound
	}
	stored, err := r.deps.SavedAgents.ReadDraft(ctx, principal, id)
	if err != nil {
		return studio.StoredDraft{}, AgentDraft{}, err
	}
	var body storedAgentDraft
	if err := json.Unmarshal(stored.Body, &body); err != nil {
		return studio.StoredDraft{}, AgentDraft{}, fmt.Errorf("decode the stored draft: %w", err)
	}
	body.Agent.RunID = stored.RunID
	return stored, body.Agent, nil
}

func (r *Registry) EditAgentDraft(ctx context.Context, runID string, edit AgentDraftEdit) (AgentDraft, error) {
	if r.deps.SavedAgents == nil {
		return AgentDraft{}, errSavedAgentsNotConfigured
	}
	principal, _ := auth.FromContext(ctx)
	if !principal.Role.AtLeast(auth.RoleEditor) {
		return AgentDraft{}, r.deps.SavedAgents.Check(ctx, principal, studio.Input{})
	}
	if edit.empty() {
		return AgentDraft{}, invalidDraftf("send at least one field of the draft to change")
	}
	window, err := draftWindow(edit.WindowSeconds)
	if err != nil {
		return AgentDraft{}, err
	}
	stored, before, err := r.storedDraft(ctx, principal, runID)
	if err != nil {
		return AgentDraft{}, err
	}
	var base *studio.Base
	if stored.AgentID != "" {
		if base, err = r.currentBase(ctx, principal, stored); err != nil {
			return AgentDraft{}, err
		}
	}
	after := before
	edit.applyTo(&after)
	if err := after.checkTellIDs(); err != nil {
		return AgentDraft{}, err
	}
	if err := r.checkDraft(ctx, principal, base, after.input()); err != nil {
		return AgentDraft{}, err
	}
	after.EditedBy = &AgentActsAs{Kind: string(principal.Kind), ID: principal.ID, Name: principal.Name}
	if base != nil {
		result, err := changeDraft(after, &before, *base)
		if err != nil {
			return AgentDraft{}, err
		}
		after = *result.Draft
	} else {
		after.Number = before.Number + 1
		after.Changed = changedFields(before, after)
	}
	body, err := json.Marshal(storedAgentDraft{Agent: after})
	if err != nil {
		return AgentDraft{}, fmt.Errorf("encode the draft: %w", err)
	}
	if err := r.deps.SavedAgents.WriteDraft(ctx, stored, body); err != nil {
		return AgentDraft{}, err
	}
	after.WindowSeconds = int(window / time.Second)
	after.Backtests = []DraftBacktest{}
	if edit.Triggers != nil {
		after.Backtests = r.backtestDraft(ctx, principal, after, window)
	}
	return after, nil
}

func (r *Registry) currentBase(ctx context.Context, principal auth.Principal, stored studio.StoredDraft) (*studio.Base, error) {
	agent, err := db.ParseUUID(stored.AgentID)
	if err != nil {
		return nil, studio.ErrDraftNotFound
	}
	base, err := r.deps.SavedAgents.ChangeBase(ctx, principal, agent)
	if err != nil {
		return nil, err
	}
	if base.Agent.Version != stored.BaseVersion {
		return nil, movedPastDraft(base.Agent, stored.BaseVersion)
	}
	return &base, nil
}

func movedPastDraft(agent studio.Agent, drafted int) error {
	return &studio.InvalidInputError{Code: studio.CodeVersionConflict, Message: fmt.Sprintf("%s moved from version %d to %d after this change was drafted; draft it again", agent.Name, drafted, agent.Version)}
}

func (r *Registry) ApplyAgentDraftRun(ctx context.Context, agentID, runID string, baseVersion *int) (studio.Agent, error) {
	if r.deps.SavedAgents == nil {
		return studio.Agent{}, errSavedAgentsNotConfigured
	}
	principal, _ := auth.FromContext(ctx)
	_, draft, err := r.storedDraft(ctx, principal, runID)
	if err != nil {
		return studio.Agent{}, err
	}
	if baseVersion != nil && draft.Change != nil && *baseVersion != draft.Change.BaseVersion {
		return studio.Agent{}, &studio.InvalidInputError{Code: studio.CodeVersionConflict, Message: fmt.Sprintf("this draft was made from version %d, not %d; draft the change again", draft.Change.BaseVersion, *baseVersion)}
	}
	return r.ApplyAgentDraft(ctx, agentID, draft)
}
