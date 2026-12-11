package agentsview

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/httpapi"
)

const (
	KindBuiltin        = "builtin"
	KindSaved          = "saved"
	KindMCP            = "mcp"
	KindServiceAccount = "service_account"
	KindA2A            = "a2a"
)

var (
	Kinds  = []string{KindBuiltin, KindSaved, KindMCP, KindServiceAccount, KindA2A}
	States = []string{"active", "paused", "paused_budget", "paused_admin", "stopped_lost_access", "unreachable"}
)

var ErrInvalidFilter = errors.New("invalid agent filter")

type Filter struct {
	Kind  string
	State string
	Owner pgtype.UUID
}

func (f Filter) valid() bool {
	return (f.Kind == "" || slices.Contains(Kinds, f.Kind)) && (f.State == "" || slices.Contains(States, f.State))
}

type OwnerJSON struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
	Name string `json:"name"`
}

type LastRunJSON struct {
	ID        string `json:"id"`
	State     string `json:"state"`
	CreatedAt string `json:"created_at"`
}

type AgentJSON struct {
	ID                string       `json:"id"`
	Kind              string       `json:"kind"`
	Name              string       `json:"name"`
	State             string       `json:"state"`
	Owner             *OwnerJSON   `json:"owner"`
	LastRun           *LastRunJSON `json:"last_run"`
	MonthCostUSD      *float64     `json:"month_cost_usd"`
	MonthUnpricedRuns int          `json:"month_unpriced_runs"`
	Presence          *string      `json:"presence"`
	LastSeenAt        *string      `json:"last_seen_at"`
	UpdatedAt         string       `json:"updated_at"`
}

type Listing struct {
	Agents []AgentJSON `json:"agents"`
	httpapi.Page
}

func (h *Handler) List(ctx context.Context, caller auth.Principal, f Filter, window httpapi.OffsetPage) (Listing, error) {
	if !f.valid() {
		return Listing{}, ErrInvalidFilter
	}
	callerID, err := db.ParseUUID(caller.ID)
	if err != nil {
		return Listing{}, fmt.Errorf("caller id: %w", err)
	}
	levels, err := folders.NewAccess(h.db).Levels(ctx, caller)
	if err != nil && !errors.Is(err, folders.ErrForbidden) {
		return Listing{}, fmt.Errorf("folder access: %w", err)
	}
	limit, offset := window.SQL()
	q := h.db.Queries()
	count := dbsqlc.CountAgentsParams{
		CallerID:   callerID,
		CallerKind: string(caller.Kind),
		SeesAll:    caller.Role.AtLeast(auth.RoleAdmin),
		Folders:    levels.Visible(),
		Kind:       optionalFilter(f.Kind),
		State:      optionalFilter(f.State),
		Owner:      f.Owner,
		ModuleOff:  h.observe.ModuleOn != nil && !h.observe.ModuleOn(ctx),
	}
	total, err := q.CountAgents(ctx, count)
	if err != nil {
		return Listing{}, fmt.Errorf("count agents: %w", err)
	}
	rows, err := q.ListAgents(ctx, dbsqlc.ListAgentsParams{
		CallerID: count.CallerID, CallerKind: count.CallerKind, SeesAll: count.SeesAll, Folders: count.Folders,
		Kind: count.Kind, State: count.State, Owner: count.Owner, ModuleOff: count.ModuleOff,
		MonthStart: pgtype.Timestamptz{Time: monthStart(time.Now()), Valid: true},
		RowLimit:   limit.Int32,
		RowOffset:  offset,
	})
	if err != nil {
		return Listing{}, fmt.Errorf("list agents: %w", err)
	}
	out := Listing{Agents: make([]AgentJSON, 0, len(rows)), Page: window.Page(int(total))}
	for _, row := range rows {
		out.Agents = append(out.Agents, newAgentJSON(row))
	}
	return out, nil
}

func optionalFilter(v string) pgtype.Text {
	return pgtype.Text{String: v, Valid: v != ""}
}

func monthStart(now time.Time) time.Time {
	utc := now.UTC()
	return time.Date(utc.Year(), utc.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func newAgentJSON(row dbsqlc.ListAgentsRow) AgentJSON {
	out := AgentJSON{
		ID:                row.ID.String(),
		Kind:              row.Kind,
		Name:              row.Name,
		State:             row.State,
		MonthUnpricedRuns: int(row.MonthUnpriced),
		UpdatedAt:         httpapi.FormatTime(row.UpdatedAt.Time),
	}
	if row.OwnerID.Valid {
		out.Owner = &OwnerJSON{Kind: row.OwnerKind, ID: row.OwnerID.String(), Name: row.OwnerName}
	}
	if row.LastRunID.Valid {
		out.LastRun = &LastRunJSON{ID: row.LastRunID.String(), State: row.LastRunState, CreatedAt: httpapi.FormatTime(row.LastRunCreatedAt.Time)}
	}
	if row.MonthPriced > 0 || row.MonthUnpriced == 0 {
		out.MonthCostUSD = &row.MonthCostUsd
	}
	if row.Kind == KindMCP || row.Kind == KindServiceAccount {
		state, seen := presenceOf(row.WorkerSeenAt, row.WorkerWorking, row.CheckedAt)
		name := string(state)
		out.Presence, out.LastSeenAt = &name, seen
	}
	return out
}
