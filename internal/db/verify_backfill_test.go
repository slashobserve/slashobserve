package db_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const beforeVerification = 71

func TestTheUpgradeStopsWithTheProblemsWhenTheBackfillLeftARowBehind(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeVerification); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, `INSERT INTO audit_export_cursor (xid, seq, occurred_at) VALUES ('5'::xid8, 3, now())`)

	err := db.MigrateTo(t.Context(), d, beforeTheDrop(t))
	if err == nil || !strings.Contains(err.Error(), "the v0.1.8 backfill left rows behind") || !strings.Contains(err.Error(), "the audit export job state is behind audit_export_cursor") {
		t.Fatalf("migrating over a cursor the job state does not hold = %v, want the problem named", err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_proc WHERE proname = 'schema_problems'`); n != 0 {
		t.Error("the failed verification left its function behind")
	}

	raw.Exec(t, `INSERT INTO jobs (name, every_seconds, next_run_at, state) VALUES ('audit_export', 600, now(), '{"xid": "5", "seq": 3}')`)
	if err := db.MigrateTo(t.Context(), d, beforeTheDrop(t)); err != nil {
		t.Fatalf("migrating once the job state holds the cursor: %v", err)
	}
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM schema_problems()`); got != 0 {
		t.Errorf("%d problems after the repair", got)
	}
}

func TestAnInstallWithNothingToCopyPassesTheVerification(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM schema_problems()`); got != 0 {
		t.Errorf("%d problems on an empty install", got)
	}
}

func execWithoutKeys(t *testing.T, raw *dbtest.Database, statements map[string][]any) {
	t.Helper()
	tx, err := raw.SQLDB(t).BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(t.Context(), "SET LOCAL session_replication_role = replica"); err != nil {
		t.Fatal(err)
	}
	for stmt, args := range statements {
		if _, err := tx.ExecContext(t.Context(), stmt, args...); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
}

func schemaProblems(t *testing.T, raw *dbtest.Database) string {
	t.Helper()
	return rawScalar[string](t, raw, `SELECT COALESCE(string_agg(p, E'\n' ORDER BY p), '') FROM schema_problems() p`)
}

func TestEveryPersonStateAndWorkspaceMergeRuleNamesWhatIsMissing(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	ws, user, dash, obs := workspace.DefaultID, uuid.New(), uuid.New(), uuid.New()
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO observation_pins (workspace_id, observation_id, dashboard_id, annotation_id) VALUES ($1, $2, $3, gen_random_uuid())`:                                                                            {ws, obs, dash},
		`INSERT INTO observation_dashboards (workspace_id, observation_id, dashboard_id, created_by_kind, created_by_id) VALUES ($1, $2, $3, 'user', $4)`:                                                            {ws, obs, dash, user},
		`INSERT INTO datasource_access_requests (id, workspace_id, datasource_id, requester_id, requester_name, activity_seq) VALUES (gen_random_uuid(), $1, gen_random_uuid(), $2, 'Ada', 1)`:                       {ws, user},
		`INSERT INTO access_requests (id, workspace_id, dashboard_id, requester_kind, requester_id, requester_name, granters, created_at) VALUES (gen_random_uuid(), $1, $2, 'user', $3, 'Ada', '{}', '2020-01-01')`: {ws, dash, user},
	})

	got := schemaProblems(t, raw)
	for _, want := range []string{
		"observation_links pin rows and observation_pins differ",
		"observation_links link rows and observation_dashboards differ",
		"workspace " + ws + " holds 1 access requests of a dashboard or observation without their target_kind and target_id",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the problems lack %q:\n%s", want, got)
		}
	}
	for _, retired := range []string{"datasource access requests", "no longer open"} {
		if strings.Contains(got, retired) {
			t.Errorf("the problems hold %q, a rule the merged access request writers retired:\n%s", retired, got)
		}
	}

	execWithoutKeys(t, raw, map[string][]any{
		`UPDATE access_requests SET target_kind = 'dashboard', target_id = dashboard_id`: {},
	})
	got = schemaProblems(t, raw)
	for _, gone := range []string{"without their target_kind"} {
		if strings.Contains(got, gone) {
			t.Errorf("the problems still hold %q after the repair:\n%s", gone, got)
		}
	}
	if !strings.Contains(got, "observation_links pin rows") {
		t.Errorf("a rule that was not repaired disappeared:\n%s", got)
	}
}

const beforeToolsAndSyncsRequireDatasources = 73

func TestEveryDatasourceAndProvisionedFileMergeRuleNamesWhatIsMissing(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeToolsAndSyncsRequireDatasources); err != nil {
		t.Fatal(err)
	}
	ws, src, conn, sync1, sync2, user, dash := workspace.DefaultID, uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	tool := func(name string) string {
		return `INSERT INTO mcp_source_tools (workspace_id, source_id, name, state, description, input_schema, hash) VALUES ($1, $2, '` + name + `', 'offered', '', '{}', repeat('a', 64))`
	}
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO mcp_sources (workspace_id, id, uid, name, url) VALUES ($1, $2, 'mcp-a', 'Tools', 'https://tools.test/mcp')`:                                {ws, src},
		`INSERT INTO grafana_connections (workspace_id, id, name, url, token_ciphertext) VALUES ($1, $2, 'Grafana', 'https://grafana.test', '\x01')`:            {ws, conn},
		`INSERT INTO provisioned_dashboards (workspace_id, path, dashboard_id, content_sha256, folder_title) VALUES ($1, 'a.json', $2, repeat('a', 64), 'Ops')`: {ws, dash},
		`INSERT INTO applied_dashboards (workspace_id, path, dashboard_id, content_sha256, applied_by_id) VALUES ($1, 'a.json', $2, repeat('a', 64), $3)`:       {ws, dash, user},
		`INSERT INTO provision_errors (workspace_id, path, message, seen_at) VALUES ($1, 'b.json', 'bad', now())`:                                               {ws},
		tool("first"):  {ws, src},
		tool("second"): {ws, src},
		`INSERT INTO grafana_syncs (workspace_id, id, connection_id, state, finished_at) VALUES ($1, $2, $4, 'finished', now()), ($1, $3, $4, 'finished', now())`: {ws, sync1, sync2, conn},
		`INSERT INTO grafana_sync_items (workspace_id, sync_id, uid, title, outcome) VALUES ($1, $2, 'x', 'X', 'imported')`:                                       {ws, sync1},
		`INSERT INTO model_providers (workspace_id, id, uid, kind, label, models) VALUES ($1, gen_random_uuid(), 'prov', 'anthropic', 'Prov', ARRAY['m'])`:        {ws},
		`INSERT INTO model_provider_lists (workspace_id, provider, failure) VALUES ($1, 'prov', 'down')`:                                                          {ws},
	})

	execWithoutKeys(t, raw, map[string][]any{
		`UPDATE mcp_source_tools SET datasource_id = gen_random_uuid() WHERE name = 'second'`: {},
		`UPDATE grafana_syncs SET datasource_id = gen_random_uuid() WHERE id = $1`:            {sync2},
	})

	got := schemaProblems(t, raw)
	for _, want := range []string{
		"datasources of kind tools and mcp_sources differ in workspace " + ws + ": 0 in the new table, 1 in the old one",
		"datasources of kind import and grafana_connections differ in workspace " + ws + ": 0 in the new table, 1 in the old one",
		"provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors differ in workspace " + ws + ": 0 in the new table, 3 in the old one",
		"mcp_source_tools with a datasource_id and all mcp_source_tools differ in workspace " + ws + ": 1 in the new table, 2 in the old one",
		"grafana_syncs with a datasource_id and all grafana_syncs differ in workspace " + ws + ": 1 in the new table, 2 in the old one",
		"workspace " + ws + " holds 2 mcp_source_tools or grafana_syncs that point at a datasource other than their source or connection",
		"workspace " + ws + " holds 1 grafana_syncs whose items differ in number from their grafana_sync_items rows",
		"workspace " + ws + " holds 1 model_provider_lists rows that their provider does not show a copy of",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the problems lack %q:\n%s", want, got)
		}
	}

	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO datasources (workspace_id, id, uid, kind, type, name, config) VALUES ($1, $2, 'mcp-a', 'tools', 'mcp', 'Tools', '{}')`:                 {ws, src},
		`INSERT INTO datasources (workspace_id, id, uid, kind, type, name, config) VALUES ($1, $2, 'grafana-a', 'import', 'grafana', 'Grafana', '{}')`:      {ws, conn},
		`INSERT INTO provisioned_files (workspace_id, path, kind) VALUES ($1, 'a.json', 'provisioned'), ($1, 'a.json', 'applied'), ($1, 'b.json', 'error')`: {ws},
		`UPDATE mcp_source_tools SET datasource_id = source_id`:                  {},
		`UPDATE grafana_syncs SET datasource_id = connection_id`:                 {},
		`UPDATE grafana_syncs SET items = '[{"uid": "x"}]'::jsonb WHERE id = $1`: {sync1},
		`UPDATE model_providers SET listed_at = now()`:                           {},
	})
	got = schemaProblems(t, raw)
	for _, gone := range []string{"datasources of kind", "provisioned_files and", "mcp_source_tools with", "grafana_syncs with", "point at a datasource", "whose items differ", "model_provider_lists rows"} {
		if strings.Contains(got, gone) {
			t.Errorf("the problems still hold %q after the repair:\n%s", gone, got)
		}
	}
}

func problemsAfter(t *testing.T, raw *dbtest.Database, statements ...string) string {
	t.Helper()
	tx, err := raw.SQLDB(t).BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(t.Context(), "SET LOCAL session_replication_role = replica"); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range statements {
		if _, err := tx.ExecContext(t.Context(), stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	var got string
	if err := tx.QueryRowContext(t.Context(), `SELECT COALESCE(string_agg(p, E'\n' ORDER BY p), '') FROM schema_problems() p`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	return got
}

const (
	aChatRun   = `(SELECT n.id FROM runs n JOIN agent_requests r ON r.id = n.id JOIN conversations v ON v.id = r.chat_id WHERE n.message_id = n.id AND NOT n.read_restricted AND n.input #>> '{scope,agent,id}' IS NULL ORDER BY n.id LIMIT 1)`
	anAnswer   = `(SELECT run_id FROM run_outputs WHERE kind = 'answer' ORDER BY run_id LIMIT 1)`
	pageThread = `(SELECT id FROM threads WHERE observation_id IS NOT NULL AND anchor IS NULL AND block_id IS NULL ORDER BY id LIMIT 1)`
)

func TestEveryConversationMergeRuleNamesWhatIsMissing(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, conversationBackfillCases, threadBackfillCases, answerBackfillCases)
	if got := schemaProblems(t, raw); got != "" {
		t.Fatalf("the backfilled fixture has problems:\n%s", got)
	}
	for _, c := range []struct {
		name       string
		statements []string
		wants      []string
	}{
		{"a chat whose conversation names another owner", []string{`UPDATE conversations SET owner_id = gen_random_uuid() WHERE id = (SELECT id FROM chats WHERE owner_kind = 'user' ORDER BY id LIMIT 1)`}, []string{"holds 1 chats with no private conversation of the same id, owner and subject"}},
		{"a private conversation with no chat", []string{`DELETE FROM chats WHERE id = (SELECT id FROM conversations WHERE visibility = 'private' ORDER BY id LIMIT 1)`}, []string{"holds 1 private conversations with no chats row"}},
		{"a request with no run", []string{`DELETE FROM runs WHERE id = (SELECT id FROM agent_requests ORDER BY id LIMIT 1)`}, []string{"holds 1 agent_requests with no run of the same id", "runs and agent_requests plus findings with no run differ"}},
		{"a run that is no request and no finding", []string{`INSERT INTO runs (workspace_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin) VALUES ('00000000-0000-0000-0000-000000000001', 'ask', 'ask', 'user', gen_random_uuid(), 'Ghost', 'web')`}, []string{"holds 1 runs that are neither an agent request nor the system run of a finding with no run"}},
		{"a counter that is not the events", []string{`UPDATE runs SET last_event_seq = last_event_seq + 1 WHERE id = (SELECT run_id FROM run_events ORDER BY run_id LIMIT 1)`}, []string{"runs whose event count differs from their steps, check failures and cancel request"}},
		{"a missing event", []string{`DELETE FROM run_events WHERE run_id = (SELECT run_id FROM run_events ORDER BY run_id LIMIT 1) AND seq = 1`}, []string{"runs whose event count differs from their steps, check failures and cancel request"}},
		{"a thread with no map row", []string{`DELETE FROM thread_id_map WHERE thread_id = (SELECT id FROM threads ORDER BY id LIMIT 1)`}, []string{"thread_id_map rows and threads differ", "thread_messages with no message of the same id, body and creation time in their thread conversation"}},
		{"a thread message with no message", []string{`DELETE FROM messages WHERE id = (SELECT id FROM thread_messages ORDER BY id LIMIT 1)`}, []string{"thread_messages with no message of the same id, body and creation time"}},
		{"a thread message with another body", []string{`UPDATE messages SET body = body || ' changed' WHERE id = (SELECT id FROM thread_messages ORDER BY id LIMIT 1)`}, []string{"thread_messages with no message of the same id, body and creation time"}},
		{"a reply that left its root", []string{`UPDATE messages SET thread_id = NULL WHERE id = 'd81d9f69-dc4f-4fc5-a25e-6849e6c714df'`}, []string{"threads whose map row or messages do not put their first message at the root of the others"}},
		{"a page thread with a root", []string{`UPDATE thread_id_map SET message_id = (SELECT id FROM messages ORDER BY id LIMIT 1) WHERE thread_id = ` + pageThread}, []string{"threads whose map row or messages do not put their first message at the root of the others"}},
		{"a finding thread root with no anchor", []string{`UPDATE messages SET refs = refs - 'anchor' WHERE id = '7d000000-0000-4000-8000-000000000003'`}, []string{"annotation and finding threads whose first message does not carry the anchor that names them"}},
		{"an annotation thread root with no anchor", []string{`UPDATE messages SET refs = refs - 'anchor' WHERE id = '7d000000-0000-4000-8000-000000000001'`}, []string{"annotation and finding threads whose first message does not carry the anchor that names them"}},
		{"a chat turn that is not its own message", []string{`UPDATE runs SET message_id = NULL WHERE id = ` + aChatRun}, []string{"runs of a copied chat that are not a message of their own in that chat", "runs in a conversation with no message that started them"}},
		{"a chat turn with another body", []string{`UPDATE messages SET body = 'changed' WHERE id = ` + aChatRun}, []string{"runs of a copied chat that are not a message of their own in that chat with the prompt as the body"}},
		{"a run in a thread with no message", []string{`UPDATE runs SET message_id = NULL WHERE id = 'a0000000-0000-4000-8000-000000000003'`}, []string{"runs in a conversation with no message that started them"}},
		{"a run with two run messages", []string{`INSERT INTO messages (workspace_id, conversation_id, thread_id, run_id, kind, author_kind, author_id, author_name, body) SELECT workspace_id, conversation_id, thread_id, run_id, kind, author_kind, author_id, author_name, '' FROM messages WHERE kind = 'run' ORDER BY id LIMIT 1`}, []string{"holds 1 runs with more than one run message"}},
		{"a run message outside its turn", []string{`UPDATE messages SET thread_id = NULL WHERE id = (SELECT id FROM messages WHERE kind = 'run' AND thread_id IS NOT NULL ORDER BY id LIMIT 1)`}, []string{"run messages outside the thread of the message that started their run"}},
		{"a queued turn with no message", []string{`DELETE FROM messages WHERE state = 'queued'`}, []string{"queued chat turns without exactly one queued message carrying their client id"}},
		{"a saved agent run with another message", []string{`UPDATE runs SET message_id = (SELECT id FROM messages WHERE kind = 'message' ORDER BY id LIMIT 1) WHERE id = 'a0000000-0000-4000-8000-000000000001'`}, []string{"saved agent runs outside their agent conversation or not started from a top-level wake or system message"}},
		{"a saved agent run outside its conversation", []string{`UPDATE runs SET conversation_id = NULL WHERE id = 'a0000000-0000-4000-8000-000000000001'`}, []string{"saved agent runs outside their agent conversation"}},
		{"a firing with no message", []string{`UPDATE agent_trigger_firings SET message_id = NULL WHERE run_id IS NOT NULL`}, []string{"trigger firings of a saved agent run that do not name the message of that run"}},
		{"an answer with another title", []string{`UPDATE run_outputs SET body = jsonb_set(body, '{title}', '"changed"') WHERE kind = 'answer' AND run_id = ` + anAnswer}, []string{"findings that are not exactly one answer on their run with their title, markdown and evidence"}},
		{"an answer that is gone", []string{`DELETE FROM run_outputs WHERE kind = 'answer' AND run_id = 'e4659762-4915-41e1-ab02-3abda9a838d8'`}, []string{"answer outputs and findings differ", "findings that are not exactly one answer", "activity rows on a finding that has no answer output", "threads on a finding that has no answer output"}},
		{"an apply that lost the run of its finding", []string{`UPDATE runs SET applies_run_id = NULL WHERE id = 'a0000000-0000-4000-8000-000000000003'`}, []string{"agent_requests that apply a finding whose run is not the applies_run_id of their run"}},
		{"a version output that is gone", []string{`DELETE FROM run_outputs WHERE kind = 'version'`}, []string{"dashboard_versions made by a run that lack the run_id or the version output"}},
		{"a version with no run", []string{`UPDATE dashboard_versions SET run_id = NULL WHERE agent_request_id IS NOT NULL`}, []string{"dashboard_versions made by a run that lack the run_id or the version output"}},
		{"a proposal output that is gone", []string{`DELETE FROM run_outputs WHERE kind = 'proposal' AND ref_kind = 'proposal'`}, []string{"proposals made by a run that lack the proposal output"}},
		{"a suggestion output that is gone", []string{`DELETE FROM run_outputs WHERE kind = 'proposal' AND ref_kind = 'dashboard'`}, []string{"suggestions that lack the proposal output on a dashboard"}},
		{"a draft output that is gone", []string{`DELETE FROM run_outputs WHERE kind = 'draft'`}, []string{"agent_request_builds that lack the draft output"}},
		{"a placement output that is gone", []string{`DELETE FROM run_outputs WHERE kind = 'placement'`}, []string{"evidence_pins that lack the placement output"}},
		{"a block output that is gone", []string{`DELETE FROM run_outputs WHERE kind = 'block'`}, []string{"kept findings, observation runs and run blocks of an observation that lack the block output"}},
		{"a chat pin that is gone", []string{`DELETE FROM person_state WHERE kind IN ('pin', 'archive') AND target_kind = 'conversation'`}, []string{"pinned or archived chats with no pin or archive for their owner"}},
		{"a run pin that is gone", []string{`DELETE FROM person_state WHERE kind IN ('pin', 'archive') AND target_kind = 'run'`}, []string{"pinned or archived agent_requests with no pin or archive for their requester"}},
		{"a thread read that is gone", []string{`DELETE FROM person_state WHERE kind = 'read'`}, []string{"thread_reads with no read row in person_state"}},
		{"a token with no run", []string{`INSERT INTO run_tokens (workspace_id, token_hash, agent_request_id, attempt, expires_at, claim_epoch) SELECT workspace_id, decode(repeat('ab', 32), 'hex'), id, 1, now(), 1 FROM agent_requests ORDER BY id LIMIT 1`}, []string{"run_tokens whose run_id is not their agent_request_id"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := problemsAfter(t, raw, c.statements...)
			for _, want := range c.wants {
				if !strings.Contains(got, want) {
					t.Errorf("the problems lack %q:\n%s", want, got)
				}
			}
		})
	}
}

func TestTheSkippedChatsAndInterruptedRunsAreCountedNotFailed(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, upgradeEdgeCases)
	if got := schemaProblems(t, raw); got != "" {
		t.Errorf("the skipped rows are problems:\n%s", got)
	}
	got := rawScalar[string](t, raw, `SELECT COALESCE(string_agg(n, E'\n' ORDER BY n), '') FROM schema_notes() n`)
	for _, want := range []string{
		"1 chats owned by a service account with no agent were left out, and their runs have no conversation",
		"1 runs were copied as failed with interrupted_by_upgrade because a newer run was changing the same dashboard",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the notes lack %q:\n%s", want, got)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM schema_notes()`); n != 2 {
		t.Errorf("%d notes, want 2", n)
	}
}

func TestAnInstallWithNothingSkippedHasNoNotes(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM schema_notes()`); n != 0 {
		t.Errorf("%d notes on an empty install", n)
	}
}

const staleStar = "person_state star rows and dashboard_stars differ"

func TestARetryLongAfterTheBackfillStillStopsTheUpgrade(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeVerification); err != nil {
		t.Fatal(err)
	}
	ws, user, dash := workspace.DefaultID, uuid.New(), uuid.New()
	execWithoutKeys(t, raw, map[string][]any{`INSERT INTO dashboard_stars (workspace_id, user_id, dashboard_id) VALUES ($1, $2, $3)`: {ws, user, dash}})
	for attempt := range 2 {
		err := db.MigrateTo(t.Context(), d, beforeTheDrop(t))
		if err == nil || !strings.Contains(err.Error(), staleStar) || !strings.Contains(err.Error(), "SLASHOBSERVE_BACKFILL_CHECK=warn") {
			t.Fatalf("attempt %d = %v, want the upgrade to stop on the star and name the variable", attempt, err)
		}
		raw.Exec(t, `UPDATE slashobserve_migrations SET tstamp = tstamp - interval '2 hours' WHERE version_id BETWEEN 61 AND 71`)
	}
}

func TestABackfillThatTookOverAnHourStillStopsTheUpgrade(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 61); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, `UPDATE slashobserve_migrations SET tstamp = now() - interval '2 hours' WHERE version_id = 61`)
	if err := db.MigrateTo(t.Context(), d, beforeVerification); err != nil {
		t.Fatal(err)
	}
	ws, user, dash := workspace.DefaultID, uuid.New(), uuid.New()
	execWithoutKeys(t, raw, map[string][]any{`INSERT INTO dashboard_stars (workspace_id, user_id, dashboard_id) VALUES ($1, $2, $3)`: {ws, user, dash}})
	if err := db.MigrateTo(t.Context(), d, beforeTheDrop(t)); err == nil || !strings.Contains(err.Error(), staleStar) {
		t.Fatalf("migrating after a slow backfill = %v, want the upgrade to stop on the star", err)
	}
}

func TestADevelopmentDatabaseContinuesOnlyWhenTheCheckIsSetToWarn(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL(), BackfillCheckWarns: true})
	if err := db.MigrateTo(t.Context(), d, beforeVerification); err != nil {
		t.Fatal(err)
	}
	ws, user, dash := workspace.DefaultID, uuid.New(), uuid.New()
	execWithoutKeys(t, raw, map[string][]any{`INSERT INTO dashboard_stars (workspace_id, user_id, dashboard_id) VALUES ($1, $2, $3)`: {ws, user, dash}})
	if err := db.MigrateTo(t.Context(), d, lastBackfill); err != nil {
		t.Fatalf("migrating with the check set to warn: %v", err)
	}
	if got := schemaProblems(t, raw); !strings.Contains(got, staleStar) {
		t.Errorf("the check no longer names the star after the warning:\n%s", got)
	}
}

func TestTheBackfillCheckSettingReachesTheMigrationSession(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	for name, cfg := range map[string]db.Config{
		"no direct url":     {URL: raw.URL(), BackfillCheckWarns: true},
		"with a direct url": {URL: raw.URL(), DirectURL: raw.URL(), BackfillCheckWarns: true},
		"unset":             {URL: raw.URL(), DirectURL: raw.URL()},
	} {
		d := open(t, cfg)
		var got string
		if err := db.DirectPool(d).QueryRow(t.Context(), `SELECT COALESCE(current_setting('slashobserve.backfill_check', true), '')`).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if want := map[bool]string{true: "warn", false: ""}[cfg.BackfillCheckWarns]; got != want {
			t.Errorf("%s: the migration session holds %q, want %q", name, got, want)
		}
	}
}

func TestARequestThatAgesOutAfterTheBackfillDoesNotStopTheUpgrade(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforePersonStateBackfill); err != nil {
		t.Fatal(err)
	}
	ws, user, dash := workspace.DefaultID, uuid.New(), uuid.New()
	execWithoutKeys(t, raw, map[string][]any{
		`INSERT INTO access_requests (id, workspace_id, dashboard_id, requester_kind, requester_id, requester_name, granters, created_at) VALUES (gen_random_uuid(), $1, $2, 'user', $3, 'Ada', '{}', now() - interval '30 days' + interval '3 seconds')`: {ws, dash, user},
	})
	if err := db.MigrateTo(t.Context(), d, beforeVerification); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[int](t, raw, `SELECT count(*)::int FROM access_requests WHERE decision IS NULL`); got != 1 {
		t.Fatalf("%d requests were left open by the backfill, want the 1 that had 3 seconds left", got)
	}
	time.Sleep(4 * time.Second)

	if err := db.MigrateTo(t.Context(), d, beforeTheDrop(t)); err != nil {
		t.Fatalf("migrating after the request aged past 30 days: %v", err)
	}
}

func TestAQueuedTurnThatHadAlreadyStartedIsCountedNotFailed(t *testing.T) {
	t.Parallel()
	started := `UPDATE agent_requests SET client_id = '9c000000-0000-4000-8000-0000000000aa' WHERE id = 'eef1842d-12ca-41d9-b087-4c1d55c2b7e9';
INSERT INTO chat_queued_turns (chat_id, prompt, kind, client_id, requested_by_name, origin, workspace_id) VALUES
    ('eef1842d-12ca-41d9-b087-4c1d55c2b7e9', 'Already started', 'ask', '9c000000-0000-4000-8000-0000000000aa', 'Ada', 'web', '00000000-0000-0000-0000-000000000001')`
	raw := backfilledFixture(t, beforeConversationBackfill, conversationBackfillCases, started)
	if got := schemaProblems(t, raw); got != "" {
		t.Errorf("a queued turn that had started is a problem:\n%s", got)
	}
	notes := rawScalar[string](t, raw, `SELECT COALESCE(string_agg(n, E'\n'), '') FROM schema_notes() n`)
	if !strings.Contains(notes, "1 queued turns that had already started") {
		t.Errorf("the notes lack the started queued turn:\n%s", notes)
	}
}

func TestEveryDashboardRecordMessageSessionAndAgentRuleNamesWhatIsMissing(t *testing.T) {
	t.Parallel()
	raw := backfilledFixture(t, beforeConversationBackfill, conversationBackfillCases, threadBackfillCases, answerBackfillCases)
	if got := schemaProblems(t, raw); got != "" {
		t.Fatalf("the backfilled fixture has problems:\n%s", got)
	}
	for _, c := range []struct {
		name       string
		statements []string
		want       string
	}{
		{"a health row a dashboard did not take", []string{`INSERT INTO dashboard_health (dashboard_id, version, checked_at, skipped, issues, workspace_id) VALUES ('` + checkoutBoard + `', 1, now(), '', '[]', '00000000-0000-0000-0000-000000000001')`, `UPDATE dashboards SET health = NULL WHERE id = '` + checkoutBoard + `'`}, "holds 1 dashboards with a dashboard_health row but no health"},
		{"an import a dashboard did not take", []string{`INSERT INTO imports (id, dashboard_id, version, source, importer_version, original, mapping, summary, datasources, report, title, created_by_kind, created_by_id, created_by_name, grafana_uid, workspace_id) VALUES (gen_random_uuid(), '` + checkoutBoard + `', 1, 'grafana', 1, '\x7b7d', '{}', '{}', '[]', '{}', 'Import', 'user', gen_random_uuid(), 'Ada', '', '00000000-0000-0000-0000-000000000001')`, `UPDATE dashboards SET import = NULL WHERE id = '` + checkoutBoard + `'`}, "holds 1 dashboards with an imports row but no import"},
		{"a starter dashboard that is not marked", []string{`INSERT INTO starter_content (key, ref, workspace_id) VALUES ('audit/dashboards/x', '` + checkoutBoard + `', '00000000-0000-0000-0000-000000000001')`}, "holds 1 dashboards of the starter content that are not created_via starter"},
		{"a message that lost its mentions", []string{`UPDATE messages SET refs = refs - 'mentions' WHERE id = (SELECT message_id FROM thread_mentions ORDER BY message_id LIMIT 1)`}, "holds 1 messages whose mentions differ from their thread_mentions rows"},
		{"a run that lost its session", []string{`UPDATE runs SET session = NULL WHERE id = (SELECT agent_request_id FROM run_sessions ORDER BY agent_request_id LIMIT 1)`}, "holds 1 runs whose session is not the state of the latest run_sessions row of their request"},
		{"a workspace with no Observer", []string{`DELETE FROM agents WHERE builtin AND owner_id IS NULL`}, "holds 1 workspaces without exactly one Observer agent"},
		{"a grant that has no agent row", []string{`DELETE FROM agents WHERE grant_id IS NOT NULL`}, "that requests, mentions, threads or chats use with no agent row"},
		{"a service account that has no agent row", []string{`DELETE FROM agents WHERE service_account_id IS NOT NULL`}, "that requests, mentions, threads or chats use with no agent row"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := problemsAfter(t, raw, c.statements...); !strings.Contains(got, c.want) {
				t.Errorf("the problems lack %q:\n%s", c.want, got)
			}
		})
	}
}

func TestStarsHomesInboxMarksAndCursorsMadeAfterTheUpgradeAreNoProblem(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	ws := workspace.DefaultID
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name) VALUES ('https://idp.example', 'ada', 'ada@example.com', 'Ada') RETURNING id::text`)
	dash := rawScalar[string](t, raw, `INSERT INTO dashboards (workspace_id, title, folder_id, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
		VALUES ($1, 'Board', (SELECT id FROM folders WHERE general), 1, 'user', $2, 'Ada', 'direct') RETURNING id::text`, ws, user)
	seq := rawScalar[int64](t, raw, `INSERT INTO activity (workspace_id, type, target_kind, target_id, actor_kind, actor_id, actor_name)
		VALUES ($1, 'dashboard.created', 'dashboard', $2, 'user', $3, 'Ada') RETURNING seq`, ws, dash, user)

	raw.Exec(t, `INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id) VALUES ($1, $2, 'star', 'dashboard', $3)`, ws, user, dash)
	raw.Exec(t, `INSERT INTO person_state (workspace_id, user_id, kind, target_kind, target_id) VALUES ($1, $2, 'home', 'dashboard', $3)`, ws, user, dash)
	raw.Exec(t, `INSERT INTO person_state (workspace_id, user_id, kind, seq, unread, done) VALUES ($1, $2, 'inbox_item', $3, false, true)`, ws, user, seq)
	raw.Exec(t, `INSERT INTO person_state (workspace_id, user_id, kind, read_xid, read_seq) VALUES ($1, $2, 'inbox_cursor', pg_current_xact_id(), $3)`, ws, user, seq)

	if got := schemaProblems(t, raw); got != "" {
		t.Errorf("a star, home, Inbox mark and cursor written only to person_state are problems:\n%s", got)
	}
}

func TestAServiceAccountThatTakesRunsButHasNotRunYetIsNoProblem(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	raw.Exec(t, `INSERT INTO service_accounts (workspace_id, name, takes_runs) VALUES ($1, 'runner', true)`, workspace.DefaultID)
	if got := schemaProblems(t, raw); got != "" {
		t.Errorf("a service account with no agent row before its first run is a problem:\n%s", got)
	}
}
