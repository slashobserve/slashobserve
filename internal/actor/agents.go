package actor

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

const (
	AgentBuiltin        = "builtin"
	AgentSaved          = "saved"
	AgentMCP            = "mcp"
	AgentServiceAccount = "service_account"
	AgentA2A            = "a2a"
)

type Agent struct {
	Kind string
	Name string
}

type Agents map[pgtype.UUID]Agent

func LoadAgents(ctx context.Context, q *dbsqlc.Queries, runIDs ...pgtype.UUID) (Agents, error) {
	found := Agents{}
	wanted := make([]pgtype.UUID, 0, len(runIDs))
	for _, id := range runIDs {
		if id.Valid {
			wanted = append(wanted, id)
		}
	}
	if len(wanted) == 0 {
		return found, nil
	}
	rows, err := q.RunAgents(ctx, wanted)
	if err != nil {
		return nil, fmt.Errorf("read the agents of runs: %w", err)
	}
	for _, r := range rows {
		found[r.RunID] = Agent{Kind: r.Kind, Name: r.Name}
	}
	return found, nil
}

func Resolve(ctx context.Context, q *dbsqlc.Queries, actors ...*Actor) error {
	ids := make([]pgtype.UUID, 0, len(actors))
	for _, a := range actors {
		if id, ok := runOf(*a); ok {
			ids = append(ids, id)
		}
	}
	found, err := LoadAgents(ctx, q, ids...)
	if err != nil {
		return err
	}
	for _, a := range actors {
		if id, ok := runOf(*a); ok {
			a.Agent = found[id]
		}
	}
	return nil
}

func runOf(a Actor) (pgtype.UUID, bool) {
	var id pgtype.UUID
	if a.RunID == "" || id.Scan(a.RunID) != nil {
		return pgtype.UUID{}, false
	}
	return id, true
}
