package egress

import (
	"context"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func LockAllowlist(ctx context.Context, q *dbsqlc.Queries) error {
	return q.LockOutboundDomains(ctx, workspace.LockKey(ctx, "outbound_domains"))
}
