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
	queued := w.ask(ada, "what is slow?")
	running := w.ask(ada, "what is failing?")
	w.d.Exec(t, `UPDATE runs SET agent_id = $1 WHERE id IN ($2, $3)`, agent, mustUUID(t, queued), mustUUID(t, running))

	w.noClaim(builtin)
	if err := w.d.InTxWithSavepoints(t.Context(), func(q *dbsqlc.Queries, savepoint db.Savepoint) error {
		return w.svc.RefuseQueuedBuiltIn(t.Context(), q, savepoint)
	}); err != nil {
		t.Fatal(err)
	}
	if got := w.row(queued); got.State != string(StateQueued) {
		t.Errorf("turning the built-in agent off ended the A2A agent's run as %s, want it left queued", got.State)
	}

	w.d.Exec(t, `UPDATE runs SET created_at = now() - interval '11 minutes' WHERE id = $1`, mustUUID(t, queued))
	w.sweep()
	if got := w.row(queued); got.State != string(StateFailed) || got.FailureCode.String != string(FailureAgentUnavailable) {
		t.Errorf("an unclaimed A2A run is %s with failure %q, want failed with %s", got.State, got.FailureCode.String, FailureAgentUnavailable)
	}

	since := pgtype.Timestamptz{Time: time.Now().Add(-time.Hour), Valid: true}
	w.d.Exec(t, `UPDATE runs SET usage = '{"cost_usd": 2}', started_at = clock_timestamp() WHERE id = $1`, mustUUID(t, queued))
	w.d.Exec(t, `UPDATE runs SET state = 'running', started_at = clock_timestamp(), session = '{"attempt": 1, "live": {"cost_usd": 3}}', attempt = 1 WHERE id = $1`, mustUUID(t, running))
	started, err := w.d.Queries().CountBuiltinRunsStartedSince(t.Context(), since)
	if err != nil {
		t.Fatal(err)
	}
	if started != 0 {
		t.Errorf("the built-in agent's daily run count includes the A2A agent's runs: %d", started)
	}
	spent, err := w.d.Queries().BuiltinSpendSince(t.Context(), since)
	if err != nil {
		t.Fatal(err)
	}
	if spent != 0 {
		t.Errorf("the built-in agent's daily spend includes the A2A agent's runs: %v", spent)
	}
}
