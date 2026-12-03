package proposals

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/dashboards"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func TestAProposalWaitsForItsRequesterOrTheEditorsWhileOpenOnly(t *testing.T) {
	priya := Author{Kind: "user", ID: editorID, Name: "Priya"}
	s := &Service{}
	cases := []struct {
		name string
		item Item
		want string
	}{
		{"requester", Item{State: StateOpen, Awaits: dashboards.AwaitsRequester, Author: priya}, `{"kind":"requester","person":{"kind":"user","id":"` + editorID + `","name":"Priya"}}`},
		{"editors without a loader", Item{State: StateOpen, Awaits: dashboards.AwaitsEditors, Author: priya}, `{"kind":"editors","person":null}`},
		{"merged", Item{State: StateMerged, Awaits: dashboards.AwaitsRequester, Author: priya}, `null`},
		{"discarded", Item{State: StateDiscarded, Awaits: dashboards.AwaitsEditors, Author: priya}, `null`},
	}
	for _, c := range cases {
		w, err := s.waitingFor(context.Background(), c.item, dbsqlc.Proposal{})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got, err := json.Marshal(newWaitingForJSON(w))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%s: waiting_for = %s, want %s", c.name, got, c.want)
		}
	}
}

func TestTheFirstCandidateWhoCanEditIsTheOneAProposalWaitsFor(t *testing.T) {
	ids := []pgtype.UUID{{Bytes: [16]byte{1}, Valid: true}, {Bytes: [16]byte{2}, Valid: true}, {Bytes: [16]byte{3}, Valid: true}}
	asked := 0
	got, err := firstEditor(ids, func(id pgtype.UUID) (Author, bool, error) {
		asked++
		return Author{Kind: "user", ID: id.String(), Name: "n"}, id.Bytes[0] >= 2, nil
	})
	if err != nil || got == nil || got.ID != ids[1].String() || asked != 2 {
		t.Fatalf("firstEditor = %+v, %v after %d checks", got, err, asked)
	}

	got, err = firstEditor(ids, func(pgtype.UUID) (Author, bool, error) { return Author{}, false, nil })
	if err != nil || got != nil {
		t.Fatalf("no editor = %+v, %v", got, err)
	}

	boom := errors.New("boom")
	if _, err := firstEditor(ids, func(pgtype.UUID) (Author, bool, error) { return Author{}, false, boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}
