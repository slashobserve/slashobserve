package revisions

import "testing"

func TestAQueryStepLinksToTheEvidencePanelThatRunsTheSameQuery(t *testing.T) {
	steps := []Step{
		{Phase: "query", Status: "ok", Query: &StepQuery{DatasourceUID: "prom", Text: "sum by (service) (rate(errors[5m]))"}},
		{Phase: "query", Status: "ok", Query: &StepQuery{DatasourceUID: "prom", Text: "sum(rate(requests[5m]))", Empty: true}},
		{Phase: "query", Status: "ok", Query: &StepQuery{DatasourceUID: "ch", Text: "up"}},
		{Phase: "query", Status: "error", Query: &StepQuery{DatasourceUID: "prom", Text: "up"}},
		{Phase: "query", Status: "ok", Query: &StepQuery{DatasourceUID: "prom", Text: "up", EvidenceID: "evidence-4"}},
		{Phase: "query", Status: "ok", Query: &StepQuery{DatasourceUID: "prom", Text: "up"}},
		{Phase: "stage", Status: "ok"},
	}
	evidence := []EvidenceQuery{
		{PanelID: "evidence-1", DatasourceUID: "prom", Text: "sum by (service)\n  (rate(errors[5m]))"},
		{PanelID: "evidence-2", DatasourceUID: "prom", Text: "up"},
		{PanelID: "evidence-3", DatasourceUID: "prom", Text: "up"},
	}
	if !LinkEvidence(steps, evidence) {
		t.Fatal("nothing was linked")
	}
	want := []string{"evidence-1", "", "", "", "evidence-4", "evidence-2"}
	for i, id := range want {
		if got := steps[i].Query.EvidenceID; got != id {
			t.Errorf("step %d evidence_id = %q, want %q", i, got, id)
		}
	}
	if LinkEvidence(steps, evidence) {
		t.Fatal("a second link changed steps already linked")
	}
}

func TestAStepQueryIsCleanedBeforeItIsStored(t *testing.T) {
	long := make([]rune, MaxStepQueryRunes+10)
	for i := range long {
		long[i] = 'x'
	}
	got := cleanStepQuery(&StepQuery{DatasourceUID: "prom", Text: string(long) + "\x00", Rows: -1, Points: -2, Series: -3})
	if len([]rune(got.Text)) != MaxStepQueryRunes || got.Rows != 0 || got.Points != 0 || got.Series != 0 {
		t.Fatalf("cleaned = %d runes, rows %d, points %d, series %d", len([]rune(got.Text)), got.Rows, got.Points, got.Series)
	}
	if cleanStepQuery(nil) != nil {
		t.Fatal("a step with no query gained one")
	}
}
