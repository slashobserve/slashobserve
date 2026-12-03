package findings_test

import (
	"context"
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/findings"
)

func TestAReadFindingNamesTheDatasourcesItsReaderCanRead(t *testing.T) {
	r := newRig(t)
	readable := map[string]map[string]string{
		editor.ID: {"prom": "Prometheus", "ch": "ClickHouse"},
		viewer.ID: {"prom": "Prometheus"},
	}
	r.service.NameDatasourcesWith(func(_ context.Context, by auth.Principal) map[string]string {
		return readable[by.ID]
	})
	coverage, err := findings.CheckCoverage([]string{"prom", "ch"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	saved := r.save(t, editor, findings.SaveInput{DashboardID: r.open, Coverage: coverage})

	names := func(by auth.Principal) []string {
		got, err := r.service.Get(reading(t.Context()), by, mustUUID(t, saved.ID))
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, c := range findings.CoverageJSONOf(got.Coverage).CheckedDatasources {
			name := c.UID
			if c.Name != nil {
				name = *c.Name + "=" + c.UID
			}
			out = append(out, name)
		}
		return out
	}
	if got := names(editor); len(got) != 2 || got[0] != "Prometheus=prom" || got[1] != "ClickHouse=ch" {
		t.Errorf("the editor's checked datasources = %v", got)
	}
	if got := names(viewer); len(got) != 2 || got[0] != "Prometheus=prom" || got[1] != "ch" {
		t.Errorf("the viewer's checked datasources = %v, want ch by uid only", got)
	}
	listed, _, err := r.service.List(reading(t.Context()), viewer, findings.ListFilter{DashboardID: r.open}, 10, "")
	if err != nil || len(listed) != 1 || listed[0].Coverage.Names["prom"] != "Prometheus" || listed[0].Coverage.Names["ch"] != "" {
		t.Fatalf("listed = %+v, %v", listed, err)
	}
}
