package revisions

import (
	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func runActivity(row dbsqlc.AgentRequest, typ string) activity.Entry {
	return runActivityWith(row, typ, "", nil)
}
