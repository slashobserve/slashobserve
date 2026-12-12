package db_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const threadViewsSnapshot = `SELECT jsonb_build_object(
	'roots', (SELECT coalesce(jsonb_agg(to_jsonb(r) ORDER BY r.id), '[]') FROM thread_roots r),
	'thread_of', (SELECT coalesce(jsonb_agg(jsonb_build_array(m.id, message_thread_id(m.id, m.conversation_id, m.thread_id)) ORDER BY m.id), '[]') FROM messages m),
	'members', (SELECT coalesce(jsonb_agg(jsonb_build_array(r.id, i) ORDER BY r.id, i), '[]') FROM thread_roots r CROSS JOIN LATERAL thread_message_ids(r.id) AS t(i)),
	'holds', (SELECT coalesce(jsonb_agg(jsonb_build_array(r.id, m.id) ORDER BY r.id, m.id), '[]') FROM thread_roots r CROSS JOIN messages m WHERE thread_holds_message(r.id, m.id))
)::text`

type oldShapes struct {
	t  *testing.T
	ws string
	by uuid.UUID
	do []func(exec func(sql string, args ...any))
}

func (s *oldShapes) exec(sql string, args ...any) {
	s.do = append(s.do, func(exec func(string, ...any)) { exec(sql, args...) })
}

func (s *oldShapes) conversation(subject, column string, subjectID any, visibility string) uuid.UUID {
	id := uuid.New()
	if column == "" {
		s.exec(`INSERT INTO conversations (id, workspace_id, subject_kind, visibility) VALUES ($1, $2, $3, $4)`, id, s.ws, subject, visibility)
		return id
	}
	s.exec(fmt.Sprintf(`INSERT INTO conversations (id, workspace_id, subject_kind, %s, visibility) VALUES ($1, $2, $3, $4, $5)`, column), id, s.ws, subject, subjectID, visibility)
	return id
}

type oldMessage struct {
	conversation uuid.UUID
	root         any
	refs         string
	agent        any
	agentOff     bool
	dashboard    any
	resolved     bool
}

func (s *oldShapes) message(m oldMessage) uuid.UUID {
	id := uuid.New()
	if m.refs == "" {
		m.refs = "{}"
	}
	s.exec(`INSERT INTO messages (id, workspace_id, conversation_id, thread_id, kind, state, author_kind, author_id, author_name, body, refs, agent_id, agent_off,
			dashboard_id, dashboard_version, resolved_at, resolved_by_kind, resolved_by_id, resolved_by_name, created_at)
		VALUES ($1, $2, $3, $4, 'message', 'sent', 'user', $5, 'Ada', 'hi', $6::jsonb, $7, $8, $9, CASE WHEN $9::uuid IS NULL THEN NULL ELSE 1 END,
			CASE WHEN $10::boolean THEN now() END, CASE WHEN $10::boolean THEN 'user' END, CASE WHEN $10::boolean THEN $5::uuid END, CASE WHEN $10::boolean THEN 'Ada' END,
			now() - interval '1 hour')`, id, s.ws, m.conversation, m.root, s.by, m.refs, m.agent, m.agentOff, m.dashboard, m.resolved)
	return id
}

func (s *oldShapes) root(m oldMessage) uuid.UUID {
	id := s.message(m)
	s.exec(`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($1, $2, $3, $2)`, s.ws, id, m.conversation)
	return id
}

func (s *oldShapes) a2a(thread uuid.UUID, column string, target, agent uuid.UUID) {
	version := ""
	if column == "dashboard_id" {
		version = ", dashboard_version"
	}
	value := ", $3"
	if version != "" {
		value += ", 1"
	}
	s.exec(fmt.Sprintf(`INSERT INTO threads (id, workspace_id, %s%s, agent_kind, agent_id) VALUES ($1, $2%s, 'a2a', $4)`, column, version, value), thread, s.ws, target, agent)
}

func (s *oldShapes) seed(raw *dbtest.Database) {
	s.t.Helper()
	tx, err := raw.SQLDB(s.t).BeginTx(s.t.Context(), nil)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(s.t.Context(), "SET LOCAL session_replication_role = replica"); err != nil {
		s.t.Fatal(err)
	}
	for _, step := range s.do {
		step(func(sql string, args ...any) {
			if _, err := tx.ExecContext(s.t.Context(), sql, args...); err != nil {
				s.t.Fatalf("%s: %v", sql, err)
			}
		})
	}
	if err := tx.Commit(); err != nil {
		s.t.Fatal(err)
	}
}

func TestTheThreadViewsReadFromMessagesAsTheIdMapReadThem(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, mustVersion(t, "read_threads_from_messages")-1); err != nil {
		t.Fatal(err)
	}
	s := &oldShapes{t: t, ws: workspace.DefaultID, by: uuid.New()}
	dash, observation, otherObservation, proposal, finding, annotation, block, goneBlock := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	liveAgent, goneAgent := uuid.New(), uuid.New()
	s.exec(`INSERT INTO agents (id, workspace_id, name, owner_kind, owner_id, cost_cap_usd, protocol, card_url, endpoint_url) VALUES ($1, $2, 'Remote', 'user', $3, 1, 'a2a', 'https://a.example', 'https://a.example/a2a')`, liveAgent, s.ws, s.by)

	dashTalk := s.conversation("dashboard", "dashboard_id", dash, "shared")
	panel := s.root(oldMessage{conversation: dashTalk, refs: `{"anchor":{"panel_id":"p1"}}`, dashboard: dash})
	s.message(oldMessage{conversation: dashTalk, root: panel})
	s.root(oldMessage{conversation: dashTalk, refs: `{"anchor":{"panel_id":"p2"},"resolution":{"origin":"mcp","client":"Claude Code"}}`, dashboard: dash, resolved: true})
	s.root(oldMessage{conversation: dashTalk, refs: fmt.Sprintf(`{"anchor":{"kind":"answer","finding_id":"%s"}}`, finding)})
	off := s.root(oldMessage{conversation: dashTalk, agentOff: true})
	live := s.root(oldMessage{conversation: dashTalk, agent: liveAgent})
	s.a2a(live, "dashboard_id", dash, liveAgent)
	gone := s.root(oldMessage{conversation: dashTalk})
	s.a2a(gone, "dashboard_id", dash, goneAgent)

	homeTalk := s.conversation("home", "", nil, "shared")
	s.root(oldMessage{conversation: homeTalk, refs: fmt.Sprintf(`{"anchor":{"annotation_id":"%s"}}`, annotation)})

	proposalTalk := s.conversation("proposal", "proposal_id", proposal, "shared")
	s.root(oldMessage{conversation: proposalTalk})

	obsTalk := s.conversation("observation", "observation_id", observation, "shared")
	page := s.message(oldMessage{conversation: obsTalk})
	s.exec(`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($1, $2, $3, NULL)`, s.ws, page, obsTalk)
	s.message(oldMessage{conversation: obsTalk})
	onBlock := s.root(oldMessage{conversation: obsTalk, refs: fmt.Sprintf(`{"anchor":{"kind":"text","pos":{"x":0.5,"y":0.5},"block_id":"%s"}}`, block)})
	s.message(oldMessage{conversation: obsTalk, root: onBlock})
	s.root(oldMessage{conversation: obsTalk, refs: fmt.Sprintf(`{"anchor":{"kind":"text","block_id":"%s"}}`, goneBlock)})

	otherTalk := s.conversation("observation", "observation_id", otherObservation, "shared")
	otherPage := s.message(oldMessage{conversation: otherTalk})
	s.exec(`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($1, $2, $3, NULL)`, s.ws, otherPage, otherTalk)
	s.a2a(otherPage, "observation_id", otherObservation, goneAgent)

	s.message(oldMessage{conversation: s.conversation("home", "", nil, "private")})
	s.message(oldMessage{conversation: s.conversation("agent", "agent_id", liveAgent, "shared")})

	s.seed(raw)
	before := rawScalar[string](t, raw, threadViewsSnapshot)

	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := rawScalar[string](t, raw, threadViewsSnapshot); after != before {
		t.Errorf("the thread views read differently from messages and conversations:\nbefore %s\nafter  %s", before, after)
	}
	for thread, want := range map[uuid.UUID]string{gone: goneAgent.String(), live: liveAgent.String(), off: ""} {
		if got := rawScalar[string](t, raw, `SELECT coalesce(refs #>> '{agent,id}', '') FROM messages WHERE id = $1`, thread); got != want {
			t.Errorf("thread %s keeps the agent %q, want %q", thread, got, want)
		}
	}
	if got := rawScalar[string](t, raw, `SELECT coalesce(responder_ref ->> 'id', '') FROM conversations WHERE id = $1`, otherTalk); got != goneAgent.String() {
		t.Errorf("the page discussion keeps the agent %q, want %s", got, goneAgent)
	}
	if got := rawScalar[string](t, raw, `SELECT coalesce(page_thread_id::text, '') FROM conversations WHERE id = $1`, obsTalk); got != page.String() {
		t.Errorf("the page thread = %q, want %s", got, page)
	}
}

func TestTheMigrationRefusesAThreadRootTheIdMapAndTheMessagesDisagreeOn(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, mustVersion(t, "read_threads_from_messages")-1); err != nil {
		t.Fatal(err)
	}
	s := &oldShapes{t: t, ws: workspace.DefaultID, by: uuid.New()}
	observation := uuid.New()
	talk := s.conversation("observation", "observation_id", observation, "shared")
	odd := s.root(oldMessage{conversation: talk, refs: `{"anchor":{}}`})
	s.seed(raw)

	_, err := d.Migrate(t.Context())
	if err == nil {
		t.Fatal("the migration passed over a thread root the map holds and the messages do not")
	}
	if want := "first " + odd.String(); !strings.Contains(err.Error(), want) {
		t.Errorf("the migration failed with %v, want it to name the thread (%q)", err, want)
	}
}
