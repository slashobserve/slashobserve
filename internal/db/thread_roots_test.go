package db_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestTheMigrationKeepsTheResolversOriginOnTheRootSoThreadRootsReadAsThreads(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, mustVersion(t, "read_thread_roots_from_messages")-1); err != nil {
		t.Fatal(err)
	}
	ws := workspace.DefaultID
	observation, block := uuid.New(), uuid.New()
	conv, pageThread, blockThread, reply := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	goneBlockThread, goneAgentThread, goneBlock, goneAccount, agent := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ada := uuid.New()
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO conversations (id, workspace_id, subject_kind, observation_id, visibility) VALUES ($1, $2, 'observation', $3, 'shared')`:                {conv, ws, observation},
		`INSERT INTO threads (id, workspace_id, observation_id, created_at, updated_at) VALUES ($1, $2, $3, '2026-12-01T10:00:00Z', '2026-12-01T10:00:00Z')`: {pageThread, ws, observation},
		`INSERT INTO threads (id, workspace_id, observation_id, block_id, anchor, status, resolved_at, resolved_by_kind, resolved_by_id, resolved_by_name,
		   resolved_origin, resolved_origin_client, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, '{"kind":"text","pos":{"x":0.5,"y":0.5}}', 'resolved', '2026-12-01T12:00:00Z', 'user', $5, 'Ada', 'mcp', 'Claude Code',
		   '2026-12-01T11:00:00Z', '2026-12-01T12:00:00Z')`: {blockThread, ws, observation, block, ada},
		`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($1, $2, $3, NULL), ($1, $4, $3, $4), ($1, $5, $3, $5), ($1, $6, $3, $6)`: {
			ws, pageThread, conv, blockThread, goneBlockThread, goneAgentThread},
		`INSERT INTO observation_blocks (id, workspace_id, observation_id, kind, position, body, created_by_kind, created_by_id, created_by_name)
		 VALUES ($1, $2, $3, 'text', 0, '{}', 'user', $4, 'Ada')`: {block, ws, observation, ada},
		`INSERT INTO threads (id, workspace_id, observation_id, anchor, created_at, updated_at)
		 VALUES ($1, $2, $3, '{"kind":"text","pos":{"x":0.1,"y":0.1}}', '2026-12-01T13:00:00Z', '2026-12-01T13:00:00Z')`: {goneBlockThread, ws, observation},
		`INSERT INTO messages (id, workspace_id, conversation_id, kind, state, author_kind, author_id, author_name, body, refs, created_at)
		 VALUES ($1, $2, $3, 'message', 'sent', 'user', $4, 'Ada', 'on a removed block',
		   jsonb_build_object('anchor', jsonb_build_object('kind', 'text', 'pos', jsonb_build_object('x', 0.1, 'y', 0.1), 'block_id', $5::text)),
		   '2026-12-01T13:00:00Z')`: {goneBlockThread, ws, conv, ada, goneBlock.String()},
		`INSERT INTO agents (id, workspace_id, name, owner_kind, cost_cap_usd) VALUES ($1, $2, 'Deploy bot', 'user', 1)`: {agent, ws},
		`INSERT INTO threads (id, workspace_id, observation_id, anchor, agent_kind, agent_id, created_at, updated_at)
		 VALUES ($1, $2, $3, '{"kind":"text","pos":{"x":0.2,"y":0.2}}', 'service_account', $4, '2026-12-01T14:00:00Z', '2026-12-01T14:00:00Z')`: {goneAgentThread, ws, observation, goneAccount},
		`INSERT INTO messages (id, workspace_id, conversation_id, kind, state, author_kind, author_id, author_name, body, refs, agent_id, created_at)
		 VALUES ($1, $2, $3, 'message', 'sent', 'user', $4, 'Ada', 'for a deleted bot',
		   '{"anchor":{"kind":"text","pos":{"x":0.2,"y":0.2}}}', $5, '2026-12-01T14:00:00Z')`: {goneAgentThread, ws, conv, ada, agent},
		`INSERT INTO messages (id, workspace_id, conversation_id, kind, state, author_kind, author_id, author_name, body, refs, created_at)
		 VALUES ($1, $2, $3, 'message', 'sent', 'user', $4, 'Ada', 'page talk', '{}', '2026-12-01T10:00:00Z')`: {pageThread, ws, conv, ada},
		`INSERT INTO messages (id, workspace_id, conversation_id, kind, state, author_kind, author_id, author_name, body, refs, created_at,
		   resolved_at, resolved_by_kind, resolved_by_id, resolved_by_name)
		 VALUES ($1, $2, $3, 'message', 'sent', 'user', $4, 'Ada', 'on the block',
		   jsonb_build_object('anchor', jsonb_build_object('kind', 'text', 'pos', jsonb_build_object('x', 0.5, 'y', 0.5), 'block_id', $5::text)),
		   '2026-12-01T11:00:00Z', '2026-12-01T12:00:00Z', 'user', $4, 'Ada')`: {blockThread, ws, conv, ada, block.String()},
		`INSERT INTO messages (id, workspace_id, conversation_id, thread_id, kind, state, author_kind, author_id, author_name, body, refs, created_at)
		 VALUES ($1, $2, $3, $4, 'message', 'sent', 'user', $5, 'Ada', 'later', '{}', '2026-12-01T11:30:00Z')`: {reply, ws, conv, blockThread, ada},
	})

	if err := db.MigrateTo(t.Context(), d, beforeTheDrop(t)); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT refs #>> '{resolution,client}' FROM messages WHERE id = $1`, blockThread); got != "Claude Code" {
		t.Errorf("the root's resolver client = %q, want Claude Code", got)
	}
	if got := rawScalar[int64](t, raw, `SELECT count(*) FROM conversation_mirror_problems() AS p(what) WHERE what LIKE '%thread_roots%'`); got != 0 {
		t.Errorf("thread_roots mirror problems after the migration = %d", got)
	}
	for thread, want := range map[uuid.UUID]string{
		pageThread:      "open|" + observation.String() + "||||2026-12-01 10:00:00+00",
		blockThread:     "resolved|" + observation.String() + "|" + block.String() + "|mcp|Claude Code|2026-12-01 12:00:00+00",
		goneBlockThread: "open|" + observation.String() + "||||2026-12-01 13:00:00+00",
	} {
		got := rawScalar[string](t, raw, `SELECT concat_ws('|', status, observation_id, coalesce(block_id::text, ''), coalesce(resolved_origin, ''),
			coalesce(resolved_origin_client, ''), updated_at AT TIME ZONE 'UTC' || '+00') FROM thread_roots WHERE id = $1`, thread)
		if got != want {
			t.Errorf("thread root %s = %s, want %s", thread, got, want)
		}
	}
	if got := rawScalar[string](t, raw, `SELECT concat_ws('|', agent_kind, coalesce(agent_id::text, '')) FROM thread_roots WHERE id = $1`, goneAgentThread); got != "grant|" {
		t.Errorf("a thread whose service account is gone has agent %q, want a grant that no longer answers", got)
	}
}
