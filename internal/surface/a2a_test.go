package surface

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/agent/tools"
)

const a2aAdminOnly = "Only an Admin adds, changes or removes an A2A agent, signed in or with an Admin service-account key; no agent or MCP tool adds, changes or removes one."

func TestNoMCPToolRegistersAnA2AAgent(t *testing.T) {
	t.Parallel()
	if !strings.Contains(claudeRules(t), a2aAdminOnly) {
		t.Fatalf("no CLAUDE.md states %q", a2aAdminOnly)
	}
	for _, tool := range tools.New(tools.Deps{LedgerTool: true}).List() {
		for _, raw := range []json.RawMessage{tool.InputSchema, tool.AgentInputSchema} {
			if len(raw) == 0 {
				continue
			}
			var schema struct {
				Properties map[string]json.RawMessage `json:"properties"`
			}
			if err := json.Unmarshal(raw, &schema); err != nil {
				t.Fatalf("%s: %v", tool.Name, err)
			}
			for _, field := range []string{"card_url", "protocol"} {
				if _, ok := schema.Properties[field]; ok {
					t.Errorf("%s takes %s, so an MCP tool could register an A2A agent", tool.Name, field)
				}
			}
		}
	}
}
