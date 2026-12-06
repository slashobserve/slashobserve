package auditfolder

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/audit/trail"
	"github.com/slashobserve/slashobserve/internal/dashboards"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/datasource/auditsource"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/logtest"
	"github.com/slashobserve/slashobserve/internal/provision"
	"github.com/slashobserve/slashobserve/internal/queryproxy"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

type env struct {
	t    *testing.T
	d    *dbtest.Database
	seed *Seeder
	logs *logtest.Capture
}

func newEnv(t *testing.T) env {
	t.Helper()
	d := dbtest.New(t)
	logger, logs := logtest.New()
	reg, err := datasource.NewRegistry(logger)
	if err != nil {
		t.Fatal(err)
	}
	in, err := auditsource.Instance(trail.NewReader(d.DB, logger), logger)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.AddBuiltIn(in); err != nil {
		t.Fatal(err)
	}
	access := folders.NewAccess(d.DB)
	dash := dashboards.New(d.DB, queryproxy.NewRunner(reg, logger), access, logger)
	return env{t: t, d: d, seed: New(d.DB, dash, access, provision.Principal, logger), logs: logs}
}

func (e env) strings(query string, args ...any) []string {
	e.t.Helper()
	rows, err := e.d.SQLDB(e.t).QueryContext(e.t.Context(), query, args...)
	if err != nil {
		e.t.Fatalf("%s: %v", query, err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

func (e env) mustSeed() {
	e.t.Helper()
	if err := e.seed.Seed(e.t.Context()); err != nil {
		e.t.Fatalf("Seed: %v", err)
	}
}

const auditDashboards = `SELECT d.title || ' v' || d.latest_version FROM dashboards d JOIN folders f ON f.id = d.folder_id WHERE f.title = 'Audit' ORDER BY d.title`

func TestTheShippedStartersAreKeyedByFileAndTitledFromTheirSpec(t *testing.T) {
	t.Parallel()
	starters, err := Starters()
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, s := range starters {
		keys = append(keys, s.Key)
		if s.Title == "" || len(s.Spec) == 0 {
			t.Errorf("starter %s has no title or spec", s.Key)
		}
	}
	want := []string{"audit/dashboards/agents", "audit/dashboards/data-access", "audit/dashboards/overview", "audit/dashboards/sign-ins"}
	if !slices.Equal(keys, want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
}

func TestSeedingMakesAnAdminsOnlyAuditFolderWithEveryStarterOnceAcrossRestarts(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mustSeed()
	e.mustSeed()
	if got := e.strings(`SELECT admins_only::text FROM folders WHERE title = 'Audit'`); !slices.Equal(got, []string{"true"}) {
		t.Fatalf("Audit folders = %v, want one Admins-only folder", got)
	}
	got := e.strings(auditDashboards)
	want := []string{"Agent and MCP activity v1", "Audit overview v1", "Data access v1", "Sign-ins and access v1"}
	if !slices.Equal(got, want) {
		t.Fatalf("Audit dashboards = %v, want %v", got, want)
	}
	if n := len(e.strings(`SELECT key FROM starter_content`)); n != 5 {
		t.Errorf("starter_content has %d rows, want the folder and four dashboards", n)
	}
	if n := len(e.d.AuditEvents(t, "provision.apply")); n != 4 {
		t.Errorf("%d provision.apply events, want one per starter added", n)
	}
}

func TestANewReleaseUpdatesAStarterAndKeepsSomeoneElsesEditsAsACopy(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mustSeed()
	starters, err := Starters()
	if err != nil {
		t.Fatal(err)
	}
	overview := e.strings(`SELECT ref::text FROM starter_content WHERE key = 'audit/dashboards/overview'`)[0]
	e.d.Exec(t, `INSERT INTO dashboard_versions (workspace_id, dashboard_id, version, parent_version, spec, summary, author_kind, author_id, author_name)
		SELECT '00000000-0000-0000-0000-000000000001', dashboard_id, 2, 1, spec, 'my edit', 'user', gen_random_uuid(), 'Ada' FROM dashboard_versions WHERE dashboard_id = $1 AND version = 1`, overview)
	e.d.Exec(t, `UPDATE dashboards SET latest_version = 2 WHERE id = $1`, overview)

	e.seed.shipped = func() ([]Starter, error) {
		out := slices.Clone(starters)
		for i := range out {
			out[i].Spec = []byte(strings.Replace(string(out[i].Spec), `"now-24h"`, `"now-7d"`, 1))
		}
		return out, nil
	}
	e.mustSeed()
	got := e.strings(auditDashboards)
	if !slices.Contains(got, "Audit overview (your copy) v1") || !slices.Contains(got, "Audit overview v3") || !slices.Contains(got, "Data access v2") {
		t.Fatalf("after a release = %v, want the edited overview kept as a copy and every starter updated", got)
	}
	e.logs.AssertAbsent(t, "could not")
}

func TestADeletedStarterIsAddedAgainButADeletedFolderIsNot(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mustSeed()
	e.d.Exec(t, `DELETE FROM dashboards WHERE id = (SELECT ref FROM starter_content WHERE key = 'audit/dashboards/agents')`)
	e.mustSeed()
	if n := len(e.strings(auditDashboards)); n != 4 {
		t.Fatalf("%d Audit dashboards after deleting one, want it added again", n)
	}

	e.d.Exec(t, `DELETE FROM dashboards WHERE folder_id = (SELECT id FROM folders WHERE title = 'Audit')`)
	e.d.Exec(t, `DELETE FROM folders WHERE title = 'Audit'`)
	e.mustSeed()
	if n := len(e.strings(`SELECT id::text FROM folders WHERE title = 'Audit'`)); n != 0 {
		t.Fatal("a deleted Audit folder was made again")
	}
}

func TestAnExistingAuditFolderIsAdoptedOnlyWhenAdminsOnly(t *testing.T) {
	t.Parallel()
	open := newEnv(t)
	open.d.Exec(t, `INSERT INTO folders (workspace_id, title) VALUES ('00000000-0000-0000-0000-000000000001', 'Audit')`)
	open.mustSeed()
	if n := len(open.strings(auditDashboards)); n != 0 {
		t.Fatalf("%d starters added to a folder everyone can see", n)
	}
	if r := open.logs.Find(t, "the folder named Audit is not Admins only, so the starter audit dashboards are not added; make it Admins only to get them on the next start"); r["folder_id"] == "" {
		t.Errorf("warning = %v", r)
	}

	closed := newEnv(t)
	closed.d.Exec(t, `INSERT INTO folders (workspace_id, title, admins_only) VALUES ('00000000-0000-0000-0000-000000000001', 'Audit', true)`)
	closed.mustSeed()
	if n := len(closed.strings(auditDashboards)); n != 4 {
		t.Fatalf("%d starters added to an existing Admins-only folder, want 4", n)
	}
}

func TestAStarterTheServerMadeBeforeItWasRecordedIsAdoptedNotDuplicated(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mustSeed()
	e.d.Exec(t, `DELETE FROM starter_content WHERE key <> $1`, FolderKey)
	e.mustSeed()
	if n := len(e.strings(auditDashboards)); n != 4 {
		t.Fatalf("%d Audit dashboards, want the four adopted", n)
	}
	if n := len(e.strings(`SELECT key FROM starter_content`)); n != 5 {
		t.Fatalf("%d starter_content rows, want the adoptions recorded", n)
	}
}

func TestStartLogsAFailureWithoutItsText(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.seed.shipped = func() ([]Starter, error) { return nil, errors.New("secret detail") }
	e.seed.Start(t.Context())
	r := e.logs.Find(t, "could not add the Audit folder's starter dashboards; the next start tries again")
	e.logs.AssertSafeFailure(t, r, "audit_folder_failed", "secret detail")

	quiet := newEnv(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	quiet.seed.Start(ctx)
	if len(quiet.logs.Records(t)) != 0 {
		t.Errorf("a cancelled start logged: %s", quiet.logs.String())
	}
}

func TestABrokenStarterFailsAloneAndTheOthersAreAdded(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	starters, err := Starters()
	if err != nil {
		t.Fatal(err)
	}
	e.seed.shipped = func() ([]Starter, error) {
		return append(slices.Clone(starters), Starter{Key: "audit/dashboards/broken", Title: "Broken", Spec: []byte(`{"title":"Broken"}`)}), nil
	}
	err = e.seed.Seed(t.Context())
	if err == nil || !strings.Contains(err.Error(), `starter dashboard "Broken"`) {
		t.Fatalf("Seed = %v, want the broken starter named", err)
	}
	if n := len(e.strings(auditDashboards)); n != 4 {
		t.Fatalf("%d Audit dashboards, want the four good ones", n)
	}
}
