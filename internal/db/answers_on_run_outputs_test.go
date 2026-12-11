package db_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const (
	answersOnRunOutputs       = 91
	answersOnRunOutputsFile   = "00091_answers_on_run_outputs.sql"
	answersMatchTheirFindings = `SELECT coalesce(string_agg(coalesce(f.id, a.id)::text, ',' ORDER BY coalesce(f.id, a.id)), 'none')
FROM findings f FULL JOIN run_answers a ON a.id = f.id
WHERE a.id IS NULL OR f.id IS NULL OR to_jsonb(f) - 'folder_id' IS DISTINCT FROM to_jsonb(a) - 'run_id'`
	answersWrittenAfterTheBackfill = `INSERT INTO findings SELECT (jsonb_populate_record(f, jsonb_build_object('id', 'f2000000-0000-4000-8000-000000000001', 'answer_id', 'f2000000-0000-4000-8000-000000000001',
    'agent_request_id', NULL, 'title', 'Saved without a run after the backfill', 'created_at', '2026-12-10T08:00:00Z'))).*
FROM findings f WHERE f.id = '657b7c35-e6c9-43a3-8c59-98f41b1bb238';
UPDATE findings SET kept_at = '2026-12-10T09:00:00Z' WHERE id = '657b7c35-e6c9-43a3-8c59-98f41b1bb238';
UPDATE findings SET observation_id = '041f7b9e-938e-4449-bf9e-f6461a346ba6' WHERE id = '7b7c78bf-dd59-4f2e-aacb-51aed8d64b08';
UPDATE findings SET observation_id = '041f7b9e-938e-4449-bf9e-f6461a346ba6', kept_at = '2026-12-10T09:30:00Z' WHERE id = 'b6fefe77-2ff8-4c2b-97df-00ff61c872dd';
DELETE FROM runs WHERE id = '09d66d9c-5bd6-44e4-8485-60be18e1864f';
DELETE FROM findings WHERE id = 'db95577c-be3b-4005-9bc2-3c43ceaafa1c'`
)

func answersFixture(t *testing.T) *dbtest.Database {
	t.Helper()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, beforeConversationMigrations); err != nil {
		t.Fatal(err)
	}
	loadConversationFixture(t, raw)
	if err := db.MigrateTo(t.Context(), d, answersOnRunOutputs-1); err != nil {
		t.Fatal(err)
	}
	raw.Exec(t, answersWrittenAfterTheBackfill)
	if err := db.MigrateTo(t.Context(), d, answersOnRunOutputs); err != nil {
		t.Fatalf("migrating through %s: %v", answersOnRunOutputsFile, err)
	}
	return raw
}

func TestEveryFindingReadsTheSameThroughItsAnswerOutput(t *testing.T) {
	t.Parallel()
	raw := answersFixture(t)
	checkBackfill(t, raw, []backfillCheck{
		{"every finding reads the same through run_answers", answersMatchTheirFindings, "none"},
		{"an answer saved without a run after the backfill gets its system run", `SELECT origin || '/' || state || '/' || (agent_id = ` + observerID + `)::text FROM runs WHERE id = 'f2000000-0000-4000-8000-000000000001'`, "system/succeeded/true"},
		{"an answer whose run went keeps that run's id as its public id", `SELECT run_id || '=' || answer_id FROM run_answers WHERE id = 'b6fefe77-2ff8-4c2b-97df-00ff61c872dd'`,
			"b6fefe77-2ff8-4c2b-97df-00ff61c872dd=09d66d9c-5bd6-44e4-8485-60be18e1864f"},
		{"an answer outside an observation has no ref", `SELECT coalesce(ref_kind, '-') || '/' || coalesce(ref_id::text, '-') FROM run_outputs WHERE kind = 'answer' AND body ->> 'finding_id' = '9dfc678d-c835-4b85-a118-9de26a2a9794'`, "-/-"},
		{"a run's last output seq covers its answer", `SELECT count(*)::text FROM runs n JOIN run_outputs o ON o.run_id = n.id WHERE o.seq > n.last_output_seq`, "0"},
	})
}

func TestAnAnswerFollowsItsFindingWhenItsRunDashboardOrObservationGoes(t *testing.T) {
	t.Parallel()
	raw := answersFixture(t)
	steps := []struct{ name, sql string }{
		{"the run of a kept answer goes", `DELETE FROM runs WHERE id = 'e4659762-4915-41e1-ab02-3abda9a838d8'`},
		{"the run of an answer kept on a dashboard goes", `DELETE FROM runs WHERE id = 'b0161a08-7d31-418b-889e-36bd2e0d8d55'`},
		{"a dashboard with answers goes", `DELETE FROM dashboards WHERE id = '4ca0a321-6a8b-4123-a889-9b901b979994'`},
		{"an observation holding answers goes", `DELETE FROM observations WHERE id = '041f7b9e-938e-4449-bf9e-f6461a346ba6'`},
	}
	for _, step := range steps {
		raw.Exec(t, step.sql)
		if got := rawScalar[string](t, raw, answersMatchTheirFindings); got != "none" {
			t.Fatalf("after %s, these findings and answers differ: %s", step.name, got)
		}
	}
	if got := rawScalar[string](t, raw, `SELECT count(*)::text FROM run_answers`); got != "0" {
		t.Errorf("%s answers are left after their observation went", got)
	}
}

func TestTheAnswerOutputMigrationGoesDownAndComesBack(t *testing.T) {
	t.Parallel()
	raw := answersFixture(t)
	raw.Exec(t, migrationDown(t, answersOnRunOutputsFile))
	if got := rawScalar[string](t, raw, `SELECT (to_regclass('run_answers') IS NULL)::text`); got != "true" {
		t.Fatalf("run_answers is still there after going down")
	}
	raw.Exec(t, migrationUp(t, answersOnRunOutputsFile))
	if got := rawScalar[string](t, raw, answersMatchTheirFindings); got != "none" {
		t.Errorf("after coming back, these findings and answers differ: %s", got)
	}
}
