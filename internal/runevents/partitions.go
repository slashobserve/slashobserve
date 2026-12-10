package runevents

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

const (
	MonthsAhead       = 3
	attachLockTimeout = "2s"
)

type Partitions struct {
	db  *db.DB
	now func() time.Time
}

func New(database *db.DB) *Partitions {
	return &Partitions{db: database, now: time.Now}
}

func (p *Partitions) Job() func(context.Context) error {
	return func(ctx context.Context) error {
		first := monthStart(p.now())
		for i := range MonthsAhead + 1 {
			month := first.AddDate(0, i, 0)
			err := p.db.InOwnerTx(ctx, func(q *dbsqlc.Queries) error {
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
}

func monthStart(t time.Time) time.Time {
	y, m, _ := t.UTC().Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
}
