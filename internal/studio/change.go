package studio

import (
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const CodeVersionMoved = "saved_agent_version_moved"

type Change struct {
	BaseVersion    int
	Patch          Patch
	AddTriggers    []TriggerInput
	RemoveTriggers []pgtype.UUID
}

func (c Change) empty() bool {
	return c.Patch.empty() && len(c.AddTriggers) == 0 && len(c.RemoveTriggers) == 0
}

func (c Change) stale(current dbsqlc.Agent) error {
	if int(current.Version) == c.BaseVersion {
		return nil
	}
	return &InvalidInputError{Code: CodeVersionMoved, Message: fmt.Sprintf("%s moved from version %d to %d after this change was drafted; draft it again", current.Name, c.BaseVersion, current.Version)}
}

func (s *Service) Apply(ctx context.Context, by auth.Principal, id pgtype.UUID, c Change) (Agent, error) {
	if c.empty() {
		return Agent{}, ErrNothingChanged
	}
	row, err := s.open(ctx, by, id)
	if err != nil {
		return Agent{}, err
	}
	if isA2A(row) || c.Patch.A2A != nil {
		return Agent{}, &InvalidInputError{Code: CodeInvalid, Message: "an A2A agent is changed field by field, not by applying a draft"}
	}
	adding, err := s.prepareChange(ctx, by, row, c)
	if err != nil {
		return Agent{}, err
	}
	var before, after dbsqlc.Agent
	var changed []string
	err = s.store.locked(ctx, id, func(current dbsqlc.Agent) error {
		if err := permit(by, current, ActionUpdate); err != nil {
			return err
		}
		return c.stale(current)
	}, func(q *dbsqlc.Queries, current dbsqlc.Agent) error {
		var applyErr error
		before = current
		after, changed, applyErr = s.applyIn(ctx, q, by, current, c, adding)
		return applyErr
	})
	if db.ViolatedUnique(err) == nameKey {
		return Agent{}, errNameTaken(*c.Patch.Name)
	}
	if err != nil {
		return Agent{}, err
	}
	if after.Name != before.Name {
		s.rename(ctx, by, after)
	}
	if settled, err := s.resettle(ctx, after, changed); err != nil {
		s.Logger.WarnContext(ctx, "saved agent budget state was not settled after a change",
			logattrs.Failure("saved_agent_settle_failed", err, slog.String("saved_agent_id", id.String()))...)
	} else {
		after = settled
	}
	s.Logger.InfoContext(ctx, "saved agent change applied",
		slog.String("actor_id", by.ID), slog.String("saved_agent_id", id.String()), slog.Int("version", int(after.Version)))
	return s.one(ctx, by, after)
}

func (s *Service) prepareChange(ctx context.Context, by auth.Principal, row dbsqlc.Agent, c Change) ([]dbsqlc.InsertAgentTriggerParams, error) {
	if err := permit(by, row, ActionUpdate); err != nil {
		return nil, err
	}
	if err := c.stale(row); err != nil {
		return nil, err
	}
	owner, err := s.ownerOf(ctx, by, row)
	if err != nil {
		return nil, err
	}
	adding := make([]dbsqlc.InsertAgentTriggerParams, len(c.AddTriggers))
	for i, in := range c.AddTriggers {
		if adding[i], err = s.prepareTrigger(ctx, owner, row, in); err != nil {
			return nil, err
		}
	}
	return adding, nil
}

func (s *Service) applyIn(ctx context.Context, q *dbsqlc.Queries, by auth.Principal, current dbsqlc.Agent, c Change, adding []dbsqlc.InsertAgentTriggerParams) (dbsqlc.Agent, []string, error) {
	before, err := snapshotOf(ctx, q, current)
	if err != nil {
		return dbsqlc.Agent{}, nil, err
	}
	var changed []string
	after := current
	if !c.Patch.empty() {
		in, err := clean(merge(current, c.Patch))
		if err != nil {
			return dbsqlc.Agent{}, nil, err
		}
		if changed = in.differences(storedOf(current)); len(changed) > 0 {
			if err := s.recheck(ctx, by, current, &in, changed); err != nil {
				return dbsqlc.Agent{}, nil, err
			}
			if after, err = q.UpdateSavedAgent(ctx, updateParams(current.ID, in)); err != nil {
				return dbsqlc.Agent{}, nil, err
			}
		}
	}
	if len(c.AddTriggers)+len(c.RemoveTriggers) > 0 {
		if err := s.changeTriggers(ctx, q, current, c.RemoveTriggers, adding); err != nil {
			return dbsqlc.Agent{}, nil, err
		}
		changed = append(changed, "triggers")
		if len(changed) == 1 {
			if after, err = q.BumpSavedAgentVersion(ctx, current.ID); err != nil {
				return dbsqlc.Agent{}, nil, fmt.Errorf("bump the version of a saved agent: %w", err)
			}
		}
	}
	if len(changed) == 0 {
		return dbsqlc.Agent{}, nil, ErrNothingChanged
	}
	snap, err := snapshotOf(ctx, q, after)
	if err != nil {
		return dbsqlc.Agent{}, nil, err
	}
	return after, changed, recordVersion(ctx, q, before, snap, changed)
}

func (s *Service) changeTriggers(ctx context.Context, q *dbsqlc.Queries, agent dbsqlc.Agent, remove []pgtype.UUID, add []dbsqlc.InsertAgentTriggerParams) error {
	if err := q.LockAgentTriggers(ctx, workspace.LockKey(ctx, "agent_triggers")); err != nil {
		return err
	}
	have, err := q.ListAgentTriggers(ctx, agent.ID)
	if err != nil {
		return fmt.Errorf("list the triggers of a saved agent: %w", err)
	}
	for _, id := range remove {
		i := slices.IndexFunc(have, func(t dbsqlc.AgentTrigger) bool { return t.ID == id })
		if i < 0 {
			return ErrTriggerNotFound
		}
		if _, err := q.DeleteAgentTrigger(ctx, dbsqlc.DeleteAgentTriggerParams{ID: id, AgentID: agent.ID}); err != nil {
			return err
		}
		if err := record(ctx, q, auditTriggerDelete, agent, map[string]any{"trigger_id": id.String(), "trigger_kind": have[i].Kind}); err != nil {
			return err
		}
	}
	kinds := make([]string, len(add))
	for i, p := range add {
		kinds[i] = p.Kind
	}
	if err := s.checkLimits(ctx, q, agent.ID, kinds); err != nil {
		return err
	}
	for _, p := range add {
		if _, err := s.insertTrigger(ctx, q, agent, p); err != nil {
			return err
		}
	}
	return nil
}
