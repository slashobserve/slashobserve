package db_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func TestAnswerReadsUseTheirIndexes(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	conn, err := pgx.Connect(t.Context(), raw.URL())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close(t.Context()) })
	raw.Exec(t, `WITH made AS (
  INSERT INTO runs (workspace_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin, last_output_seq)
  SELECT '00000000-0000-0000-0000-000000000001', 'ask', 'ask', 'user', gen_random_uuid(), 'Ada', 'system', 1 FROM generate_series(1, 2000)
  RETURNING id, workspace_id
)
INSERT INTO run_outputs (workspace_id, run_id, seq, kind, ref_kind, ref_id, body)
SELECT workspace_id, id, 1, 'answer', 'observation', gen_random_uuid(),
  jsonb_build_object('finding_id', gen_random_uuid(), 'answer_id', id, 'dashboard_id', gen_random_uuid(), 'root_cause_component', 'svc-' || left(id::text, 8), 'title', 't', 'markdown', 'm')
FROM made;
ANALYZE run_outputs`)
	if _, err := conn.Exec(t.Context(), `SET enable_seqscan = off`); err != nil {
		t.Fatal(err)
	}
	const id = `'00000000-0000-4000-8000-000000000001'::uuid`
	for want, query := range map[string]string{
		"run_outputs_answer_finding_key":           `SELECT * FROM run_answers f WHERE f.id = ` + id + ` OR f.answer_id = ` + id,
		"run_outputs_answer_public_key":            `SELECT * FROM run_answers f WHERE f.id = ` + id + ` OR f.answer_id = ` + id,
		"run_outputs_answer_observation_idx":       `SELECT * FROM run_answers f WHERE f.observation_id = ` + id,
		"run_outputs_answer_dashboard_idx":         `SELECT f.agent_request_id FROM run_answers f WHERE f.dashboard_id = ` + id + ` AND f.annotation_id IS NOT NULL`,
		"run_outputs_answer_text_search_idx":       `SELECT f.id FROM run_answers f WHERE f.observation_id IS NOT NULL AND search_vector(coalesce(f.root_cause_component, ''), '', f.title || E'\n\n' || f.markdown, '') @@ to_tsquery('simple', 'checkout')`,
		"run_outputs_answer_root_cause_search_idx": `SELECT f.id FROM run_answers f WHERE f.root_cause_component IS NOT NULL AND search_vector(f.root_cause_component, '', '', '') @@ to_tsquery('simple', 'checkout')`,
	} {
		rows, err := conn.Query(t.Context(), `EXPLAIN `+query)
		if err != nil {
			t.Fatal(err)
		}
		lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		plan := strings.Join(lines, "\n")
		if !strings.Contains(plan, want) {
			t.Errorf("%s does not use %s:\n%s", query, want, plan)
		}
	}
}
