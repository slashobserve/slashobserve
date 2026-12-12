package db_test

import (
	"fmt"
	"slices"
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
	'holds', (SELECT coalesce(jsonb_agg(jsonb_build_array(r.id, m.id) ORDER BY r.id, m.id), '[]') FROM thread_roots r CROSS JOIN messages m WHERE thread_holds_message(r.id, m.id)),
	'runs', (SELECT coalesce(jsonb_agg(jsonb_build_array(r.id, r.comment_id, r.thread_message_id, r.thread_replied_at) ORDER BY r.id), '[]') FROM run_rows r)
)::text`

const (
	threadHomesBefore = `SELECT coalesce(jsonb_agg(jsonb_build_array(thread_id, conversation_id, message_id, workspace_id) ORDER BY thread_id), '[]')::text FROM thread_id_map`
	threadHomesAfter  = `SELECT coalesce(jsonb_agg(jsonb_build_array(thread_id, conversation_id, message_id, workspace_id) ORDER BY thread_id), '[]')::text FROM thread_homes`
	cardThreadsBefore = `SELECT coalesce(jsonb_agg(jsonb_build_array(message_id, conversation_id, workspace_id) ORDER BY message_id), '[]')::text FROM thread_id_map WHERE message_id IS NOT NULL`
	cardThreadsAfter  = `SELECT coalesce(jsonb_agg(jsonb_build_array(id, conversation_id, workspace_id) ORDER BY id), '[]')::text FROM card_threads`
)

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
	kind         string
	run          any
	legacy       uuid.UUID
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
	if m.kind == "" {
		m.kind = "message"
	}
	s.exec(`INSERT INTO messages (id, workspace_id, conversation_id, thread_id, kind, state, author_kind, author_id, author_name, body, refs, agent_id, agent_off,
			dashboard_id, dashboard_version, resolved_at, resolved_by_kind, resolved_by_id, resolved_by_name, run_id, created_at)
		VALUES ($1, $2, $3, $4, $11::text, 'sent', 'user', $5, 'Ada', 'hi', $6::jsonb, $7, $8, $9, CASE WHEN $9::uuid IS NULL THEN NULL ELSE 1 END,
			CASE WHEN $10::boolean THEN now() END, CASE WHEN $10::boolean THEN 'user' END, CASE WHEN $10::boolean THEN $5::uuid END, CASE WHEN $10::boolean THEN 'Ada' END,
			$12, '2026-01-01 00:00:00+00')`, id, s.ws, m.conversation, m.root, s.by, m.refs, m.agent, m.agentOff, m.dashboard, m.resolved, m.kind, m.run)
	return id
}

func (s *oldShapes) root(m oldMessage) uuid.UUID {
	id := s.message(m)
	thread := id
	if m.legacy != uuid.Nil {
		thread = m.legacy
	}
	s.exec(`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($1, $2, $3, $4)`, s.ws, thread, m.conversation, id)
	return id
}

func (s *oldShapes) run(input string) uuid.UUID {
	id := uuid.New()
	s.exec(`INSERT INTO runs (id, workspace_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin, input)
		VALUES ($1, $2, 'ask', 'ask', 'user', $3, 'Ada', 'person', $4::jsonb)`, id, s.ws, s.by, input)
	return id
}

func (s *oldShapes) mirrored(thread uuid.UUID, dashboard any, messages ...uuid.UUID) {
	s.exec(`INSERT INTO threads (id, workspace_id, dashboard_id, dashboard_version) VALUES ($1, $2, $3, 1)`, thread, s.ws, dashboard)
	for _, message := range messages {
		s.exec(`INSERT INTO thread_messages (id, workspace_id, thread_id, body, author_kind, author_id, author_name, created_at)
			VALUES ($1, $2, $3, 'hi', 'user', $4, 'Ada', '2026-01-01 00:00:00+00')`, message, s.ws, thread, s.by)
	}
}

func (s *oldShapes) replyOfRun(thread uuid.UUID, root uuid.UUID, conversation uuid.UUID, run uuid.UUID) uuid.UUID {
	id := s.message(oldMessage{conversation: conversation, root: root, kind: "run", run: run})
	s.exec(`INSERT INTO thread_messages (id, workspace_id, thread_id, body, author_kind, author_id, author_name, run_id, created_at)
		VALUES ($1, $2, $3, 'hi', 'user', $4, 'Ada', $5, '2026-01-01 00:00:00+00')`, id, s.ws, thread, s.by, run)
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
	legacyThread := uuid.New()
	legacyRoot := s.root(oldMessage{conversation: dashTalk, refs: `{"anchor":{"panel_id":"p3"}}`, dashboard: dash, legacy: legacyThread})
	s.mirrored(legacyThread, dash, legacyRoot)
	s.root(oldMessage{conversation: dashTalk, kind: "run", run: s.run(`{}`), refs: `{"anchor":{"panel_id":"p4"}}`, dashboard: dash})
	s.run(fmt.Sprintf(`{"comment_id":"%s","thread_message_id":"%s"}`, legacyThread, legacyRoot))
	asked := s.run(fmt.Sprintf(`{"comment_id":"%s","thread_message_id":"%s"}`, panel, panel))
	s.mirrored(panel, dash, panel)
	s.replyOfRun(panel, panel, dashTalk, asked)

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
	s.message(oldMessage{conversation: obsTalk, refs: fmt.Sprintf(`{"anchor":{"block_id":"%s"}}`, block)})
	s.message(oldMessage{conversation: obsTalk, kind: "run", run: s.run(`{}`)})
	s.root(oldMessage{conversation: obsTalk, refs: fmt.Sprintf(`{"anchor":{"kind":"answer","finding_id":"%s"}}`, finding)})
	s.root(oldMessage{conversation: obsTalk, refs: fmt.Sprintf(`{"anchor":{"kind":"text","block_id":"%s"}}`, goneBlock)})

	otherTalk := s.conversation("observation", "observation_id", otherObservation, "shared")
	otherPage := s.message(oldMessage{conversation: otherTalk})
	s.exec(`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($1, $2, $3, NULL)`, s.ws, otherPage, otherTalk)
	s.a2a(otherPage, "observation_id", otherObservation, goneAgent)

	privateTalk := s.conversation("home", "", nil, "private")
	s.message(oldMessage{conversation: privateTalk})
	s.root(oldMessage{conversation: privateTalk, refs: fmt.Sprintf(`{"anchor":{"kind":"answer","finding_id":"%s"}}`, finding)})
	s.root(oldMessage{conversation: privateTalk, refs: fmt.Sprintf(`{"anchor":{"kind":"answer","finding_id":"%s"}}`, finding), legacy: uuid.New()})
	s.message(oldMessage{conversation: s.conversation("agent", "agent_id", liveAgent, "shared")})

	s.seed(raw)
	before := rawScalar[string](t, raw, threadViewsSnapshot)
	homesBefore, cardsBefore := rawScalar[string](t, raw, threadHomesBefore), rawScalar[string](t, raw, cardThreadsBefore)

	if err := db.MigrateTo(t.Context(), d, mustVersion(t, "read_threads_from_messages")); err != nil {
		t.Fatal(err)
	}
	if after := rawScalar[string](t, raw, threadViewsSnapshot); after != before {
		t.Errorf("the thread views read differently from messages and conversations:\nbefore %s\nafter  %s", before, after)
	}
	if after := rawScalar[string](t, raw, threadHomesAfter); after != homesBefore {
		t.Errorf("thread_homes differs from the id map:\nmap  %s\nview %s", homesBefore, after)
	}
	if after := rawScalar[string](t, raw, cardThreadsAfter); after != cardsBefore {
		t.Errorf("card_threads differs from the mapped roots:\nmap  %s\nview %s", cardsBefore, after)
	}
	_, body := stepFile(t, "read_threads_from_messages")
	backfill := body[strings.Index(body, "UPDATE conversations v"):strings.Index(body, "CREATE VIEW thread_homes")]
	conversations, messages := snapshot(t, raw, "conversations"), snapshot(t, raw, "messages")
	raw.Exec(t, backfill)
	if snapshot(t, raw, "conversations") != conversations || snapshot(t, raw, "messages") != messages {
		t.Error("running the backfill a second time changed conversations or messages")
	}
	if got := rawScalar[string](t, raw, `SELECT coalesce(legacy_thread_id::text, '') FROM messages WHERE id = $1`, legacyRoot); got != legacyThread.String() {
		t.Errorf("the legacy root keeps the thread id %q, want %s", got, legacyThread)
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
	for name, seed := range map[string]func(s *oldShapes){
		"a root whose anchor is empty": func(s *oldShapes) {
			talk := s.conversation("observation", "observation_id", uuid.New(), "shared")
			s.root(oldMessage{conversation: talk, refs: `{"anchor":{}}`})
		},
		"two page threads in one conversation": func(s *oldShapes) {
			talk := s.conversation("observation", "observation_id", uuid.New(), "shared")
			s.exec(`INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES ($1, $2, $4, NULL), ($1, $3, $4, NULL)`, s.ws, uuid.New(), uuid.New(), talk)
		},
		"a top level message the map does not root": func(s *oldShapes) {
			talk := s.conversation("home", "", nil, "shared")
			s.message(oldMessage{conversation: talk})
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			raw := dbtest.NewUnmigrated(t)
			d := open(t, db.Config{URL: raw.URL()})
			if err := db.MigrateTo(t.Context(), d, mustVersion(t, "read_threads_from_messages")-1); err != nil {
				t.Fatal(err)
			}
			s := &oldShapes{t: t, ws: workspace.DefaultID, by: uuid.New()}
			seed(s)
			s.seed(raw)

			err := db.MigrateTo(t.Context(), d, mustVersion(t, "read_threads_from_messages"))
			if err == nil {
				t.Fatal("the migration passed over a thread root the map and the messages disagree on")
			}
			if !strings.Contains(err.Error(), "thread_homes disagrees with thread_id_map") {
				t.Errorf("the migration failed with %v, want it to say where the two disagree", err)
			}
		})
	}
}

func TestAThreadWhoseIdDiffersFromItsRootMessageKeepsItsIdForRepliesRunsAndPrivateChats(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, mustVersion(t, "read_threads_from_messages")-1); err != nil {
		t.Fatal(err)
	}
	s := &oldShapes{t: t, ws: workspace.DefaultID, by: uuid.New()}
	dash := uuid.New()
	talk := s.conversation("dashboard", "dashboard_id", dash, "shared")
	thread := uuid.New()
	root := s.root(oldMessage{conversation: talk, refs: `{"anchor":{"panel_id":"p1"}}`, dashboard: dash, legacy: thread})
	reply := s.message(oldMessage{conversation: talk, root: root})
	run := s.run(fmt.Sprintf(`{"comment_id":"%s","thread_message_id":"%s"}`, thread, root))
	answer := s.replyOfRun(thread, root, talk, run)

	privateTalk := s.conversation("home", "", nil, "private")
	turn := s.message(oldMessage{conversation: privateTalk})
	privateThread := uuid.New()
	privateRoot := s.root(oldMessage{conversation: privateTalk, refs: `{"anchor":{"kind":"answer","finding_id":"` + uuid.NewString() + `"}}`, legacy: privateThread})
	s.seed(raw)

	if err := db.MigrateTo(t.Context(), d, mustVersion(t, "read_threads_from_messages")); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		sql  string
		arg  uuid.UUID
		want string
	}{
		{"the thread id of the legacy root", `SELECT message_thread_id(id, conversation_id, thread_id)::text FROM messages WHERE id = $1`, root, thread.String()},
		{"the root of the old thread id", `SELECT message_id::text FROM thread_homes WHERE thread_id = $1`, thread, root.String()},
		{"the thread root row", `SELECT string_agg(id::text, ',') FROM thread_roots WHERE id = $1`, thread, thread.String()},
		{"the comment of its run", `SELECT comment_id::text FROM run_rows WHERE id = $1`, run, thread.String()},
		{"the root of the private thread", `SELECT message_id::text FROM thread_homes WHERE thread_id = $1`, privateThread, privateRoot.String()},
		{"the private root as a card", `SELECT id::text FROM card_threads WHERE id = $1`, privateRoot, privateRoot.String()},
		{"a private turn among the roots", `SELECT coalesce(string_agg(message_id::text, ','), '') FROM thread_homes WHERE message_id = $1`, turn, ""},
		{"a private turn among the cards", `SELECT coalesce(string_agg(id::text, ','), '') FROM card_threads WHERE id = $1`, turn, ""},
	} {
		if got := rawScalar[string](t, raw, c.sql, c.arg); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
	if got := rawScalar[string](t, raw, `SELECT message_thread_id(id, conversation_id, thread_id)::text FROM messages WHERE id = $1`, reply); got != thread.String() {
		t.Errorf("a reply of the thread belongs to %q, want %s", got, thread)
	}
	if got, want := rawScalar[string](t, raw, `SELECT string_agg(i::text, ',' ORDER BY i) FROM thread_message_ids($1) AS t(i)`, thread), sortedIDs(root, reply, answer); got != want {
		t.Errorf("the messages of the thread = %s, want %s", got, want)
	}
	for _, message := range []uuid.UUID{root, reply, answer} {
		if !rawScalar[bool](t, raw, `SELECT thread_holds_message($1, $2)`, thread, message) {
			t.Errorf("the thread does not hold its message %s", message)
		}
	}
	if !rawScalar[bool](t, raw, `SELECT thread_replied_at IS NOT NULL AND thread_message_id = $2 FROM run_rows WHERE id = $1`, run, root) {
		t.Error("the run of the thread lost its asking message or its reply")
	}
}

func sortedIDs(ids ...uuid.UUID) string {
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = id.String()
	}
	slices.Sort(names)
	return strings.Join(names, ",")
}
