package runevents

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func (k *Keeper) RetentionJob() func(context.Context) error {
	return func(ctx context.Context) error {
		settings, err := k.settings.For(ctx)
		if err != nil {
			return err
		}
		params := dbsqlc.DeleteExpiredRunEventsParams{
			Cutoff: pgtype.Timestamptz{Time: expiredBefore(k.now(), settings.RunEventRetention), Valid: true},
			Batch:  k.batch,
		}
		var total int64
		for ctx.Err() == nil {
			deleted, err := k.db.Queries().DeleteExpiredRunEvents(ctx, params)
			total += deleted
			if err != nil {
				return fmt.Errorf("delete expired run events: %w", err)
			}
			if deleted < int64(params.Batch) {
				break
			}
		}
		if total > 0 {
			k.logger.InfoContext(ctx, "run events deleted", slog.Int64("events", total))
		}
		return ctx.Err()
	}
}
