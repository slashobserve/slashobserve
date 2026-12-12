package db_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestTheMigrationMakesAPageDiscussionsFollowingAgentItsResponderAndDropsItsResolution(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, mustVersion(t, "page_discussion_responder")-1); err != nil {
		t.Fatal(err)
	}
	ws := workspace.DefaultID
	followed, turnedOff, block := uuid.New(), uuid.New(), uuid.New()
	followedConv, offConv := uuid.New(), uuid.New()
	pageThread, offThread, blockThread := uuid.New(), uuid.New(), uuid.New()
	pager := rawScalar[string](t, raw, `INSERT INTO service_accounts (workspace_id, name) VALUES ($1, 'pager') RETURNING id::text`, ws)
	agent := rawScalar[string](t, raw, `INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, service_account_id) VALUES ($1, 'pager', 'service_account', 10, $2) RETURNING id::text`, ws, pager)
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO conversations (id, workspace_id, subject_kind, observation_id, visibility) VALUES ($1, $2, 'observation', $3, 'shared'), ($4, $2, 'observation', $5, 'shared')`: {
			followedConv, ws, followed, offConv, turnedOff},
		`INSERT INTO threads (id, workspace_id, observation_id, status, resolved_at, resolved_by_kind, resolved_by_name, agent_kind, agent_id)
		 VALUES ($1, $2, $3, 'resolved', now(), 'user', 'Ada', 'service_account', $4)`: {pageThread, ws, followed, pager},
		`INSERT INTO threads (id, workspace_id, observation_id, agent_kind, agent_off) VALUES ($1, $2, $3, 'builtin', true)`: {offThread, ws, turnedOff},
		`INSERT INTO threads (id, workspace_id, observation_id, block_id, anchor, status, resolved_at, agent_kind, agent_off)
		 VALUES ($1, $2, $3, $4, '{"kind":"text","pos":{"x":0.5,"y":0.5}}', 'resolved', now(), 'builtin', true)`: {
			blockThread, ws, followed, block},
		`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id) VALUES ($1, $2, $3), ($1, $4, $5)`: {ws, pageThread, followedConv, offThread, offConv},
	})

	if err := db.MigrateTo(t.Context(), d, beforeTheDrop(t)); err != nil {
		t.Fatal(err)
	}
	for conv, want := range map[uuid.UUID]string{followedConv: agent, offConv: "-"} {
		if got := rawScalar[string](t, raw, `SELECT coalesce(responder_id::text, '-') FROM conversations WHERE id = $1`, conv); got != want {
			t.Errorf("responder of %s = %s, want %s", conv, got, want)
		}
	}
	if got := rawScalar[int64](t, raw, `SELECT count(*) FROM conversation_mirror_problems() AS p(what) WHERE what LIKE '%page threads%'`); got != 0 {
		t.Errorf("page thread mirror problems after the migration = %d", got)
	}
	for thread, want := range map[uuid.UUID]string{
		pageThread:  "open|false|service_account|false",
		offThread:   "open|false||false",
		blockThread: "resolved|true|builtin|true",
	} {
		got := rawScalar[string](t, raw, `SELECT concat_ws('|', status, coalesce((resolved_at IS NOT NULL)::text, ''), coalesce(agent_kind, ''), agent_off::text)
			FROM threads WHERE id = $1`, thread)
		if got != want {
			t.Errorf("thread %s = %s, want %s", thread, got, want)
		}
	}
}
