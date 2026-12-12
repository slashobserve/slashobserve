package db_test

import (
	"io/fs"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestAFindingCreatedOnARunTurnsBackIntoAFindingOnTheWayDown(t *testing.T) {
	t.Parallel()
	matches, err := fs.Glob(os.DirFS("migrations"), "*_finding_created_names_its_run.sql")
	if err != nil || len(matches) != 1 {
		t.Fatalf("the migration: %v %v", matches, err)
	}
	version, err := strconv.ParseInt(strings.SplitN(matches[0], "_", 2)[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := migrateBeforeTheDrop(t, raw, d); err != nil {
		t.Fatal(err)
	}
	insert := `INSERT INTO activity (workspace_id, type, target_kind, target_id, actor_kind, actor_id, actor_name, data) VALUES ($1, 'finding.created', $2, gen_random_uuid(), 'user', gen_random_uuid(), 'Ada', '{}') RETURNING target_id::text`
	run := rawScalar[string](t, raw, insert, workspace.DefaultID, "run")
	refusedBy(t, raw, checkViolation, "activity_type_target_check", `INSERT INTO activity (workspace_id, type, target_kind, target_id, actor_kind, actor_id, actor_name, data) VALUES ($1, 'finding.pinned', 'run', gen_random_uuid(), 'user', gen_random_uuid(), 'Ada', '{}')`, workspace.DefaultID)

	if err := db.MigrateDownTo(t.Context(), d, version-1); err != nil {
		t.Fatalf("migrating down: %v", err)
	}
	if got := rawScalar[string](t, raw, `SELECT target_kind || '|' || target_id::text FROM activity WHERE type = 'finding.created'`); got != "finding|"+run {
		t.Errorf("after the way back: %s, want the event on a finding under the same id", got)
	}
	refusedBy(t, raw, checkViolation, "activity_type_target_check", insert, workspace.DefaultID, "run")
}
