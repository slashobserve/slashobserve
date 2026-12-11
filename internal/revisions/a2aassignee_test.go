package revisions

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func TestARunAssignedToAnA2AAgentIsNeverTreatedAsABuiltInRun(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada := w.user("Ada", auth.RoleEditor)
	var agent pgtype.UUID
	if err := w.d.SQLDB(t).QueryRowContext(t.Context(), `INSERT INTO agents (workspace_id, name, owner_kind, owner_id, instructions, cost_cap_usd, protocol, card_url, endpoint_url)
		VALUES ('00000000-0000-0000-0000-000000000001', 'Pager bot', 'user', $1, '', 1, 'a2a', 'https://bot.example/card', 'https://bot.example/a2a') RETURNING id`, mustUUID(t, ada.ID)).Scan(&agent); err != nil {
		t.Fatal(err)
	}
	run := w.ask(ada, "what is slow?")
	w.d.Exec(t, `UPDATE runs SET agent_id = $1 WHERE id = $2`, agent, mustUUID(t, run))

	w.noClaim(builtin)
	if err := w.d.InTxWithSavepoints(t.Context(), func(q *dbsqlc.Queries, savepoint db.Savepoint) error {
		return w.svc.RefuseQueuedBuiltIn(t.Context(), q, savepoint)
	}); err != nil {
		t.Fatal(err)
	}
	if got := w.row(run); got.State != string(StateQueued) {
		t.Errorf("turning the built-in agent off ended the A2A agent's run as %s, want it left queued", got.State)
	}
	w.d.Exec(t, `UPDATE runs SET state = 'running', started_at = clock_timestamp(), session = '{"attempt": 1, "live": {"cost_usd": 3}}', attempt = 1 WHERE id = $1`, mustUUID(t, run))
	started, err := w.d.Queries().CountBuiltinRunsStartedSince(t.Context(), pgtype.Timestamptz{Time: w.row(run).CreatedAt.Time.Add(-time.Hour), Valid: true})
	if err != nil {
		t.Fatal(err)
	}
	if started != 0 {
		t.Errorf("the built-in agent's daily run count includes the A2A agent's run: %d", started)
	}
}
