package db_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestSavedAgentsOfAnOlderDatabaseKeepAMonthlyBudgetTheirRunCapFits(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 32); err != nil {
		t.Fatal(err)
	}
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'ed', 'ed@example.com', 'Ed', 'editor', '{}') RETURNING id::text`)
	for name, cap := range map[string]float64{"small": 2, "large": 120} {
		raw.Exec(t, `INSERT INTO agents (workspace_id, name, owner_kind, owner_id, instructions, cost_cap_usd, state)
			VALUES ($1, $2, 'user', $3, 'x', $4, 'active')`, workspace.DefaultID, name, user, cap)
	}

	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]float64{"small": 50, "large": 120} {
		if got := rawScalar[float64](t, raw, `SELECT monthly_cap_usd FROM agents WHERE name = $1`, name); got != want {
			t.Errorf("%s has a monthly budget of %v, want %v", name, got, want)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM agents WHERE cost_cap_usd > monthly_cap_usd`); n != 0 {
		t.Errorf("%d agents have a run cap above their monthly budget", n)
	}
}
