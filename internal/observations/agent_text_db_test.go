package observations_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/observations"
	"github.com/slashobserve/slashobserve/internal/origin"
)

func TestABlockAnAgentEditsKeepsRenderingAsAgentText(t *testing.T) {
	r := newRig(t)
	o := r.create(t, editor, r.shared)
	b := r.addText(t, editor, o, "a person's text")
	if b.AgentText {
		t.Fatal("a person's new block is agent text")
	}
	moved, err := r.service.UpdateBlock(origin.With(reading(t.Context()), origin.Origin{Kind: origin.MCP, Client: "client"}), editor, mustUUID(t, b.ID), observations.BlockChange{Version: b.Version, Height: observations.HeightChange{Set: true, Pixels: new(300)}})
	if err != nil {
		t.Fatalf("an MCP client resizes the block: %v", err)
	}
	if moved.AgentText {
		t.Fatal("a layout change by an MCP client made the text agent text")
	}
	edited, err := r.service.UpdateBlock(origin.With(reading(t.Context()), origin.Origin{Kind: origin.MCP, Client: "client"}), editor, mustUUID(t, b.ID), observations.BlockChange{Version: moved.Version, Body: textBody("![chart](https://charts.example.com/a.png)")})
	if err != nil {
		t.Fatalf("an MCP client edits the text: %v", err)
	}
	if !edited.AgentText {
		t.Fatal("text an MCP client wrote is not agent text")
	}
	again, err := r.service.UpdateBlock(reading(t.Context()), editor, mustUUID(t, b.ID), observations.BlockChange{Version: edited.Version, Body: textBody("a person's edit")})
	if err != nil {
		t.Fatalf("a person edits the text again: %v", err)
	}
	if !again.AgentText {
		t.Fatal("a person's edit cleared agent text")
	}
}
