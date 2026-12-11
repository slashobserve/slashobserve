package answers_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/answers"
	"github.com/slashobserve/slashobserve/internal/auth"
)

func TestAnAnswerKeptInAnObservationResolvesByRunAndByRowAfterItsDashboardIsDeleted(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ed := w.user(t, "ed", auth.RoleEditor)
	board := w.dashboard(t, ed, w.general, "Checkout")
	run := w.run(t, ed, board)
	w.save(t, ed, answers.SaveInput{AgentRequestID: run, Evidence: evidence(t, 1)})
	saved, _, err := w.svc.SaveAsObservation(ctxAs(t, ed), ed, run)
	if err != nil {
		t.Fatal(err)
	}
	if saved.ID != run.String() || saved.RowID == saved.ID || saved.ObservationID == "" {
		t.Fatalf("saved answer: id %s, row %s, observation %q, run %s", saved.ID, saved.RowID, saved.ObservationID, run)
	}

	if err := w.dash.Delete(ctxAs(t, ed), ed, board); err != nil {
		t.Fatal(err)
	}
	if got := w.count(t, `SELECT count(*) FROM runs WHERE id = $1`, run); got != 0 {
		t.Fatalf("the run outlived its dashboard: %d", got)
	}

	for name, asked := range map[string]string{"run id": saved.ID, "row id": saved.RowID} {
		got, err := w.svc.Get(ctxAs(t, ed), ed, id(t, asked))
		if err != nil {
			t.Fatalf("get by %s: %v", name, err)
		}
		if got.ID != saved.ID || got.RowID != saved.RowID || got.ObservationID != saved.ObservationID {
			t.Errorf("get by %s = id %s, row %s, observation %s", name, got.ID, got.RowID, got.ObservationID)
		}
	}
}
