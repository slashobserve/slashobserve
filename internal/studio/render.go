package studio

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func merge(row dbsqlc.Agent, p Patch) (Input, []string) {
	in := Input{
		Name:           row.Name,
		Instructions:   row.Instructions,
		DatasourceUIDs: row.DatasourceUids,
		FolderIDs:      row.FolderIds,
		Tools:          row.Tools,
		TellUserIDs:    row.TellUserIds,
		TellTeamIDs:    row.TellTeamIds,
		CostCapUSD:     &row.CostCapUsd,
	}
	if row.Model.Valid {
		in.Model = &row.Model.String
	}
	if row.Effort.Valid {
		in.Effort = &row.Effort.String
	}
	var changed []string
	set := func(field string, apply func()) {
		apply()
		changed = append(changed, field)
	}
	if p.Name != nil {
		set("name", func() { in.Name = *p.Name })
	}
	if p.Instructions != nil {
		set("instructions", func() { in.Instructions = *p.Instructions })
	}
	if p.DatasourceUIDs != nil {
		set("datasource_uids", func() { in.DatasourceUIDs = *p.DatasourceUIDs })
	}
	if p.FolderIDs != nil {
		set("folder_ids", func() { in.FolderIDs = *p.FolderIDs })
	}
	if p.Tools != nil {
		set("tools", func() { in.Tools = *p.Tools })
	}
	if p.TellUserIDs != nil {
		set("tell_user_ids", func() { in.TellUserIDs = *p.TellUserIDs })
	}
	if p.TellTeamIDs != nil {
		set("tell_team_ids", func() { in.TellTeamIDs = *p.TellTeamIDs })
	}
	if p.Model != nil {
		set("model", func() { in.Model = p.Model })
	}
	if p.Effort != nil {
		set("effort", func() { in.Effort = p.Effort })
	}
	if p.CostCapUSD != nil {
		set("cost_cap_usd", func() { in.CostCapUSD = p.CostCapUSD })
	}
	return in, changed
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
	out := make([]Agent, len(rows))
	for i, row := range rows {
		out[i] = Agent{
			ID:             row.ID.String(),
			Name:           row.Name,
			Owner:          Owner{Kind: auth.PrincipalKind(row.OwnerKind), ID: row.OwnerID.String(), Name: ownerNames[row.OwnerKind+"/"+row.OwnerID.String()]},
			Instructions:   row.Instructions,
			DatasourceUIDs: row.DatasourceUids,
			FolderIDs:      uuidStrings(row.FolderIds),
			Tools:          row.Tools,
			Tell:           Tell{Users: people(row.TellUserIds, users), Teams: people(row.TellTeamIds, teams)},
			Activation:     row.Activation,
			CostCapUSD:     row.CostCapUsd,
			State:          State(row.State),
			ObservationID:  row.ObservationID.String(),
			CreatedAt:      row.CreatedAt.Time,
			UpdatedAt:      row.UpdatedAt.Time,
			AllowedActions: Machine.Allowed(State(row.State), capabilities(by, row)),
		}
		if row.Model.Valid {
			out[i].Model = &row.Model.String
		}
		if row.Effort.Valid {
			out[i].Effort = &row.Effort.String
		}
	}
	return out, nil
}

func people(ids []pgtype.UUID, names map[pgtype.UUID]string) []Person {
	out := make([]Person, 0, len(ids))
	for _, id := range ids {
		if name, ok := names[id]; ok {
			out = append(out, Person{ID: id.String(), Name: name})
		}
	}
	return out
}
