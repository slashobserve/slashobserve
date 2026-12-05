package workspace_test

import (
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestLockKeysOfTwoWorkspacesNeverMeet(t *testing.T) {
	t.Parallel()
	a := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	b := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	names := []string{"x", "y:z", ""}
	inA, inB := workspace.LockKeys(a, names), workspace.LockKeys(b, names)
	if len(inA) != len(names) || inA[0] != workspace.LockKey(a, "x") {
		t.Fatalf("got %v", inA)
	}
	for _, ka := range inA {
		for _, kb := range inB {
			if ka == kb {
				t.Errorf("key %q is shared", ka)
			}
		}
	}
}

func TestServedListsItsWorkspacesInAFixedOrderAndFieldNamesTheContextsOne(t *testing.T) {
	t.Parallel()
	a, b := workspace.Workspace{ID: uuid.New()}, workspace.Workspace{ID: uuid.New()}
	first, second := workspace.NewServed(a, b).All(), workspace.NewServed(b, a).All()
	if len(first) != 2 || first[0] != second[0] || first[1] != second[1] {
		t.Fatalf("got %v and %v", first, second)
	}
	if workspace.Field(t.Context()) != "" || workspace.Field(workspace.With(t.Context(), a)) != a.ID.String() {
		t.Error("Field")
	}
}

func TestTheDefaultWorkspaceKeepsTheBareKeyAndAnotherOneDiffers(t *testing.T) {
	t.Parallel()
	other := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	inDefault := workspace.With(t.Context(), workspace.Default())
	for _, name := range []string{"prom", "a:b", ""} {
		if workspace.LockKey(inDefault, name) != name || workspace.LockKey(t.Context(), name) != name || workspace.Qualify(workspace.DefaultID, name) != name {
			t.Errorf("the default workspace changed the key %q", name)
		}
		if workspace.LockKey(other, name) == name {
			t.Errorf("another workspace kept the bare key %q", name)
		}
	}
}
