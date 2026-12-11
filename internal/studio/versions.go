package studio

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/paging"
)

type TriggerDefinition struct {
	ID              string          `json:"id"`
	Kind            string          `json:"kind"`
	Filter          json.RawMessage `json:"filter"`
	CooldownSeconds int             `json:"cooldown_seconds"`
}

type Definition struct {
	Name           string              `json:"name"`
	Instructions   string              `json:"instructions"`
	DatasourceUIDs []string            `json:"datasource_uids"`
	FolderIDs      []string            `json:"folder_ids"`
	Tools          []string            `json:"tools"`
	TellUserIDs    []string            `json:"tell_user_ids"`
	TellTeamIDs    []string            `json:"tell_team_ids"`
	Model          *string             `json:"model"`
	Effort         *string             `json:"effort"`
	CostCapUSD     float64             `json:"cost_cap_usd"`
	MonthlyCapUSD  float64             `json:"monthly_cap_usd"`
	Triggers       []TriggerDefinition `json:"triggers"`
	A2A            *a2aJSON            `json:"a2a"`
}

type snapshot struct {
	agent    dbsqlc.Agent
	triggers []dbsqlc.AgentTrigger
}

func snapshotOf(ctx context.Context, q *dbsqlc.Queries, agent dbsqlc.Agent) (snapshot, error) {
	triggers, err := q.ListAgentTriggers(ctx, agent.ID)
	if err != nil {
		return snapshot{}, fmt.Errorf("list the triggers of a saved agent: %w", err)
	}
	return snapshot{agent: agent, triggers: triggers}, nil
}

func (s snapshot) definition() Definition {
	a := s.agent
	out := Definition{
		Name:           a.Name,
		Instructions:   a.Instructions.String,
		DatasourceUIDs: nonNil(a.DatasourceUids),
		FolderIDs:      nonNil(uuidStrings(a.FolderIds)),
		Tools:          nonNil(a.Tools),
		TellUserIDs:    nonNil(uuidStrings(a.TellUserIds)),
		TellTeamIDs:    nonNil(uuidStrings(a.TellTeamIds)),
		Model:          textPtr(a.Model),
		Effort:         textPtr(a.Effort),
		CostCapUSD:     a.CostCapUsd,
		MonthlyCapUSD:  a.MonthlyCapUsd,
		Triggers:       make([]TriggerDefinition, len(s.triggers)),
		A2A:            a2aJSONOf(a2aOf(a)),
	}
	for i, t := range s.triggers {
		out.Triggers[i] = TriggerDefinition{ID: t.ID.String(), Kind: t.Kind, Filter: json.RawMessage(t.Filter), CooldownSeconds: int(t.CooldownSeconds)}
	}
	return out
}

func recordVersion(ctx context.Context, q *dbsqlc.Queries, before, after snapshot, changed []string) error {
	return record(ctx, q, auditUpdate, after.agent, map[string]any{
		"changed":   changed,
		"from_name": before.agent.Name,
		"version":   int(after.agent.Version),
		"before":    before.definition(),
		"after":     after.definition(),
	})
}

func (s *store) bumpingTriggers(ctx context.Context, q *dbsqlc.Queries, current dbsqlc.Agent, change func() error) error {
	before, err := snapshotOf(ctx, q, current)
	if err != nil {
		return err
	}
	if err := change(); err != nil {
		return err
	}
	bumped, err := q.BumpSavedAgentVersion(ctx, current.ID)
	if err != nil {
		return fmt.Errorf("bump the version of a saved agent: %w", err)
	}
	after, err := snapshotOf(ctx, q, bumped)
	if err != nil {
		return err
	}
	return recordVersion(ctx, q, before, after, []string{"triggers"})
}

type VersionActor struct {
	Kind string
	ID   string
	Name string
}

type Version struct {
	ID      string
	Version *int
	At      time.Time
	Actor   VersionActor
	Changed []string
	Before  *Definition
	After   *Definition
}

type VersionListing struct {
	Versions []Version
	Total    int
	Window   httpapi.OffsetPage
}

type versionData struct {
	Version *int        `json:"version"`
	Changed []string    `json:"changed"`
	Before  *Definition `json:"before"`
	After   *Definition `json:"after"`
}

func versionOf(row dbsqlc.ListSavedAgentVersionsRow) (Version, error) {
	var data versionData
	if err := json.Unmarshal(row.Data, &data); err != nil {
		return Version{}, fmt.Errorf("read the data of audit event %s: %w", row.ID, err)
	}
	out := Version{
		ID:      row.ID.String(),
		Version: data.Version,
		At:      row.OccurredAt.Time,
		Actor:   VersionActor{Kind: row.ActorKind, Name: row.ActorName.String},
		Changed: data.Changed,
		Before:  data.Before,
		After:   data.After,
	}
	if row.ActorID.Valid {
		out.Actor.ID = row.ActorID.String()
	}
	return out, nil
}

func (s *Service) Versions(ctx context.Context, by auth.Principal, id pgtype.UUID, page httpapi.PageRequest) (VersionListing, error) {
	if _, err := s.open(ctx, by, id); err != nil {
		return VersionListing{}, err
	}
	window, err := paging.WindowOf(page)
	if err != nil {
		return VersionListing{}, ErrInvalidCursor
	}
	q := s.store.db.Queries()
	limit, offset := window.SQL()
	rows, err := q.ListSavedAgentVersions(ctx, dbsqlc.ListSavedAgentVersionsParams{AgentID: id.String(), Lim: limit, RowOffset: offset})
	if err != nil {
		return VersionListing{}, fmt.Errorf("list the versions of a saved agent: %w", err)
	}
	total, err := q.CountSavedAgentVersions(ctx, id.String())
	if err != nil {
		return VersionListing{}, fmt.Errorf("count the versions of a saved agent: %w", err)
	}
	out := VersionListing{Versions: make([]Version, len(rows)), Total: int(total), Window: window}
	for i, r := range rows {
		if out.Versions[i], err = versionOf(r); err != nil {
			return VersionListing{}, err
		}
	}
	return out, nil
}

type versionActorJSON struct {
	Kind string  `json:"kind"`
	ID   *string `json:"id"`
	Name *string `json:"name"`
}

type VersionJSON struct {
	ID      string           `json:"id"`
	Version *int             `json:"version"`
	At      string           `json:"at"`
	Actor   versionActorJSON `json:"actor"`
	Changed []string         `json:"changed"`
	Before  *Definition      `json:"before"`
	After   *Definition      `json:"after"`
}

type VersionsJSON struct {
	Versions []VersionJSON `json:"versions"`
	httpapi.Page
}

func VersionsJSONOf(l VersionListing) VersionsJSON {
	out := VersionsJSON{Versions: make([]VersionJSON, len(l.Versions)), Page: l.Window.Page(l.Total)}
	for i, v := range l.Versions {
		out.Versions[i] = VersionJSON{
			ID:      v.ID,
			Version: v.Version,
			At:      httpapi.FormatTime(v.At),
			Actor:   versionActorJSON{Kind: v.Actor.Kind, ID: httpapi.OptionalString(v.Actor.ID), Name: httpapi.OptionalString(v.Actor.Name)},
			Changed: nonNil(v.Changed),
			Before:  v.Before,
			After:   v.After,
		}
	}
	return out
}

func (h *Handler) versions(c *gin.Context) {
	id, ok := httpapi.UUIDParam(c, "id")
	if !ok {
		return
	}
	page, ok := httpapi.PageParams(c, defaultLimit)
	if !ok {
		return
	}
	found, err := h.service.Versions(c.Request.Context(), httpapi.Caller(c), id, page)
	if err != nil {
		h.fail(c, "list versions of a saved agent", err)
		return
	}
	c.JSON(http.StatusOK, VersionsJSONOf(found))
}
