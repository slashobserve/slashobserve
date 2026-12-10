package runevents

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

type retentions map[uuid.UUID]time.Duration

func (r retentions) For(ctx context.Context) (config.WorkspaceSettings, error) {
	w, _ := workspace.From(ctx)
	return config.WorkspaceSettings{RunEventRetention: r[w.ID]}, nil
}

type failing struct{}

func (failing) For(context.Context) (config.WorkspaceSettings, error) {
	return config.WorkspaceSettings{}, errors.New("unreadable")
}

type set []workspace.Workspace

func (s set) All() []workspace.Workspace { return s }

type env struct {
	d      *dbtest.Database
	keeper *Keeper
	first  workspace.Workspace
	second workspace.Workspace
	now    time.Time
}

func newEnv(t *testing.T, first, second time.Duration) *env {
	t.Helper()
	d := dbtest.New(t)
	e := &env{d: d, first: workspace.Default(), second: workspace.Workspace{ID: dbtest.SeedWorkspace(t, d)}, now: time.Now().UTC()}
	r := retentions{e.first.ID: first, e.second.ID: second}
	e.keeper = New(d.DB, r, set{e.first, e.second}, slog.New(slog.DiscardHandler))
	e.keeper.batch = 2
	return e
}

func (e *env) month(offset int) time.Time {
	return monthStart(e.now).AddDate(0, offset, 0)
}

func (e *env) partition(t *testing.T, month time.Time) {
	t.Helper()
	e.d.Exec(t, "SELECT run_events_add_partition($1::date)", month)
}

func (e *env) run(t *testing.T, w workspace.Workspace, state string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	e.d.Exec(t, `INSERT INTO runs (id, workspace_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin, state)
		VALUES ($1, $2, 'ask', 'ask', 'user', gen_random_uuid(), 'Test', 'person', $3)`, id, w.ID, state)
	return id
}

func (e *env) event(t *testing.T, w workspace.Workspace, run uuid.UUID, seq int, at time.Time) {
	t.Helper()
	e.d.Exec(t, `INSERT INTO run_events (workspace_id, run_id, seq, kind, at) VALUES ($1, $2, $3, 'step', $4)`, w.ID, run, seq, at)
}

func (e *env) count(t *testing.T, w workspace.Workspace) int {
	t.Helper()
	var n int
	err := e.d.SQLDB(t).QueryRowContext(t.Context(), `SELECT count(*) FROM run_events WHERE workspace_id = $1 AND run_id <> ALL (SELECT id FROM runs WHERE state = 'queued' AND workspace_id = $1 AND requested_by_name = 'Seed')`, w.ID).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func (e *env) partitions(t *testing.T) []string {
	t.Helper()
	names, err := e.d.Queries().ListRunEventsPartitions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(names))
	for _, n := range names {
		out = append(out, n.Name)
	}
	return out
}

func name(month time.Time) string { return partitionPrefix + month.Format(partitionLayout) }

func TestRetentionDropsOnlyOldPartitions(t *testing.T) {
	t.Parallel()
	e := newEnv(t, 90*24*time.Hour, 30*24*time.Hour)
	for _, offset := range []int{-8, -6, -2, -1} {
		e.partition(t, e.month(offset))
	}
	finished := e.run(t, e.first, "succeeded")
	for i, offset := range []int{-8, -6, -2, -1} {
		e.event(t, e.first, finished, i+1, e.month(offset).Add(time.Hour))
	}

	if err := e.keeper.PartitionJob()(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := e.partitions(t)
	for _, offset := range []int{-8, -6} {
		if slices.Contains(got, name(e.month(offset))) {
			t.Errorf("%s was kept: %v", name(e.month(offset)), got)
		}
	}
	for _, offset := range []int{-2, -1, 0, 1, MonthsAhead} {
		if !slices.Contains(got, name(e.month(offset))) {
			t.Errorf("%s is missing: %v", name(e.month(offset)), got)
		}
	}
	if n := e.count(t, e.first); n != 2 {
		t.Errorf("%d events remain, want the two in kept months", n)
	}
}

func TestAMonthKeepsItsPartitionWhileOneWorkspaceStillRetainsIt(t *testing.T) {
	t.Parallel()
	e := newEnv(t, 24*time.Hour, 400*24*time.Hour)
	e.partition(t, e.month(-6))
	if err := e.keeper.PartitionJob()(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(e.partitions(t), name(e.month(-6))) {
		t.Error("a month inside the longer retention was dropped")
	}
}

func TestAPartitionWithAnUnfinishedRunsEventIsKept(t *testing.T) {
	t.Parallel()
	e := newEnv(t, 24*time.Hour, 24*time.Hour)
	e.partition(t, e.month(-6))
	e.partition(t, e.month(-5))
	waiting := e.run(t, e.first, "input_required")
	e.event(t, e.first, waiting, 1, e.month(-6).Add(time.Hour))
	done := e.run(t, e.first, "failed")
	e.event(t, e.first, done, 1, e.month(-5).Add(time.Hour))

	if err := e.keeper.PartitionJob()(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := e.partitions(t)
	if !slices.Contains(got, name(e.month(-6))) || slices.Contains(got, name(e.month(-5))) {
		t.Errorf("partitions = %v", got)
	}
}

func TestThePartitionJobIsIdempotentAndKeepsMonthsAhead(t *testing.T) {
	t.Parallel()
	e := newEnv(t, 24*time.Hour, 24*time.Hour)
	for range 2 {
		if err := e.keeper.PartitionJob()(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	got := e.partitions(t)
	for offset := range MonthsAhead + 1 {
		if !slices.Contains(got, name(e.month(offset))) {
			t.Errorf("%s is missing: %v", name(e.month(offset)), got)
		}
	}
}

func TestAnInterruptedDetachIsFinishedAndDropped(t *testing.T) {
	t.Parallel()
	e := newEnv(t, 24*time.Hour, 24*time.Hour)
	old := e.month(-6)
	e.partition(t, old)
	e.d.Exec(t, "ALTER TABLE run_events DETACH PARTITION "+name(old))
	if err := e.keeper.PartitionJob()(t.Context()); err != nil {
		t.Fatal(err)
	}
	detached, err := e.d.Queries().ListDetachedRunEventsPartitions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(detached, name(old)) {
		t.Errorf("detached partitions = %v", detached)
	}
}

func TestEachWorkspaceLosesOnlyItsOwnExpiredEvents(t *testing.T) {
	t.Parallel()
	e := newEnv(t, 30*24*time.Hour, 400*24*time.Hour)
	day := 24 * time.Hour
	for _, offset := range []int{-3, -2, -1} {
		e.partition(t, e.month(offset))
	}
	for _, w := range []workspace.Workspace{e.first, e.second} {
		finished := e.run(t, w, "succeeded")
		e.event(t, w, finished, 1, e.now.Add(-60*day))
		e.event(t, w, finished, 2, e.now.Add(-59*day))
		e.event(t, w, finished, 3, e.now.Add(-58*day))
		e.event(t, w, finished, 4, e.now.Add(-time.Hour))
	}
	waiting := e.run(t, e.first, "input_required")
	e.event(t, e.first, waiting, 1, e.now.Add(-60*day))

	if err := e.keeper.RetentionJob()(workspace.With(t.Context(), e.first)); err != nil {
		t.Fatal(err)
	}
	if got := e.count(t, e.first); got != 2 {
		t.Errorf("first workspace has %d events, want the recent one and the unfinished run's", got)
	}
	if got := e.count(t, e.second); got != 4 {
		t.Errorf("second workspace has %d events, want all 4", got)
	}
}

func TestAJobThatCannotReadRetentionChangesNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t, 24*time.Hour, 24*time.Hour)
	old := e.month(-6)
	e.partition(t, old)
	e.keeper.settings = failing{}
	if err := e.keeper.PartitionJob()(t.Context()); err == nil {
		t.Error("the partition job ignored an unreadable retention")
	}
	if err := e.keeper.RetentionJob()(workspace.With(t.Context(), e.first)); err == nil {
		t.Error("the retention job ignored an unreadable retention")
	}
	if !slices.Contains(e.partitions(t), name(old)) {
		t.Error("a partition was dropped without a known retention")
	}
}

func TestAPartitionJobWithNoWorkspaceDropsNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t, 24*time.Hour, 24*time.Hour)
	old := e.month(-6)
	e.partition(t, old)
	e.keeper.workspaces = set{}
	if err := e.keeper.PartitionJob()(t.Context()); err == nil {
		t.Error("no error without a workspace")
	}
	if !slices.Contains(e.partitions(t), name(old)) {
		t.Error("a partition was dropped")
	}
}
