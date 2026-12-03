package findings

import (
	"strings"
	"testing"
)

func TestCheckCoverageKeepsEachSourceOnceWithItsReason(t *testing.T) {
	c, err := CheckCoverage([]string{"prom", " prom ", "loki"}, []NotCheckedInput{
		{Name: "payment logs", Datasource: "loki-payments", Reason: NotCheckedNoAccess},
		{Datasource: "tempo", Reason: NotCheckedOutOfScope, Note: "  traces were not asked for "},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(c.Checked, ",") != "prom,loki" {
		t.Errorf("checked = %v, want prom and loki once each", c.Checked)
	}
	if len(c.NotChecked) != 2 || c.NotChecked[1].Name != "tempo" || c.NotChecked[1].Note != "traces were not asked for" {
		t.Errorf("not checked = %+v, want a missing name to fall back to the uid and a trimmed note", c.NotChecked)
	}
}

func TestCheckCoverageRefusals(t *testing.T) {
	many := make([]NotCheckedInput, MaxNotChecked+1)
	for i := range many {
		many[i] = NotCheckedInput{Name: "x", Reason: NotCheckedNoMatch}
	}
	cases := []struct {
		name       string
		checked    []string
		notChecked []NotCheckedInput
		want       string
	}{
		{"a bad uid", []string{"prom metrics"}, nil, "checked[0] must be a datasource uid"},
		{"an unknown reason", nil, []NotCheckedInput{{Name: "x", Reason: "skipped"}}, "not_checked[0].reason must be one of unreachable, no_access"},
		{"no name or uid", nil, []NotCheckedInput{{Reason: NotCheckedNoMatch}}, "not_checked[0].name is required"},
		{"too many", nil, many, "not_checked takes at most 8 items"},
		{"a multi-line name", nil, []NotCheckedInput{{Name: "a\nb", Reason: NotCheckedNoMatch}}, "not_checked[0].name"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := CheckCoverage(c.checked, c.notChecked); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestUnfinishedReadsSkipAChecked(t *testing.T) {
	c := Coverage{Checked: []string{"prom"}, NotChecked: []NotChecked{{Name: "loki", Datasource: "loki", Reason: NotCheckedNoAccess}}}
	c = c.WithUnfinished([]NotChecked{
		{Name: "prom", Datasource: "prom", Reason: NotCheckedTimedOut},
		{Name: "loki", Datasource: "loki", Reason: NotCheckedTimedOut},
		{Name: "tempo", Datasource: "tempo", Reason: NotCheckedUnreachable},
	})
	if len(c.NotChecked) != 2 || c.NotChecked[0].Reason != NotCheckedNoAccess || c.NotChecked[1].Datasource != "tempo" {
		t.Errorf("not checked = %+v, want the agent's loki item and tempo added", c.NotChecked)
	}
}

func TestCoverageRoundTripsAndAnEmptyOneStoresNothing(t *testing.T) {
	if raw, err := encodeCoverage(Coverage{}); raw != nil || err != nil {
		t.Fatalf("empty coverage encoded as %s, %v", raw, err)
	}
	in := Coverage{Checked: []string{"prom"}, NotChecked: []NotChecked{{Name: "loki", Reason: NotCheckedNoMatch}}, ReadsRefused: 2}
	raw, err := encodeCoverage(in)
	if err != nil {
		t.Fatal(err)
	}
	out := coverageOf(raw)
	if len(out.Checked) != 1 || len(out.NotChecked) != 1 || out.ReadsRefused != 2 {
		t.Errorf("round trip = %+v", out)
	}
}

func TestCoverageNamesOnlyTheDatasourcesTheReaderCanRead(t *testing.T) {
	c := Coverage{
		Checked:    []string{"prom", "es-payments"},
		NotChecked: []NotChecked{{Name: "loki", Datasource: "loki", Reason: NotCheckedTimedOut}, {Name: "payment logs", Reason: NotCheckedNoMatch}},
	}.WithNames(map[string]string{"prom": "Prometheus", "loki": "Loki", "tempo": "Tempo"})
	if len(c.Names) != 2 || c.Names["tempo"] != "" {
		t.Errorf("names = %v, want only the coverage's readable datasources", c.Names)
	}
	if raw, err := encodeCoverage(c); err != nil || strings.Contains(string(raw), "Prometheus") {
		t.Errorf("stored coverage = %s, %v; names are the reader's, never stored", raw, err)
	}
	out := CoverageJSONOf(c)
	if len(out.CheckedDatasources) != 2 || out.CheckedDatasources[0].UID != "prom" || *out.CheckedDatasources[0].Name != "Prometheus" || out.CheckedDatasources[1].Name != nil {
		t.Errorf("checked datasources = %+v, want prom named and the unreadable one by uid only", out.CheckedDatasources)
	}
	if out.NotChecked[0].DatasourceName == nil || *out.NotChecked[0].DatasourceName != "Loki" || out.NotChecked[1].DatasourceName != nil {
		t.Errorf("not checked = %+v", out.NotChecked)
	}
	if empty := CoverageJSONOf(Coverage{}); empty.CheckedDatasources == nil || len(empty.CheckedDatasources) != 0 {
		t.Errorf("empty coverage = %+v, want an empty list", empty)
	}
}
