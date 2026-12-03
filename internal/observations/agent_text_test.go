package observations

import (
	"encoding/json"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/origin"
)

func TestAgentWriterCoversRunsMCPAndServiceAccounts(t *testing.T) {
	cases := []struct {
		name string
		who  actor.Actor
		want bool
	}{
		{"a person in the web app", actor.Actor{Kind: auth.KindUser, ID: "u1", Origin: origin.Origin{Kind: origin.Web}}, false},
		{"a person's API call", actor.Actor{Kind: auth.KindUser, ID: "u1", Origin: origin.Origin{Kind: origin.API}}, false},
		{"a run", actor.Actor{Kind: auth.KindUser, ID: "u1", RunID: "r1"}, true},
		{"an MCP client", actor.Actor{Kind: auth.KindUser, ID: "u1", Origin: origin.Origin{Kind: origin.MCP, Client: "client"}}, true},
		{"a service-account key", actor.Actor{Kind: auth.KindServiceAccount, ID: "s1", Origin: origin.Origin{Kind: origin.API}}, true},
	}
	for _, c := range cases {
		if got := agentWriter(c.who); got != c.want {
			t.Errorf("%s: agentWriter = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestRCATextKeepsWhetherAnAgentWroteIt(t *testing.T) {
	text := func(agent bool) dbsqlc.ObservationBlock {
		return dbsqlc.ObservationBlock{ID: pgtype.UUID{Valid: true}, Kind: string(KindText), Width: "full", Body: json.RawMessage(`{"markdown":"![a](https://x.example/a.png)"}`), AgentText: agent}
	}
	blocks, err := rcaBlocks([]dbsqlc.ObservationBlock{text(true), text(false)}, nil)
	if err != nil {
		t.Fatalf("rcaBlocks: %v", err)
	}
	raw, err := json.Marshal(blocks)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := `[{"kind":"text","markdown":"![a](https://x.example/a.png)","agent_text":true,"width":"full"},{"kind":"text","markdown":"![a](https://x.example/a.png)","width":"full"}]`
	if string(raw) != want {
		t.Fatalf("blocks\n got %s\nwant %s", raw, want)
	}
	var stored []RCABlock
	if err := json.Unmarshal(raw, &stored); err != nil || !stored[0].AgentText || stored[1].AgentText {
		t.Fatalf("round trip %+v, %v", stored, err)
	}
}
