package provision

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func TestASaveIsAuditedWhenItsRunStopsRightAfter(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	id := uuid.New()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	store{db: d.DB}.recordSaved(ctx, pgtype.UUID{Bytes: id, Valid: true})
	events := d.AuditEvents(t, provisionAction)
	if len(events) != 1 || events[0].TargetID != id.String() {
		t.Errorf("audit events = %+v, want one for %s", events, id)
	}
}
