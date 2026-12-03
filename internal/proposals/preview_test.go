package proposals

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/pkg/spec"
)

func TestThePreviewCountsEachPanelChangeAndNamesTheFieldsItChanged(t *testing.T) {
	base := document(t, timeseries("p1", "Latency", 0), timeseries("p2", "Errors", 8), timeseries("p3", "Saturation", 16))
	head := document(t,
		strings.Replace(timeseries("p1", "Latency p99", 0), `"up"`, `"rate(up[5m])"`, 1),
		timeseries("p3", "Saturation", 8),
		timeseries("p4", "Traffic", 16),
	)
	changes, counts := panelPreview(base, head, spec.Changes(base, head), spec.Diff(base, head))
	withComments(changes, map[string]int{"p2": 3})

	if counts != (PanelCounts{Added: 1, Changed: 1, Removed: 1, Moved: 1}) {
		t.Fatalf("counts = %+v", counts)
	}
	got, err := json.Marshal(changes)
	if err != nil {
		t.Fatal(err)
	}
	want := `[` +
		`{"id":"p1","title":"Latency p99","type":"timeseries","change":"changed","fields":["queries","title"],"comments":null},` +
		`{"id":"p3","title":"Saturation","type":"timeseries","change":"moved","fields":["gridPos"],"comments":null},` +
		`{"id":"p4","title":"Traffic","type":"timeseries","change":"added","fields":[],"comments":null},` +
		`{"id":"p2","title":"Errors","type":"timeseries","change":"removed","fields":[],"comments":3}` +
		`]`
	if string(got) != want {
		t.Fatalf("changes =\n%s\nwant\n%s", got, want)
	}
}

func TestARemovedPanelWithoutCommentsCountsZero(t *testing.T) {
	changes := []PanelChange{{ID: "a", Change: spec.ChangeRemoved}, {ID: "b", Change: spec.ChangeChanged}}
	if got := removedPanels(changes); len(got) != 1 || got[0] != "a" {
		t.Fatalf("removed = %v", got)
	}
	withComments(changes, map[string]int{})
	if changes[0].Comments == nil || *changes[0].Comments != 0 || changes[1].Comments != nil {
		t.Fatalf("comments = %v, %v", changes[0].Comments, changes[1].Comments)
	}
}

func TestAPanelFieldIsReadFromItsDiffPathInsideARowAndUnescaped(t *testing.T) {
	cases := []struct {
		path, id, field string
		ok              bool
	}{
		{"/panels/p1/title", "p1", "title", true},
		{"/panels/p1/queries/A/query", "p1", "queries", true},
		{"/panels/row/panels/p2/gridPos/y", "p2", "gridPos", true},
		{"/panels/row/title", "row", "title", true},
		{"/panels/a~1b/unit", "a/b", "unit", true},
		{"/panels/p1", "p1", "", true},
		{"/panels/row/panels", "", "", false},
		{"/panels", "", "", false},
		{"/variables/env/query", "", "", false},
		{"", "", "", false},
	}
	for _, c := range cases {
		id, field, ok := panelField(c.path)
		if id != c.id || field != c.field || ok != c.ok {
			t.Errorf("panelField(%q) = %q, %q, %v; want %q, %q, %v", c.path, id, field, ok, c.id, c.field, c.ok)
		}
	}
}

func TestTheTargetVersionFollowsTheProposalsState(t *testing.T) {
	merged := 6
	cases := []struct {
		item Item
		want *int
	}{
		{Item{State: StateOpen, LatestVersion: 7}, new(8)},
		{Item{State: StateMerged, LatestVersion: 9, MergedVersion: &merged}, &merged},
		{Item{State: StateDiscarded, LatestVersion: 7}, nil},
	}
	for _, c := range cases {
		got := targetVersion(c.item)
		if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
			t.Errorf("targetVersion(%s) = %v, want %v", c.item.State, got, c.want)
		}
	}
}
