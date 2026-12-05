package workspace_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/logtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestAPayloadWithoutAWorkspaceBelongsToTheDefaultOne(t *testing.T) {
	t.Parallel()
	logger, _ := logtest.New()
	served := workspace.NewServed(workspace.Default())
	ctx, ok := served.Admit(t.Context(), logger, "c", "")
	if got, has := workspace.From(ctx); !ok || !has || got != workspace.Default() {
		t.Fatalf("Admit(\"\") = %v %v %v, want the default workspace", got, has, ok)
	}
}

func TestAPayloadIsAdmittedOnlyForAServedWorkspace(t *testing.T) {
	t.Parallel()
	logger, logs := logtest.New()
	other := workspace.Workspace{ID: uuid.New()}
	served := workspace.NewServed(workspace.Default(), other)
	for field, want := range map[string]bool{
		other.ID.String():   true,
		workspace.DefaultID: true,
		uuid.NewString():    false,
		"not-a-uuid":        false,
		uuid.Nil.String():   false,
	} {
		ctx, ok := served.Admit(t.Context(), logger, "c", field)
		if ok != want {
			t.Errorf("Admit(%q) = %v, want %v", field, ok, want)
		}
		if _, has := workspace.From(ctx); has != want {
			t.Errorf("Admit(%q) put a workspace on the context: %v", field, has)
		}
	}
	if len(logs.Records(t)) != 3 {
		t.Errorf("logged %d dropped payloads, want 3", len(logs.Records(t)))
	}
}

func TestKeyedStateIsPerWorkspace(t *testing.T) {
	t.Parallel()
	state := workspace.NewKeyed(func() *int { return new(int) })
	a := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	b := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	*state.For(a)++
	again := state.For(a)
	if again != state.For(a) || again == state.For(b) || state.For(t.Context()) == again {
		t.Fatal("one workspace shares its state with another, or loses its own")
	}
	if *state.For(a) != 1 || *state.For(b) != 0 {
		t.Errorf("a=%d b=%d, want 1 and 0", *state.For(a), *state.For(b))
	}
	seen := 0
	state.Each(func(*int) { seen++ })
	if seen != 3 {
		t.Errorf("Each visited %d, want 3", seen)
	}
}
