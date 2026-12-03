package dashboards

import (
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

func buildPanelIDs(t *testing.T, r *rig, id pgtype.UUID) []string {
	t.Helper()
	build, found, err := r.service.Build(reading(t.Context()), id)
	if err != nil || !found {
		t.Fatalf("build found %v, err %v", found, err)
	}
	var ids []string
	for _, e := range build.Spec.AllPanels() {
		ids = append(ids, e.Panel.ID)
	}
	return ids
}

func withPanel(base []panelDef, id, query string) []byte {
	return specDef{panels: append(slices.Clone(base), panelDef{id: id, query: query})}.json()
}

func TestABuildSaveThatLosesARaceIsRefusedAndKeepsTheWinnersPanel(t *testing.T) {
	r, p := newProbeRig(t)
	base := []panelDef{{id: "p1", query: "up"}}
	dash := r.createSpec(t, specDef{panels: base})
	id := r.runningRequest(t, dash)
	if _, err := r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
		RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Spec: specDef{panels: base}.json(), Expected: &BuildRevision{},
	}); err != nil {
		t.Fatal(err)
	}
	read, _, err := r.service.Build(reading(t.Context()), id)
	if err != nil {
		t.Fatal(err)
	}
	from := read.Revision()

	var winner error
	p.setDuring("loser_query", func() {
		_, winner = r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
			RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Expected: &from, Spec: withPanel(base, "winner", "winner_query"),
		})
	})
	_, loser := r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
		RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Expected: &from, Spec: withPanel(base, "loser", "loser_query"),
	})
	if winner != nil || !errors.Is(loser, ErrBuildChanged) {
		t.Fatalf("winner err %v, loser err %v, want the loser refused with ErrBuildChanged", winner, loser)
	}
	build, _, err := r.service.Build(reading(t.Context()), id)
	if err != nil {
		t.Fatal(err)
	}
	if ids := buildPanelIDs(t, r, id); build.Saves != 2 || !slices.Equal(ids, []string{"p1", "winner"}) {
		t.Fatalf("build saves %d, panels %v, want 2 saves with the winner's panel", build.Saves, ids)
	}
}

func TestTwoFirstBuildSavesKeepOnlyTheWinner(t *testing.T) {
	r, p := newProbeRig(t)
	base := []panelDef{{id: "p1", query: "up"}}
	dash := r.createSpec(t, specDef{panels: base})
	id := r.runningRequest(t, dash)

	var winner error
	p.setDuring("loser_query", func() {
		_, winner = r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
			RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Expected: &BuildRevision{}, Spec: withPanel(base, "winner", "winner_query"),
		})
	})
	_, loser := r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
		RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Expected: &BuildRevision{}, Spec: withPanel(base, "loser", "loser_query"),
	})
	if winner != nil || !errors.Is(loser, ErrBuildChanged) {
		t.Fatalf("winner err %v, loser err %v, want the loser refused with ErrBuildChanged", winner, loser)
	}
	if ids := buildPanelIDs(t, r, id); !slices.Equal(ids, []string{"p1", "winner"}) {
		t.Fatalf("build panels %v, want the winner's", ids)
	}
}

func TestABuildSaveFromAStaleReadIsRefusedBeforeItRunsAQuery(t *testing.T) {
	r, p := newProbeRig(t)
	base := []panelDef{{id: "p1", query: "up"}}
	dash := r.createSpec(t, specDef{panels: base})
	id := r.runningRequest(t, dash)
	if _, err := r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
		RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Spec: specDef{panels: base}.json(),
	}); err != nil {
		t.Fatal(err)
	}
	p.reset()

	_, err := r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
		RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Expected: &BuildRevision{}, Spec: withPanel(base, "late", "late_query"),
	})
	if !errors.Is(err, ErrBuildChanged) || p.ranContaining("late_query") != 0 {
		t.Fatalf("err %v, late query ran %d times, want ErrBuildChanged with no query", err, p.ranContaining("late_query"))
	}
	if ids := buildPanelIDs(t, r, id); !slices.Equal(ids, []string{"p1"}) {
		t.Fatalf("build panels %v, want the stored build untouched", ids)
	}
}

func TestARebaseThatRacesASaveKeepsTheSaveAndRebasesIt(t *testing.T) {
	r, p := newProbeRig(t)
	dash := r.createDashboard(t, "p1", "p2")
	id := r.runningRequest(t, dash)
	if _, err := r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
		RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Spec: requeried(panelsSpec("t", "p1", "p2"), "p1"),
	}); err != nil {
		t.Fatal(err)
	}
	r.saveConcurrent(t, dash, 1, renamed(panelsSpec("t", "p1", "p2"), "p2", "p2 renamed"))
	read, _, err := r.service.Build(reading(t.Context()), id)
	if err != nil {
		t.Fatal(err)
	}
	from := read.Revision()
	var saved error
	p.setDuring("rate(errors", func() {
		_, saved = r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
			RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Expected: &from,
			Spec: renamed(requeried(panelsSpec("t", "p1", "p2"), "p1"), "p1", "p1 by the save"),
		})
	})

	onto, rebased, err := r.service.RebaseBuild(reading(t.Context()), testUser, id, buildEpoch)
	if saved != nil || err != nil || !rebased || onto != 2 {
		t.Fatalf("save err %v; rebase onto %d, rebased %v, err %v", saved, onto, rebased, err)
	}
	build, _, err := r.service.Build(reading(t.Context()), id)
	if err != nil {
		t.Fatal(err)
	}
	p1, _ := build.Spec.FindPanel("p1")
	p2, _ := build.Spec.FindPanel("p2")
	if build.BaseVersion != 2 || build.Saves != 2 || p1.Panel.Title != "p1 by the save" || p2.Panel.Title != "p2 renamed" {
		t.Fatalf("build base %d, saves %d, p1 %q, p2 %q, want the save rebased onto version 2", build.BaseVersion, build.Saves, p1.Panel.Title, p2.Panel.Title)
	}
}

func TestACommitFromAStaleReadCommitsNothingAndItsRetryKeepsTheSave(t *testing.T) {
	r, _ := newProbeRig(t)
	base := []panelDef{{id: "p1", query: "up"}}
	dash := r.createSpec(t, specDef{panels: base})
	id := r.runningRequest(t, dash)
	if _, err := r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
		RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Spec: withPanel(base, "first", "first_query"),
	}); err != nil {
		t.Fatal(err)
	}
	stale, _, err := r.service.Build(reading(t.Context()), id)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
		RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Spec: withPanel(base, "late", "late_query"),
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := r.service.commitRead(reading(t.Context()), testUser, stale, buildEpoch); !errors.Is(err, ErrBuildChanged) {
		t.Fatalf("commit of a stale read err %v, want ErrBuildChanged", err)
	}
	if got := r.latestNumber(t, dash); got != 1 {
		t.Fatalf("latest version %d after the refused commit, want 1", got)
	}
	if ids := buildPanelIDs(t, r, id); !slices.Equal(ids, []string{"p1", "late"}) {
		t.Fatalf("build panels %v, want the late save kept", ids)
	}

	commit, err := r.service.CommitBuild(reading(t.Context()), testUser, id, buildEpoch)
	if err != nil || commit.Version.Number != 2 {
		t.Fatalf("commit version %d, err %v", commit.Version.Number, err)
	}
	saved, err := r.service.VersionSpec(reading(t.Context()), dash, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := saved.FindPanel("late"); !ok {
		t.Fatal("the committed version lost the save that answered success")
	}
}

func TestASaveAfterTheCommitIsRefusedAsLostAndWritesNoBuild(t *testing.T) {
	r, _ := newProbeRig(t)
	base := []panelDef{{id: "p1", query: "up"}}
	dash := r.createSpec(t, specDef{panels: base})
	id := r.runningRequest(t, dash)
	if _, err := r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
		RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Spec: withPanel(base, "first", "first_query"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.service.CommitBuild(reading(t.Context()), testUser, id, buildEpoch); err != nil {
		t.Fatal(err)
	}

	_, err := r.service.SaveBuild(reading(t.Context()), testUser, BuildSave{
		RequestID: id, ClaimEpoch: buildEpoch, DashboardID: dash, BaseVersion: 1, Expected: &BuildRevision{}, Spec: withPanel(base, "late", "late_query"),
	})
	if !errors.Is(err, ErrBuildLost) {
		t.Fatalf("save after the commit err %v, want ErrBuildLost", err)
	}
	if _, found, err := r.service.Build(reading(t.Context()), id); err != nil || found {
		t.Fatalf("a build after the commit: found %v, err %v", found, err)
	}
}
