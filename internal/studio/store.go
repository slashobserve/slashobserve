package studio

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/conversations/subject"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/httpapi"
)

const nameKey = "agents_name_key"

type store struct {
	db *db.DB
}

type verifyFunc func(dbsqlc.Agent) error

func text(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

func errNameTaken(name string) *InvalidInputError {
	return &InvalidInputError{Code: CodeNameTaken, Message: fmt.Sprintf("a saved agent named %q already exists", name)}
}

func (s *store) get(ctx context.Context, id pgtype.UUID) (dbsqlc.Agent, error) {
	row, err := s.db.Queries().GetSavedAgent(ctx, id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return dbsqlc.Agent{}, ErrNotFound
	case err != nil:
		return dbsqlc.Agent{}, fmt.Errorf("get saved agent: %w", err)
	}
	return row, nil
}

func (s *store) nameTaken(ctx context.Context, name string, except pgtype.UUID) (bool, error) {
	taken, err := s.db.Queries().SavedAgentNameTaken(ctx, dbsqlc.SavedAgentNameTakenParams{Name: name, ExceptID: except})
	if err != nil {
		return false, fmt.Errorf("check the saved agent name: %w", err)
	}
	return taken, nil
}

func (s *store) list(ctx context.Context, by auth.Principal, seesAll bool, folderIDs []pgtype.UUID, state State, moduleOff bool, after *httpapi.TimeCursor, rows, offset int) ([]dbsqlc.Agent, int, error) {
	count := dbsqlc.CountSavedAgentsParams{SeesAll: seesAll, OwnerKind: string(by.Kind), Folders: folderIDs, ModuleOff: moduleOff}
	if err := count.OwnerID.Scan(by.ID); err != nil {
		return nil, 0, fmt.Errorf("owner id %q: %w", by.ID, err)
	}
	if state != "" {
		count.State = pgtype.Text{String: string(state), Valid: true}
	}
	params := dbsqlc.ListSavedAgentsParams{
		SeesAll:   count.SeesAll,
		OwnerKind: count.OwnerKind,
		OwnerID:   count.OwnerID,
		Folders:   count.Folders,
		State:     count.State,
		ModuleOff: moduleOff,
		RowLimit:  httpapi.Int32(rows),
		RowOffset: httpapi.Int32(offset),
	}
	if after != nil {
		params.CursorUpdatedAt = pgtype.Timestamptz{Time: after.Time, Valid: true}
		params.CursorID = after.ID
	}
	queries := s.db.Queries()
	found, err := queries.ListSavedAgents(ctx, params)
	if err != nil {
		return nil, 0, fmt.Errorf("list saved agents: %w", err)
	}
	total, err := queries.CountSavedAgents(ctx, count)
	if err != nil {
		return nil, 0, fmt.Errorf("count saved agents: %w", err)
	}
	return found, int(total), nil
}

func auditTarget(row dbsqlc.Agent) audit.Target {
	t := audit.Target{Kind: "saved_agent", ID: row.ID.String(), Name: row.Name}
	if row.ObservationID.Valid {
		t.ObservationID = uuid.NullUUID{UUID: row.ObservationID.Bytes, Valid: true}
	}
	return t
}

func record(ctx context.Context, q *dbsqlc.Queries, action audit.Action, row dbsqlc.Agent, data map[string]any) error {
	data["name"] = row.Name
	return audit.Record(ctx, q, audit.Event{Action: action, Target: auditTarget(row), Data: data})
}

func (s *store) insertParams(owner auth.Principal, in checked) (dbsqlc.InsertSavedAgentParams, error) {
	params := dbsqlc.InsertSavedAgentParams{
		Name:           in.name,
		OwnerKind:      string(owner.Kind),
		Instructions:   pgtype.Text{String: in.instructions, Valid: true},
		DatasourceUids: in.datasources,
		FolderIds:      in.folders,
		Tools:          in.tools,
		TellUserIds:    in.tellUsers,
		TellTeamIds:    in.tellTeams,
		Model:          text(in.model),
		Effort:         text(in.effort),
		CostCapUsd:     in.costCap,
		MonthlyCapUsd:  in.monthlyCap,
	}
	if err := params.OwnerID.Scan(owner.ID); err != nil {
		return params, fmt.Errorf("owner id %q: %w", owner.ID, err)
	}
	return params, nil
}

func (s *store) insertIn(ctx context.Context, q *dbsqlc.Queries, params dbsqlc.InsertSavedAgentParams, observation pgtype.UUID, buildNew bool) (dbsqlc.Agent, error) {
	params.ObservationID = observation
	row, err := q.InsertSavedAgent(ctx, params)
	switch {
	case db.ViolatedUnique(err) == nameKey:
		return dbsqlc.Agent{}, errNameTaken(params.Name)
	case err != nil:
		return dbsqlc.Agent{}, fmt.Errorf("insert saved agent: %w", err)
	}
	data := map[string]any{}
	if buildNew {
		data["build_new"] = true
	}
	if err := record(ctx, q, auditCreate, row, data); err != nil {
		return dbsqlc.Agent{}, err
	}
	if err := q.AddAgentConversation(ctx, row.ID); err != nil {
		return dbsqlc.Agent{}, fmt.Errorf("open the saved agent's chat: %w", err)
	}
	return row, nil
}

func (s *store) locked(ctx context.Context, id pgtype.UUID, verify verifyFunc, write func(q *dbsqlc.Queries, current dbsqlc.Agent) error) error {
	return s.lockedWithSavepoints(ctx, id, verify, func(q *dbsqlc.Queries, _ db.Savepoint, current dbsqlc.Agent) error { return write(q, current) })
}

func (s *store) lockedWithSavepoints(ctx context.Context, id pgtype.UUID, verify verifyFunc, write func(q *dbsqlc.Queries, savepoint db.Savepoint, current dbsqlc.Agent) error) error {
	err := s.db.InTxWithSavepoints(ctx, func(q *dbsqlc.Queries, savepoint db.Savepoint) error {
		current, err := q.LockSavedAgent(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := verify(current); err != nil {
			return err
		}
		return write(q, savepoint, current)
	})
	var invalid *InvalidInputError
	switch {
	case errors.Is(err, ErrNotFound), errors.As(err, &invalid):
		return err
	case err != nil:
		return fmt.Errorf("write saved agent: %w", err)
	}
	return nil
}

func (s *store) exclusive(ctx context.Context, id pgtype.UUID, hold func(current dbsqlc.Agent) error) error {
	return s.db.InTx(ctx, func(q *dbsqlc.Queries) error {
		current, err := q.LockSavedAgent(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return hold(current)
	})
}

type change struct {
	in      checked
	changed []string
}

type planFunc func(current dbsqlc.Agent) (change, error)

type updated struct {
	before, after dbsqlc.Agent
	changed       []string
}

func (s *store) update(ctx context.Context, id pgtype.UUID, plan planFunc, verify verifyFunc) (updated, error) {
	var out updated
	var wanted string
	err := s.locked(ctx, id, verify, func(q *dbsqlc.Queries, current dbsqlc.Agent) error {
		c, err := plan(current)
		if err != nil {
			return err
		}
		out = updated{before: current, after: current, changed: c.changed}
		if len(c.changed) == 0 {
			return nil
		}
		in := c.in
		wanted = in.name
		before, err := snapshotOf(ctx, q, current)
		if err != nil {
			return err
		}
		out.after, err = q.UpdateSavedAgent(ctx, updateParams(id, in))
		if err != nil {
			return err
		}
		return recordVersion(ctx, q, before, snapshot{agent: out.after, triggers: before.triggers}, c.changed)
	})
	if db.ViolatedUnique(err) == nameKey {
		return updated{}, errNameTaken(wanted)
	}
	return out, err
}

func updateParams(id pgtype.UUID, in checked) dbsqlc.UpdateSavedAgentParams {
	return dbsqlc.UpdateSavedAgentParams{
		ID: id, Name: in.name, Instructions: pgtype.Text{String: in.instructions, Valid: true}, DatasourceUids: in.datasources, FolderIds: in.folders,
		Tools: in.tools, TellUserIds: in.tellUsers, TellTeamIds: in.tellTeams, Model: text(in.model), Effort: text(in.effort),
		CostCapUsd: in.costCap, MonthlyCapUsd: in.monthlyCap,
	}
}

func (s *store) setState(ctx context.Context, id pgtype.UUID, to State, action audit.Action, data map[string]any, verify verifyFunc) (dbsqlc.Agent, error) {
	var row dbsqlc.Agent
	err := s.locked(ctx, id, verify, func(q *dbsqlc.Queries, _ dbsqlc.Agent) error {
		var err error
		if row, err = q.SetSavedAgentState(ctx, dbsqlc.SetSavedAgentStateParams{ID: id, State: string(to)}); err != nil {
			return err
		}
		return record(ctx, q, action, row, data)
	})
	return row, err
}

func (s *store) delete(ctx context.Context, id pgtype.UUID, verify verifyFunc, before func(q *dbsqlc.Queries, savepoint db.Savepoint, current dbsqlc.Agent) error) (dbsqlc.Agent, error) {
	var gone dbsqlc.Agent
	err := s.lockedWithSavepoints(ctx, id, verify, func(q *dbsqlc.Queries, savepoint db.Savepoint, current dbsqlc.Agent) error {
		gone = current
		if err := before(q, savepoint, current); err != nil {
			return err
		}
		if err := subject.Deleting(ctx, q, subject.Agent, id); err != nil {
			return err
		}
		if _, err := q.DeleteAgentDrafts(ctx, id); err != nil {
			return err
		}
		if _, err := q.DeleteSavedAgent(ctx, id); err != nil {
			return err
		}
		return record(ctx, q, auditDelete, current, map[string]any{})
	})
	return gone, err
}
