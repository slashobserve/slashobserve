package findings

import (
	"slices"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/pkg/spec"
)

func TestASharePreviewShowsEachPanelInItsWindowAndNamesTheRefusal(t *testing.T) {
	from := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	f := Finding{
		ID: "f1", Title: "Checkout errors", Markdown: "Checkout 5xx rose to 37/min.\n\nMore.",
		From: from, To: from.Add(time.Hour),
		Evidence: []spec.Panel{{ID: "evidence-1", Title: "Errors"}, {ID: "evidence-2", Title: "Audit"}},
		Windows:  map[string]Window{"evidence-2": {From: from.Add(-time.Hour), To: from}},
		Claims:   []Claim{{Text: "Checkout 5xx rose to 37/min.", Evidence: []string{"evidence-1"}}},
	}
	got := SharePreviewJSONOf(f, SharePreview{
		RunID: "r1", Question: "why is checkout failing",
		Datasources: map[string][]string{"evidence-1": {"prom"}, "evidence-2": {"slashobserve-audit"}},
		Restricted:  &ShareRestriction{Datasources: []string{"slashobserve-audit"}, Evidence: []string{"evidence-2"}, Refused: true, ReadersWithoutAccess: 3},
	})
	if got.Shared.Lead != "Checkout 5xx rose to 37/min." || len(got.Shared.Claims) != 1 || !slices.Equal(got.NotShared, NeverShared) {
		t.Errorf("shared = %+v, not shared = %v", got.Shared, got.NotShared)
	}
	if e := got.Shared.Evidence[1]; e.From != "2026-03-01T09:00:00Z" || e.Datasources[0] != "slashobserve-audit" {
		t.Errorf("evidence-2 = %+v, want its own window and datasource", e)
	}
	if r := got.Restricted; r == nil || r.Code != "restricted_content" || !r.Refused || r.ReadersWithoutAccess != 3 {
		t.Errorf("restricted = %+v", r)
	}
	got = SharePreviewJSONOf(f, SharePreview{Restricted: &ShareRestriction{RunRead: true}})
	if got.Restricted.Code != "restricted_answer" {
		t.Errorf("a run that read Admins-only data without such evidence answers %q", got.Restricted.Code)
	}
}
