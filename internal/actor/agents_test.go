package actor_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.MainOnDemand(m))
}

const workspace = `'00000000-0000-0000-0000-000000000001'`

type agentWorld struct {
	d     *dbtest.Database
	owner pgtype.UUID
}

func newAgentWorld(t *testing.T) *agentWorld {
	t.Helper()
	d := dbtest.New(t)
	user, err := d.Queries().UpsertUser(t.Context(), dbsqlc.UpsertUserParams{OidcIssuer: "https://idp.example.com", OidcSubject: "ed", Email: "ed@example.com", Name: "ed"})
	if err != nil {
		t.Fatal(err)
	}
	return &agentWorld{d: d, owner: user.ID}
}

func (w *agentWorld) uuid(t *testing.T, query string, args ...any) pgtype.UUID {
	t.Helper()
	var raw string
	if err := w.d.SQLDB(t).QueryRowContext(t.Context(), query, args...).Scan(&raw); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	id, err := db.ParseUUID(raw)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (w *agentWorld) runOf(t *testing.T, agent any) pgtype.UUID {
	t.Helper()
	return w.uuid(t, `INSERT INTO runs (workspace_id, kind, intent, input, agent_id, requested_by_kind, requested_by_id, requested_by_name, origin)
		VALUES (`+workspace+`, 'ask', 'ask', '{"prompt": "why"}', COALESCE($1::uuid, (SELECT id FROM agents WHERE builtin AND owner_id IS NULL)), 'user', $2, 'ed', 'person') RETURNING id`, agent, w.owner)
}

func TestTheAgentOfARunIsReadByKind(t *testing.T) {
	t.Parallel()
	w := newAgentWorld(t)
	saved := w.uuid(t, `INSERT INTO agents (workspace_id, name, owner_kind, owner_id, instructions, cost_cap_usd) VALUES (`+workspace+`, 'Checkout watcher', 'user', $1, 'x', 1) RETURNING id`, w.owner)
	a2a := w.uuid(t, `INSERT INTO agents (workspace_id, name, owner_kind, owner_id, instructions, cost_cap_usd, protocol, card_url, endpoint_url)
		VALUES (`+workspace+`, 'Incident bot', 'user', $1, '', 1, 'a2a', 'https://bot.example/card', 'https://bot.example/a2a') RETURNING id`, w.owner)
	account := w.uuid(t, `INSERT INTO service_accounts (name, takes_runs, workspace_id) VALUES ('pager', true, `+workspace+`) RETURNING id`)
	service := w.uuid(t, `INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, service_account_id) VALUES (`+workspace+`, 'pager', 'user', 1, $1) RETURNING id`, account)
	w.d.Exec(t, `INSERT INTO oauth_clients (id, name, redirect_uris) VALUES ('claude-code', 'claude-code', ARRAY['https://client.example.com/cb'])`)
	grant := w.uuid(t, `INSERT INTO oauth_grants (workspace_id, client_id, user_id, resource, expires_at) VALUES (`+workspace+`, 'claude-code', $1, 'https://observe.example.com/mcp', now() + interval '1 day') RETURNING id`, w.owner)
	connected := w.uuid(t, `INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, grant_id) VALUES (`+workspace+`, 'claude-code', 'user', 1, $1) RETURNING id`, grant)

	runs := map[string]pgtype.UUID{
		"builtin":         w.runOf(t, nil),
		"saved":           w.runOf(t, saved),
		"a2a":             w.runOf(t, a2a),
		"service_account": w.runOf(t, service),
		"mcp":             w.runOf(t, connected),
	}
	names := map[string]string{"builtin": "Observer", "saved": "Checkout watcher", "a2a": "Incident bot", "service_account": "pager", "mcp": "claude-code"}
	ids := make([]pgtype.UUID, 0, len(runs)+1)
	for _, id := range runs {
		ids = append(ids, id)
	}
	found, err := actor.LoadAgents(t.Context(), w.d.Queries(), append(ids, pgtype.UUID{})...)
	if err != nil {
		t.Fatal(err)
	}
	for kind, run := range runs {
		if got := found[run]; got.Kind != kind || got.Name != names[kind] {
			t.Errorf("%s run: agent = %+v, want %s %q", kind, got, kind, names[kind])
		}
	}

	actors := make([]*actor.Actor, 0, len(runs)+2)
	for _, run := range runs {
		actors = append(actors, &actor.Actor{RunID: run.String()})
	}
	person, badRun := &actor.Actor{Name: "Ada"}, &actor.Actor{RunID: "not-a-run"}
	if err := actor.Resolve(t.Context(), w.d.Queries(), append(actors, person, badRun)...); err != nil {
		t.Fatal(err)
	}
	for _, a := range actors {
		if a.Agent != found[mustParse(t, a.RunID)] {
			t.Errorf("resolved %+v, want %+v", a.Agent, found[mustParse(t, a.RunID)])
		}
	}
	if person.Agent != (actor.Agent{}) || badRun.Agent != (actor.Agent{}) {
		t.Errorf("an actor with no run got an agent: %+v %+v", person.Agent, badRun.Agent)
	}
}

func mustParse(t *testing.T, raw string) pgtype.UUID {
	t.Helper()
	id, err := db.ParseUUID(raw)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestReadingNoRunsAsksNothingAndAFailedReadIsReported(t *testing.T) {
	t.Parallel()
	w := newAgentWorld(t)
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if found, err := actor.LoadAgents(gone, w.d.Queries()); err != nil || len(found) != 0 {
		t.Errorf("no runs = %v, %v", found, err)
	}
	run := w.runOf(t, nil)
	if _, err := actor.LoadAgents(gone, w.d.Queries(), run); err == nil {
		t.Error("a read on a cancelled context succeeded")
	}
	if err := actor.Resolve(gone, w.d.Queries(), &actor.Actor{RunID: run.String()}); err == nil {
		t.Error("Resolve on a cancelled context succeeded")
	}
}
