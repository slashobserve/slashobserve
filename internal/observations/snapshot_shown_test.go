package observations

import (
	"errors"
	"testing"

	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
)

func TestASnapshotIsShownOnlyWhereOneOfItsBlocksIs(t *testing.T) {
	author := actor.Actor{Kind: auth.KindUser, ID: uuidOf(7).String()}
	other := actor.Actor{Kind: auth.KindUser, ID: uuidOf(8).String()}
	requested := snapshotBlock(1, BlockRequested, author)
	live := snapshotBlock(2, BlockLive, author)
	commenter := folders.Abilities{View: true, Comment: true}
	editor := folders.Abilities{View: true, Comment: true, Edit: true}
	cases := []struct {
		name      string
		abilities folders.Abilities
		viewer    actor.Actor
		blocks    []dbsqlc.ObservationBlock
		inRCA     bool
		want      bool
	}{
		{"a live block", commenter, other, []dbsqlc.ObservationBlock{live}, false, true},
		{"someone else's requested block", commenter, other, []dbsqlc.ObservationBlock{requested}, false, false},
		{"the requester's own requested block", commenter, author, []dbsqlc.ObservationBlock{requested}, false, true},
		{"an editor reads a requested block", editor, other, []dbsqlc.ObservationBlock{requested}, false, true},
		{"no block and no revision", commenter, other, nil, false, false},
		{"no block but an RCA revision", commenter, other, nil, true, true},
		{"an editor reads an unreferenced snapshot", editor, other, nil, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := snapshotShown(tc.abilities, tc.viewer, tc.blocks, func() (bool, error) { return tc.inRCA, nil })
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("shown = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestASnapshotRevisionCheckFailurePassesThrough(t *testing.T) {
	boom := errors.New("boom")
	if _, err := snapshotShown(folders.Abilities{View: true}, actor.Actor{}, nil, func() (bool, error) { return false, boom }); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

func snapshotBlock(n byte, state BlockState, by actor.Actor) dbsqlc.ObservationBlock {
	row := block(n, KindSnapshot, state, int32(n), WidthHalf, `{}`)
	row.CreatedByKind = string(by.Kind)
	if err := row.CreatedByID.Scan(by.ID); err != nil {
		panic(err)
	}
	return row
}
