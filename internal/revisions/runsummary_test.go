package revisions

import (
	"strconv"
	"testing"
)

func TestASummaryListsEachToolOnceAndStopsAtItsLimit(t *testing.T) {
	steps := []Step{{Tool: agentStepTool}, {Tool: "query_range"}, {Tool: reportRunTool}, {Tool: "query_range"}, {Tool: ""}}
	for i := range maxSummaryTools + 5 {
		steps = append(steps, Step{Tool: "call_mcp_tool", Source: "source " + strconv.Itoa(i)})
	}
	summary := summaryOf(steps, true)
	if len(summary.Tools) != maxSummaryTools || summary.Tools[0] != (RunTool{Name: "query_range"}) || summary.Tools[1] != (RunTool{Name: "call_mcp_tool", Source: "source 0"}) {
		t.Fatalf("tools = %+v, want query_range once, then sources, %d in all", summary.Tools, maxSummaryTools)
	}
	if hidden := summaryOf(steps, false); len(hidden.Tools) != 2 || hidden.Tools[1] != (RunTool{Name: "call_mcp_tool"}) {
		t.Fatalf("without sources, tools = %+v, want query_range and call_mcp_tool", hidden.Tools)
	}
	if empty := summaryOf(nil, true); empty.Tools == nil || len(empty.Tools) != 0 {
		t.Fatalf("no steps gave tools %#v, want an empty list", empty.Tools)
	}
}
