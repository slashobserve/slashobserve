package studio

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/signals"
)

const (
	eventPage      = 50
	ruleLookback   = 10 * time.Minute
	ruleStep1      = time.Minute
	failRuleReads  = "trigger_rule_read_failed"
	failEventsRead = "trigger_events_read_failed"
	failTrigger    = "trigger_evaluation_failed"
)

type tick struct {
	now     time.Time
	agents  map[pgtype.UUID]*dbsqlc.Agent
	owners  map[pgtype.UUID]*auth.Principal
	reads   map[ruleRead]*seriesResult
	pending []dbsqlc.AgentTrigger
}

type ruleRead struct {
	owner   string
	source  string
	signal  string
	service string
}

type seriesResult struct {
	answer signals.SeriesAnswer
	err    error
}

func (s *Service) EvaluateTriggers(ctx context.Context) error {
	now := s.now()
	due, err := s.store.db.Queries().ListDueAgentTriggers(ctx, dbsqlc.ListDueAgentTriggersParams{
		Kinds: []string{KindEvent, KindSchedule, KindRule}, Now: pgtype.Timestamptz{Time: now, Valid: true},
	})
	if err != nil {
		return fmt.Errorf("list due triggers: %w", err)
	}
	t := &tick{now: now, agents: map[pgtype.UUID]*dbsqlc.Agent{}, owners: map[pgtype.UUID]*auth.Principal{}, reads: map[ruleRead]*seriesResult{}}
	var errs []error
	for _, trigger := range due {
		if err := s.evaluate(ctx, t, trigger); err != nil {
			s.Logger.ErrorContext(ctx, "trigger was not evaluated", logattrs.Failure(failTrigger, err, slog.String("trigger_id", trigger.ID.String()))...)
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (s *Service) evaluate(ctx context.Context, t *tick, trigger dbsqlc.AgentTrigger) error {
	row, owner, err := s.agentAndOwner(ctx, t, trigger.AgentID)
	if err != nil || owner == nil {
		return err
	}
	switch trigger.Kind {
	case KindEvent:
		return s.pollEvents(ctx, t, trigger, *row, *owner)
	case KindSchedule:
		return s.fireSchedule(ctx, t, trigger)
	case KindRule:
		return s.checkRule(ctx, t, trigger, *row, *owner)
	}
	return nil
}

func (s *Service) agentAndOwner(ctx context.Context, t *tick, id pgtype.UUID) (*dbsqlc.Agent, *auth.Principal, error) {
	if row, ok := t.agents[id]; ok {
		return row, t.owners[id], nil
	}
	row, err := s.store.get(ctx, id)
	switch {
	case errors.Is(err, ErrNotFound):
		t.agents[id] = nil
		return nil, nil, nil
	case err != nil:
		return nil, nil, err
	}
	t.agents[id] = &row
	owner, err := s.ownerOf(ctx, auth.Principal{}, row)
	switch {
	case errors.Is(err, auth.ErrPrincipalGone):
		_ = s.stop(ctx, row, "its owner no longer exists", err)
		return &row, nil, nil
	case err != nil:
		return nil, nil, err
	}
	t.owners[id] = &owner
	return &row, &owner, nil
}

func (s *Service) fireSchedule(ctx context.Context, t *tick, trigger dbsqlc.AgentTrigger) error {
	f := decodeFilter[ScheduleFilter](trigger.Filter)
	if f == nil {
		return nil
	}
	interval := time.Duration(f.IntervalSeconds) * time.Second
	cause := Cause{
		Trigger: trigger,
		Summary: "scheduled every " + interval.String(),
		Key:     "schedule:" + t.now.Truncate(time.Minute).UTC().Format(time.RFC3339),
	}
	if _, err := s.Wake(ctx, cause); err != nil {
		return err
	}
	return s.store.db.Queries().SetAgentTriggerDue(ctx, dbsqlc.SetAgentTriggerDueParams{
		ID: trigger.ID, NextDueAt: pgtype.Timestamptz{Time: t.now.Add(interval), Valid: true},
	})
}

func (s *Service) pollEvents(ctx context.Context, t *tick, trigger dbsqlc.AgentTrigger, row dbsqlc.Agent, owner auth.Principal) error {
	f := decodeFilter[EventFilter](trigger.Filter)
	if f == nil {
		return nil
	}
	if !trigger.CursorXid.Valid || !trigger.CursorSeq.Valid {
		return s.parkCursor(ctx, trigger.ID)
	}
	audience, err := s.Activity.Audience(ctx, owner)
	if err != nil {
		return fmt.Errorf("read what the owner of a trigger can see: %w", err)
	}
	filter := activity.Filter{Types: f.Types}
	filter.DashboardID, _ = db.ParseUUID(f.DashboardID)
	filter.FolderID, _ = db.ParseUUID(f.FolderID)
	filter.ObservationID, _ = db.ParseUUID(f.ObservationID)
	from := activity.At(trigger.CursorXid.Uint64, trigger.CursorSeq.Int64)
	page, to, _, err := s.Activity.Next(ctx, audience, filter, from, eventPage)
	if err != nil {
		s.Logger.WarnContext(ctx, "trigger events were not read", logattrs.Failure(failEventsRead, err, slog.String("trigger_id", trigger.ID.String()))...)
		return fmt.Errorf("read activity for a trigger: %w", err)
	}
	reached := from
	var wakeErr error
	for _, e := range page {
		cause, ok := s.eventCause(ctx, trigger, row, e)
		if ok {
			if _, wakeErr = s.Wake(ctx, cause); wakeErr != nil {
				break
			}
		}
		reached = e.Position
	}
	if wakeErr == nil {
		reached = to
	}
	if reached != from {
		if err := s.store.db.Queries().SetAgentTriggerCursor(ctx, dbsqlc.SetAgentTriggerCursorParams{
			ID: trigger.ID, CursorXid: pgtype.Uint64{Uint64: reached.Xid(), Valid: true}, CursorSeq: reached.Seq(),
		}); err != nil {
			return errors.Join(wakeErr, err)
		}
	}
	return wakeErr
}

func (s *Service) parkCursor(ctx context.Context, id pgtype.UUID) error {
	head, _, err := s.Activity.Start(ctx, "")
	if err != nil {
		return err
	}
	return s.store.db.Queries().SetAgentTriggerCursor(ctx, dbsqlc.SetAgentTriggerCursorParams{
		ID: id, CursorXid: pgtype.Uint64{Uint64: head.Xid(), Valid: true}, CursorSeq: head.Seq(),
	})
}

func (s *Service) eventCause(ctx context.Context, trigger dbsqlc.AgentTrigger, row dbsqlc.Agent, e activity.Event) (Cause, bool) {
	if e.TargetID == row.ID.String() || (row.ObservationID.Valid && e.TargetID == row.ObservationID.String()) {
		return Cause{}, false
	}
	hop := 0
	if e.Actor.RunID != "" {
		run, err := db.ParseUUID(e.Actor.RunID)
		if err == nil {
			of, err := s.store.db.Queries().AgentOfRun(ctx, run)
			switch {
			case err == nil && of.AgentID == row.ID.String():
				return Cause{}, false
			case err == nil:
				hop = int(of.Hop)
			case !errors.Is(err, pgx.ErrNoRows):
				s.Logger.WarnContext(ctx, "run behind an event was not read", logattrs.Failure("trigger_run_read_failed", err)...)
			}
		}
	}
	return Cause{
		Trigger: trigger,
		Summary: e.Type + " on " + e.TargetKind + " " + e.TargetID,
		Key:     e.Type + ":" + e.TargetID,
		Hop:     hop,
	}, true
}

func (s *Service) checkRule(ctx context.Context, t *tick, trigger dbsqlc.AgentTrigger, row dbsqlc.Agent, owner auth.Principal) error {
	rule := decodeFilter[RuleFilter](trigger.Filter)
	if rule == nil {
		return nil
	}
	rd := s.readRule(ctx, t, owner, *rule)
	was := ruleNow{state: trigger.RuleState.String, episode: trigger.RuleState.String == RuleFiring || trigger.RuleFiringID.Valid}
	if trigger.RuleSince.Valid {
		since := trigger.RuleSince.Time
		was.since = &since
	}
	step := stepRule(was, *rule, t.now, rd)
	firingID := trigger.RuleFiringID
	if step.fire {
		summary := ruleSentence(*rule) + " (now " + formatNumber(*step.value) + ")"
		firing, err := s.Wake(ctx, Cause{
			Trigger: trigger, Summary: summary, Episode: true,
			Key: "rule:" + trigger.ID.String() + ":" + strconv.FormatInt(step.since.Unix(), 10),
		})
		if err != nil {
			return err
		}
		firingID = firing.ID
	}
	if step.resolve && firingID.Valid {
		s.Resolve(ctx, row, firingID)
	}
	if step.resolve {
		firingID = pgtype.UUID{}
	}
	params := dbsqlc.SetAgentTriggerRuleParams{
		ID: trigger.ID, RuleState: step.state, CheckedAt: pgtype.Timestamptz{Time: t.now, Valid: true}, RuleFiringID: firingID,
		NextDueAt: pgtype.Timestamptz{Time: t.now.Add(time.Duration(rule.IntervalSeconds) * time.Second), Valid: true},
	}
	if step.since != nil {
		params.RuleSince = pgtype.Timestamptz{Time: *step.since, Valid: true}
	}
	if step.value != nil {
		params.RuleValue = pgtype.Float8{Float64: *step.value, Valid: true}
	} else {
		params.RuleValue = trigger.RuleValue
	}
	return s.store.db.Queries().SetAgentTriggerRule(ctx, params)
}

func (s *Service) readRule(ctx context.Context, t *tick, owner auth.Principal, rule RuleFilter) reading {
	key := ruleRead{owner: owner.ID, source: rule.DatasourceUID, signal: rule.Signal}
	shared := s.seriesOf(ctx, t, key, owner)
	if shared.err != nil {
		return failedReading(shared.err)
	}
	points, found := shared.answer.ByService[rule.Service]
	if !found && shared.answer.Truncated {
		one := s.seriesOf(ctx, t, ruleRead{owner: owner.ID, source: rule.DatasourceUID, signal: rule.Signal, service: rule.Service}, owner)
		if one.err != nil {
			return failedReading(one.err)
		}
		points = one.answer.ByService[rule.Service]
	}
	return readingOf(points, t.now)
}

func (s *Service) seriesOf(ctx context.Context, t *tick, key ruleRead, owner auth.Principal) *seriesResult {
	if done, ok := t.reads[key]; ok {
		return done
	}
	answer, err := s.Rules.Series(s.ruleContext(ctx, owner), signals.SeriesRequest{
		DatasourceUID: key.source, Signal: key.signal, Service: key.service,
		From: t.now.Add(-ruleLookback), To: t.now, Step: ruleStep1,
	})
	if err != nil && !errors.Is(err, signals.ErrNoData) {
		s.Logger.WarnContext(ctx, "trigger rule was not read", logattrs.Failure(failRuleReads, err, slog.String("datasource_uid", key.source))...)
	}
	done := &seriesResult{answer: answer, err: err}
	t.reads[key] = done
	return done
}

func failedReading(err error) reading {
	if errors.Is(err, signals.ErrNoData) {
		return reading{kind: readingNoData}
	}
	return reading{kind: readingError}
}
