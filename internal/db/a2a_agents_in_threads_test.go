package db_test

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const mirrorCheckSource = `SELECT prosrc FROM pg_proc WHERE proname = 'conversation_mirror_problems'`

func TestTheWayBackFromA2AAgentsInThreadsRestoresTheMirrorCheckOfTheStepBefore(t *testing.T) {
	t.Parallel()
	raw := newBeforeTheDrop(t)
	_, before := stepFile(t, "page_discussion_responder")
	_, afterStart, _ := strings.Cut(before, "AS $$")
	want, _, _ := strings.Cut(afterStart, "$$;")
	if got := rawScalar[string](t, raw, mirrorCheckSource); !strings.Contains(got, "t.agent_kind = 'a2a'") {
		t.Fatalf("the mirror check does not know an A2A thread agent: %s", got)
	}

	if err := db.MigrateDownTo(t.Context(), raw.DB, mustVersion(t, "a2a_agents_in_threads")-1); err != nil {
		t.Fatal(err)
	}

	if got := rawScalar[string](t, raw, mirrorCheckSource); strings.TrimSpace(got) != strings.TrimSpace(want) {
		t.Errorf("the mirror check after the way back is not the one of the step before:\n%s", got)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM conversation_mirror_problems()`); n != 0 {
		t.Errorf("mirror problems = %d", n)
	}
}
