package runevents

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const (
	partitionPrefix   = "run_events_"
	partitionLayout   = "200601"
	attachLockTimeout = "2s"
)

type Settings interface {
	For(ctx context.Context) (config.WorkspaceSettings, error)
}

type Keeper struct {
	db         *db.DB
	settings   Settings
	workspaces workspace.Set
	logger     *slog.Logger
	now        func() time.Time
	batch      int32
}

func New(database *db.DB, settings Settings, workspaces workspace.Set, logger *slog.Logger) *Keeper {
	return &Keeper{db: database, settings: settings, workspaces: workspaces, logger: logger, now: time.Now, batch: deleteBatch}
}

func (k *Keeper) PartitionJob() func(context.Context) error {
	return func(ctx context.Context) error {
		now := k.now()
		if err := k.addMonthsAhead(ctx, now); err != nil {
			return err
		}
		longest, err := k.longestRetention(ctx)
		if err != nil {
			return err
		}
		removed, err := k.removeMonthsPast(ctx, now, longest)
		if removed > 0 {
			k.logger.InfoContext(ctx, "run event partitions dropped", slog.Int("partitions", removed))
		}
		return err
	}
}

func (k *Keeper) addMonthsAhead(ctx context.Context, now time.Time) error {
	first := monthStart(now)
	for i := range MonthsAhead + 1 {
		month := first.AddDate(0, i, 0)
		err := k.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) error {
			if err := q.SetRunEventsLockTimeout(ctx, attachLockTimeout); err != nil {
				return err
			}
			_, err := q.AddRunEventsPartition(ctx, pgtype.Date{Time: month, Valid: true})
			return err
		})
		if err != nil {
			return fmt.Errorf("add run event partition %s: %w", month.Format("2006-01"), err)
		}
	}
	return nil
}

func (k *Keeper) longestRetention(ctx context.Context) (time.Duration, error) {
	var retentions []time.Duration
	for _, w := range k.workspaces.All() {
		settings, err := k.settings.For(workspace.With(ctx, w))
		if err != nil {
			return 0, fmt.Errorf("read the run event retention: %w", err)
		}
		retentions = append(retentions, settings.RunEventRetention)
	}
	if len(retentions) == 0 {
		return 0, errors.New("no workspace to read the run event retention from")
	}
	return longestRetention(retentions), nil
}

func (k *Keeper) removeMonthsPast(ctx context.Context, now time.Time, longest time.Duration) (int, error) {
	attached, err := k.db.Queries().ListRunEventsPartitions(ctx)
	if err != nil {
		return 0, fmt.Errorf("list run event partitions: %w", err)
	}
	removed := 0
	for _, p := range attached {
		starts, ends, ok := partitionSpan(p.Name)
		if !ok || !monthIsPastEveryRetention(ends, now, longest) {
			continue
		}
		unfinished, err := k.holdsUnfinishedRun(ctx, starts, ends)
		if err != nil {
			return removed, err
		}
		if unfinished {
			continue
		}
		detach := "ALTER TABLE run_events DETACH PARTITION " + pgx.Identifier{p.Name}.Sanitize()
		if p.DetachPending {
			detach += " FINALIZE"
		} else {
			detach += " CONCURRENTLY"
		}
		if err := k.db.ExecOutsideTransaction(ctx, detach); err != nil {
			return removed, fmt.Errorf("detach run event partition %s: %w", p.Name, err)
		}
		if err := k.dropPartition(ctx, p.Name); err != nil {
			return removed, err
		}
		removed++
	}
	detached, err := k.db.Queries().ListDetachedRunEventsPartitions(ctx)
	if err != nil {
		return removed, fmt.Errorf("list detached run event partitions: %w", err)
	}
	for _, name := range detached {
		if _, ends, ok := partitionSpan(name); ok && monthIsPastEveryRetention(ends, now, longest) {
			if err := k.dropPartition(ctx, name); err != nil {
				return removed, err
			}
			removed++
		}
	}
	return removed, nil
}

func (k *Keeper) holdsUnfinishedRun(ctx context.Context, starts, ends time.Time) (bool, error) {
	var held bool
	err := k.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) (err error) {
		held, err = q.RunEventsHoldAnUnfinishedRun(ctx, dbsqlc.RunEventsHoldAnUnfinishedRunParams{
			Starts: pgtype.Timestamptz{Time: starts, Valid: true},
			Ends:   pgtype.Timestamptz{Time: ends, Valid: true},
		})
		return err
	})
	if err != nil {
		return false, fmt.Errorf("check run event partition for unfinished runs: %w", err)
	}
	return held, nil
}

func (k *Keeper) dropPartition(ctx context.Context, name string) error {
	if err := k.db.ExecOutsideTransaction(ctx, "DROP TABLE "+pgx.Identifier{name}.Sanitize()); err != nil {
		k.logger.WarnContext(ctx, "run event partition not dropped", logattrs.Failure("run_event_partition_drop_failed", err)...)
		return fmt.Errorf("drop run event partition %s: %w", name, err)
	}
	return nil
}

func partitionSpan(name string) (starts, ends time.Time, ok bool) {
	suffix, ok := strings.CutPrefix(name, partitionPrefix)
	if !ok || len(suffix) != len(partitionLayout) {
		return time.Time{}, time.Time{}, false
	}
	month, err := time.Parse(partitionLayout, suffix)
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	return month, month.AddDate(0, 1, 0), true
}

func monthStart(t time.Time) time.Time {
	y, m, _ := t.UTC().Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
}
