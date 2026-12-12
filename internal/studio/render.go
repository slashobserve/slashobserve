package studio

import (
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func merge(row dbsqlc.Agent, p Patch) Input {
	in := Input{
		Name:           row.Name,
		Instructions:   row.Instructions.String,
		DatasourceUIDs: row.DatasourceUids,
		FolderIDs:      row.FolderIds,
		Tools:          row.Tools,
		TellUserIDs:    row.TellUserIds,
		TellTeamIDs:    row.TellTeamIds,
		CostCapUSD:     &row.CostCapUsd,
		MonthlyCapUSD:  &row.MonthlyCapUsd,
	}
	in.Model, in.Effort = textPtr(row.Model), textPtr(row.Effort)
	if p.Name != nil {
		in.Name = *p.Name
	}
	if p.Instructions != nil {
		in.Instructions = *p.Instructions
	}
	if p.DatasourceUIDs != nil {
		in.DatasourceUIDs = *p.DatasourceUIDs
	}
	if p.FolderIDs != nil {
		in.FolderIDs = *p.FolderIDs
	}
	if p.Tools != nil {
		in.Tools = *p.Tools
	}
	if p.TellUserIDs != nil {
		in.TellUserIDs = *p.TellUserIDs
	}
	if p.TellTeamIDs != nil {
		in.TellTeamIDs = *p.TellTeamIDs
	}
	if p.Model != nil {
		in.Model = p.Model
	}
	if p.Effort != nil {
		in.Effort = p.Effort
	}
	if p.CostCapUSD != nil {
		in.CostCapUSD = p.CostCapUSD
	}
	if p.MonthlyCapUSD != nil {
		in.MonthlyCapUSD = p.MonthlyCapUSD
	}
	return in
}

func storedOf(row dbsqlc.Agent) checked {
	out := checked{
		name: row.Name, instructions: row.Instructions.String, datasources: row.DatasourceUids, folders: row.FolderIds, tools: row.Tools,
		tellUsers: row.TellUserIds, tellTeams: row.TellTeamIds, costCap: row.CostCapUsd, monthlyCap: row.MonthlyCapUsd,
	}
	out.model, out.effort = textPtr(row.Model), textPtr(row.Effort)
	return out
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func (c checked) differences(from checked) []string {
	var changed []string
	for _, f := range []struct {
		field string
		same  bool
	}{
		{"name", c.name == from.name},
		{"instructions", c.instructions == from.instructions},
		{"datasource_uids", slices.Equal(c.datasources, from.datasources)},
		{"folder_ids", slices.Equal(c.folders, from.folders)},
		{"tools", slices.Equal(c.tools, from.tools)},
		{"tell_user_ids", slices.Equal(c.tellUsers, from.tellUsers)},
		{"tell_team_ids", slices.Equal(c.tellTeams, from.tellTeams)},
		{"model", equalText(c.model, from.model)},
		{"effort", equalText(c.effort, from.effort)},
		{"cost_cap_usd", c.costCap == from.costCap},
		{"monthly_cap_usd", c.monthlyCap == from.monthlyCap},
	} {
		if !f.same {
			changed = append(changed, f.field)
		}
	}
	return changed
}

func equalText(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (s *Service) one(ctx context.Context, by auth.Principal, row dbsqlc.Agent) (Agent, error) {
	out, err := s.render(ctx, by, []dbsqlc.Agent{row})
	if err != nil {
		return Agent{}, err
	}
	return out[0], nil
}

func uuidStrings(ids []pgtype.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}

func (s *Service) render(ctx context.Context, by auth.Principal, rows []dbsqlc.Agent) ([]Agent, error) {
	var owners, tellUsers, tellTeams []pgtype.UUID
	for _, row := range rows {
		owners = append(owners, row.OwnerID)
		tellUsers = append(tellUsers, row.TellUserIds...)
		tellTeams = append(tellTeams, row.TellTeamIds...)
	}
	q := s.store.db.Queries()
	ownerRows, err := q.SavedAgentOwnerNames(ctx, owners)
	if err != nil {
		return nil, fmt.Errorf("look up the owners of saved agents: %w", err)
	}
	userRows, err := q.SavedAgentTellUsers(ctx, tellUsers)
	if err != nil {
		return nil, fmt.Errorf("look up the people saved agents tell: %w", err)
	}
	teamRows, err := q.SavedAgentTellTeams(ctx, tellTeams)
	if err != nil {
		return nil, fmt.Errorf("look up the teams saved agents tell: %w", err)
	}
	ownerNames := map[string]string{}
	for _, o := range ownerRows {
		ownerNames[o.Kind+"/"+o.ID.String()] = o.Name
	}
	users := map[pgtype.UUID]string{}
	for _, u := range userRows {
		users[u.ID] = u.Name
	}
	teams := map[pgtype.UUID]string{}
	for _, t := range teamRows {
		teams[t.ID] = t.Name
	}
	spends, err := s.spendOf(ctx, rows)
	if err != nil {
		return nil, err
	}
	chats, err := s.chatsOf(ctx, rows)
	if err != nil {
		return nil, err
	}
	out := make([]Agent, len(rows))
	for i, row := range rows {
		state, reason, actions := State(row.State), "", offeredActions(Machine.Allowed(State(row.State), capabilities(by, row)))
		if s.offFor(ctx, row) && (state == StateActive || state == StatePausedBudget || state == StatePausedAdmin) {
			state, reason = StatePausedAdmin, ReasonBuiltinAgentOff
			actions = slices.DeleteFunc(actions, func(a Action) bool { return a == ActionRun })
		}
		out[i] = Agent{
			ID:             row.ID.String(),
			Name:           row.Name,
			Owner:          Owner{Kind: auth.PrincipalKind(row.OwnerKind), ID: row.OwnerID.String(), Name: ownerNames[row.OwnerKind+"/"+row.OwnerID.String()]},
			Instructions:   row.Instructions.String,
			DatasourceUIDs: row.DatasourceUids,
			FolderIDs:      uuidStrings(row.FolderIds),
			Tools:          row.Tools,
			Tell:           Tell{Users: people(row.TellUserIds, users), Teams: people(row.TellTeamIds, teams)},
			Activation:     row.Activation,
			CostCapUSD:     row.CostCapUsd,
			MonthlyCapUSD:  row.MonthlyCapUsd,
			SpentUSD:       spends[row.ID].spent,
			State:          state,
			StateReason:    reason,
			StateChangedAt: row.StateChangedAt.Time,
			ObservationID:  row.ObservationID.String(),
			ChatID:         chats[row.ID],
			Version:        int(row.Version),
			CreatedAt:      row.CreatedAt.Time,
			UpdatedAt:      row.UpdatedAt.Time,
			AllowedActions: actions,
			Protocol:       row.Protocol,
			A2A:            a2aOf(row),
		}
		out[i].Model, out[i].Effort = textPtr(row.Model), textPtr(row.Effort)
	}
	return out, nil
}

func (s *Service) chatsOf(ctx context.Context, rows []dbsqlc.Agent) (map[pgtype.UUID]string, error) {
	ids := make([]pgtype.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	found, err := s.store.db.Queries().SavedAgentChatIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("look up the chats of saved agents: %w", err)
	}
	out := make(map[pgtype.UUID]string, len(found))
	for _, chat := range found {
		out[chat.AgentID] = chat.ID.String()
	}
	return out, nil
}

func offeredActions(all []Action) []Action {
	return slices.DeleteFunc(all, func(a Action) bool {
		return a == ActionPauseAll || a == ActionResumeAll
	})
}

func people(ids []pgtype.UUID, names map[pgtype.UUID]string) []Person {
	out := make([]Person, 0, len(ids))
	for _, id := range ids {
		out = append(out, Person{ID: id.String(), Name: names[id]})
	}
	return out
}
