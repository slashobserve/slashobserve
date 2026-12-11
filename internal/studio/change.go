package studio

import (
	"context"
	"encoding/json"
	"errors"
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

const CodeVersionConflict = "version_conflict"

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
	return &InvalidInputError{Code: CodeVersionConflict, Message: fmt.Sprintf("%s moved from version %d to %d after this change was drafted; draft it again", current.Name, c.BaseVersion, current.Version)}
}

func (c Change) removesTwice() bool {
	seen := make(map[pgtype.UUID]bool, len(c.RemoveTriggers))
	for _, id := range c.RemoveTriggers {
		if seen[id] {
			return true
		}
		seen[id] = true
	}
	return false
}

type applied struct {
	before, after dbsqlc.Agent
	changed       []string
	name          string
}

func (s *Service) Apply(ctx context.Context, by auth.Principal, id pgtype.UUID, c Change) (Agent, error) {
	if c.empty() {
		return Agent{}, ErrNothingChanged
	}
	if c.removesTwice() {
		return Agent{}, invalidTrigger("a trigger is named twice in the triggers to remove")
	}
	row, err := s.open(ctx, by, id)
	if err != nil {
		return Agent{}, err
	}
	adding, err := s.prepareChange(ctx, by, row, c)
	if err != nil {
		return Agent{}, err
	}
	var done applied
	err = s.store.locked(ctx, id, func(current dbsqlc.Agent) error {
		if err := permit(by, current, ActionUpdate); err != nil {
			return err
		}
		return c.stale(current)
	}, func(q *dbsqlc.Queries, current dbsqlc.Agent) error {
		var applyErr error
		done, applyErr = s.applyIn(ctx, q, by, current, c, adding)
		return applyErr
	})
	if db.ViolatedUnique(err) == nameKey {
		return Agent{}, errNameTaken(done.name)
	}
	if err != nil {
		return Agent{}, err
	}
	after := done.after
	if after.Name != done.before.Name {
		s.rename(ctx, by, after)
	}
	if settled, err := s.resettle(ctx, after, done.changed); err != nil {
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
	if isA2A(row) || c.Patch.A2A != nil {
		return nil, &InvalidInputError{Code: CodeInvalid, Message: "an A2A agent is changed field by field, not by applying a draft"}
	}
	if err := permit(by, row, ActionUpdate); err != nil {
		return nil, err
	}
	if err := c.stale(row); err != nil {
		return nil, err
	}
	if len(c.AddTriggers) == 0 {
		return nil, nil
	}
	merged, err := clean(merge(row, c.Patch))
	if err != nil {
		return nil, err
	}
	owner, err := s.ownerOf(ctx, by, row)
	switch {
	case errors.Is(err, auth.ErrPrincipalGone):
		return nil, &InvalidInputError{Code: CodeScopeNotRead, Message: "the owner of this agent is gone, so new triggers cannot be checked", Cause: err}
	case err != nil:
		return nil, err
	}
	standIn := dbsqlc.Agent{ID: row.ID, DatasourceUids: merged.datasources}
	adding := make([]dbsqlc.InsertAgentTriggerParams, len(c.AddTriggers))
	for i, in := range c.AddTriggers {
		if adding[i], err = s.prepareTrigger(ctx, owner, standIn, in); err != nil {
			return nil, atTrigger(i, err)
		}
	}
	return adding, nil
}

func (s *Service) applyIn(ctx context.Context, q *dbsqlc.Queries, by auth.Principal, current dbsqlc.Agent, c Change, adding []dbsqlc.InsertAgentTriggerParams) (applied, error) {
	before, err := snapshotOf(ctx, q, current)
	if err != nil {
		return applied{}, err
	}
	out := applied{before: current, after: current}
	if !c.Patch.empty() {
		in, err := clean(merge(current, c.Patch))
		if err != nil {
			return applied{}, err
		}
		if out.changed = in.differences(storedOf(current)); len(out.changed) > 0 {
			if err := s.recheck(ctx, by, current, &in, out.changed); err != nil {
				return applied{}, err
			}
			out.name = in.name
			if out.after, err = q.UpdateSavedAgent(ctx, updateParams(current.ID, in)); err != nil {
				return out, err
			}
		}
	}
	fieldsWritten := len(out.changed) > 0
	if len(c.AddTriggers)+len(c.RemoveTriggers) > 0 {
		if err := s.changeTriggers(ctx, q, out.after, c.RemoveTriggers, adding); err != nil {
			return applied{}, err
		}
		out.changed = append(out.changed, "triggers")
		if !fieldsWritten {
			if out.after, err = q.BumpSavedAgentVersion(ctx, current.ID); err != nil {
				return applied{}, fmt.Errorf("bump the version of a saved agent: %w", err)
			}
		}
	}
	if len(out.changed) == 0 {
		return applied{}, ErrNothingChanged
	}
	snap, err := snapshotOf(ctx, q, out.after)
	if err != nil {
		return applied{}, err
	}
	if slices.Contains(out.changed, "datasource_uids") {
		if err := rulesStillRead(snap); err != nil {
			return applied{}, err
		}
	}
	return out, recordVersion(ctx, q, before, snap, out.changed)
}

func rulesStillRead(snap snapshot) error {
	uids := snap.agent.DatasourceUids
	if len(uids) == 0 {
		return nil
	}
	for _, t := range snap.triggers {
		if t.Kind != KindRule {
			continue
		}
		var rule RuleFilter
		if err := json.Unmarshal(t.Filter, &rule); err != nil {
			return fmt.Errorf("read the rule of trigger %s: %w", t.ID.String(), err)
		}
		if !slices.Contains(uids, rule.DatasourceUID) {
			return invalidTrigger("a rule trigger reads datasource %s, which this change takes away; remove the trigger in the same change", rule.DatasourceUID)
		}
	}
	return nil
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
		gone, err := q.DeleteAgentTrigger(ctx, dbsqlc.DeleteAgentTriggerParams{ID: id, AgentID: agent.ID})
		switch {
		case err != nil:
			return err
		case gone == 0:
			return ErrTriggerNotFound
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
