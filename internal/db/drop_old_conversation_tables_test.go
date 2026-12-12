package db_test

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

var oldConversationTables = []string{
	"thread_reads", "thread_mentions", "thread_messages", "thread_id_map", "chat_queued_turns",
	"evidence_pins", "agent_request_builds", "agent_requests", "threads", "chats",
}

var readsAnOldConversationTable = regexp.MustCompile(`(?is)\b(?:from|join|update|into|using|table)\s+(?:public\.)?"?(?:` + strings.Join(oldConversationTables, "|") + `)\b"?|\bfrom\s[^;]{0,300}?,\s*(?:public\.)?"?(?:` + strings.Join(oldConversationTables, "|") + `)\b"?`)

func TestTheOldConversationTablesAreGone(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	for _, table := range oldConversationTables {
		if rawScalar[bool](t, raw, `SELECT to_regclass($1) IS NOT NULL`, table) {
			t.Errorf("the table %s is still there", table)
		}
	}
	for name, query := range map[string]string{
		"view":     `SELECT viewname || ': ' || definition FROM pg_views WHERE schemaname = 'public'`,
		"function": `SELECT p.proname || ': ' || pg_get_functiondef(p.oid) FROM pg_proc p WHERE p.pronamespace = 'public'::regnamespace AND p.prokind = 'f'`,
		"trigger":  `SELECT tgname || ': ' || pg_get_triggerdef(oid) FROM pg_trigger WHERE NOT tgisinternal`,
		"policy":   `SELECT policyname || ': ' || coalesce(qual, '') || coalesce(with_check, '') FROM pg_policies WHERE schemaname = 'public'`,
	} {
		rows, err := raw.SQLDB(t).QueryContext(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var definition string
			if err := rows.Scan(&definition); err != nil {
				t.Fatal(err)
			}
			for _, match := range readsAnOldConversationTable.FindAllString(definition, -1) {
				t.Errorf("a %s still uses %q: %.80s", name, strings.Join(strings.Fields(match), " "), definition)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		_ = rows.Close()
	}
}

func TestTheMessagesOfAnswersThatAreGoneAreDeletedAndTheOthersKept(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, mustVersion(t, "delete_the_messages_of_answers_that_are_gone")-1); err != nil {
		t.Fatal(err)
	}
	s := &oldShapes{t: t, ws: workspace.DefaultID, by: uuid.New()}
	talk := s.conversation("home", "", nil, "shared")
	live := uuid.New()
	run := s.run(`{}`)
	s.exec(`INSERT INTO run_outputs (workspace_id, run_id, seq, kind, body) VALUES ($1, $2, 1, 'answer', jsonb_build_object('finding_id', $3::text))`, s.ws, run, live)
	answer := func(finding string) uuid.UUID {
		return s.message(oldMessage{conversation: talk, refs: fmt.Sprintf(`{"anchor":{"kind":"answer","finding_id":"%s"}}`, finding)})
	}
	gone, kept, notUUID := answer(uuid.NewString()), answer(live.String()), answer("not-a-uuid")
	plain := s.message(oldMessage{conversation: talk, refs: `{"anchor":{"panel_id":"p1"}}`})
	s.seed(raw)
	raw.Exec(t, `INSERT INTO messages (workspace_id, conversation_id, kind, state, author_kind, author_id, author_name, body, refs)
		SELECT $1, $2, 'message', 'sent', 'user', $3, 'Ada', 'hi', jsonb_build_object('anchor', jsonb_build_object('kind', 'answer', 'finding_id', gen_random_uuid()::text))
		FROM generate_series(1, 2500)`, s.ws, talk, s.by)

	if err := db.MigrateTo(t.Context(), d, mustVersion(t, "delete_the_messages_of_answers_that_are_gone")); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		id   uuid.UUID
		want bool
	}{"an answer that is gone": {gone, false}, "an answer that is there": {kept, true}, "an anchor that is no uuid": {notUUID, true}, "a message anchored to a panel": {plain, true}} {
		if got := rawScalar[bool](t, raw, `SELECT EXISTS (SELECT 1 FROM messages WHERE id = $1)`, c.id); got != c.want {
			t.Errorf("%s: the message exists = %v, want %v", name, got, c.want)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM messages WHERE refs #>> '{anchor,kind}' = 'answer'`); n != 2 {
		t.Errorf("%d answer messages after the delete, want the live one and the one with no uuid", n)
	}
	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM schema_notes()`); n != 0 {
		t.Errorf("%d notes on a database that skipped nothing", n)
	}
}

func beforeTheDrop(t *testing.T) int64 {
	t.Helper()
	return mustVersion(t, "drop_the_old_conversation_tables") - 1
}

func migrateBeforeTheDrop(t *testing.T, raw *dbtest.Database, d *db.DB) error {
	t.Helper()
	if err := db.MigrateTo(t.Context(), d, beforeTheDrop(t)); err != nil {
		return err
	}
	return raw.EnsureAppRole(t.Context())
}

func newBeforeTheDrop(t *testing.T) *dbtest.Database {
	t.Helper()
	raw := dbtest.NewAtVersion(t, beforeTheDrop(t))
	if err := raw.EnsureAppRole(t.Context()); err != nil {
		t.Fatal(err)
	}
	return raw
}
