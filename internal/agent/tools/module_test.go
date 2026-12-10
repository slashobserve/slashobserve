package tools

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
)

func moduleToolNames(r *Registry) []string {
	return toolNames(r.List(), Tool.Module)
}

func TestTheModuleToolsAreListedUnlessTheBuiltInAgentIsOff(t *testing.T) {
	t.Parallel()
	want := []string{nameClaimModelList, nameDraftAgent, nameFinishModelList, nameListModels}
	if got := moduleToolNames(New(Deps{})); !slices.Equal(got, want) {
		t.Errorf("on: module tools = %v, want %v", got, want)
	}
	off := New(Deps{BuiltinAgentOff: true})
	if got := moduleToolNames(off); len(got) != 0 {
		t.Errorf("off: module tools = %v", got)
	}
	if len(off.List()) == 0 {
		t.Error("off: the core tools are gone too")
	}
}

func TestAModuleToolIsUnknownWhenTheBuiltInAgentIsOff(t *testing.T) {
	t.Parallel()
	ctx := auth.WithPrincipal(context.Background(), person(auth.RoleViewer))
	res, err := New(Deps{BuiltinAgentOff: true}).Call(ctx, nameListModels, json.RawMessage(`{}`))
	if err != nil || errorOf(t, res).Code != codeUnknownTool {
		t.Errorf("got %+v, %v", res, err)
	}
}
