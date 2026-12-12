package db_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestMembershipsOfTwoWorkspacesStayApart(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	pool := db.ScopedPool(raw.DB)

	if _, err := pool.Exec(w.b, `INSERT INTO workspace_members (user_id, role) VALUES ($1, 'viewer')`, w.user); err != nil {
		t.Fatalf("the same person joins workspace B: %v", err)
	}
	for _, in := range []struct {
		name string
		ctx  string
		want string
	}{{"A", w.aID, "editor"}, {"B", w.bID, "viewer"}} {
		if got := rawScalar[string](t, raw, `SELECT role FROM workspace_members WHERE workspace_id = $1 AND user_id = $2`, in.ctx, w.user); got != in.want {
			t.Errorf("the role in workspace %s is %q, want %q", in.name, got, in.want)
		}
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM workspace_members`); n != 1 {
		t.Errorf("workspace A sees %d memberships, want its own 1", n)
	}
	if _, err := pool.Exec(w.a, `INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'admin')`, w.bID, w.user); sqlState(err) != "42501" {
		t.Errorf("workspace A writing a membership of B = %v, want the policy to refuse it", err)
	}
	if tag, err := pool.Exec(w.a, `UPDATE workspace_members SET role = 'admin' WHERE workspace_id = $1`, w.bID); err != nil || tag.RowsAffected() != 0 {
		t.Errorf("workspace A changed a membership of B: %v, %v", tag, err)
	}
	if tag, err := pool.Exec(w.a, `DELETE FROM workspace_members WHERE workspace_id = $1`, w.bID); err != nil || tag.RowsAffected() != 0 {
		t.Errorf("workspace A removed a membership of B: %v, %v", tag, err)
	}
}

func TestInvitesOfTwoWorkspacesStayApart(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()

	invite := func(ctx string, role string) error {
		in := w.a
		if ctx == w.bID {
			in = w.b
		}
		_, err := q.UpsertInvite(in, dbsqlc.UpsertInviteParams{Email: "new@example.com", Role: role, InvitedByKind: "user", InvitedByID: w.user, InvitedByName: "Ada"})
		return err
	}
	if err := invite(w.aID, "viewer"); err != nil {
		t.Fatal(err)
	}
	if err := invite(w.bID, "admin"); err != nil {
		t.Fatalf("the same email is invited to workspace B: %v", err)
	}
	for ws, want := range map[string]string{w.aID: "viewer", w.bID: "admin"} {
		if got := rawScalar[string](t, raw, `SELECT role FROM workspace_members WHERE state = 'invited' AND workspace_id = $1`, ws); got != want {
			t.Errorf("the invite of workspace %s grants %q, want %q", ws, got, want)
		}
	}
	if rows, err := q.ListInvites(w.a, dbsqlc.ListInvitesParams{RowLimit: 10}); err != nil || len(rows) != 1 {
		t.Errorf("workspace A lists %d invites, %v, want its own 1", len(rows), err)
	}
	if err := invite(w.aID, "editor"); err != nil {
		t.Fatal(err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM workspace_members WHERE state = 'invited' AND workspace_id = $1`, w.aID); n != 1 {
		t.Errorf("inviting an email twice left %d invites in workspace A, want 1", n)
	}
}

func TestTheMembershipMigrationKeepsEveryPersonsRole(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 45); err != nil {
		t.Fatal(err)
	}
	people := []struct {
		subject, role, source, group, manual string
		deactivated                          bool
	}{
		{"ada", "admin", "admin_emails", "", "", false},
		{"bo", "admin", "first_user", "", "", false},
		{"cy", "viewer", "group", "viewers", "editor", false},
		{"di", "commenter", "manual", "", "commenter", false},
		{"ed", "editor", "default", "", "", false},
		{"flo", "viewer", "manual", "", "viewer", true},
	}
	for _, p := range people {
		raw.Exec(t, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, role_source, role_group, manual_role, deactivated_at)
			VALUES ('test', $1, $1 || '@example.com', $1, $2, $3, nullif($4, ''), nullif($5, ''), CASE WHEN $6::boolean THEN now() END)`,
			p.subject, p.role, p.source, p.group, p.manual, p.deactivated)
	}
	raw.Exec(t, `INSERT INTO user_invites (email, role, created_by_kind, created_by_id, created_by_name)
		SELECT 'later@example.com', 'viewer', 'user', id, 'Ada' FROM users WHERE oidc_subject = 'ada'`)

	if err := migrateBeforeTheDrop(t, raw, d); err != nil {
		t.Fatal(err)
	}
	for _, p := range people {
		got := rawScalar[string](t, raw, `SELECT m.role || '/' || m.role_source || '/' || coalesce(m.role_group, '') || '/' || coalesce(m.manual_role, '')
			FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE u.oidc_subject = $1 AND m.workspace_id = $2`, p.subject, workspace.DefaultID)
		if want := p.role + "/" + p.source + "/" + p.group + "/" + p.manual; got != want {
			t.Errorf("%s has %q in the first workspace after the upgrade, want %q", p.subject, got, want)
		}
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM folders f JOIN users u ON u.id = f.owner_id WHERE u.oidc_subject = $1 AND f.workspace_id = $2`, p.subject, workspace.DefaultID); n != 1 {
			t.Errorf("%s has %d personal folders in the first workspace, want 1", p.subject, n)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM user_invites WHERE workspace_id = $1`, workspace.DefaultID); n != 1 {
		t.Errorf("%d invites are in the first workspace after the upgrade, want the 1 pending", n)
	}

	raw.Exec(t, `UPDATE workspace_members SET role = 'viewer', role_source = 'manual', manual_role = 'viewer' WHERE user_id = (SELECT id FROM users WHERE oidc_subject = 'ed')`)
	if err := db.MigrateDownTo(t.Context(), d, 45); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT role || '/' || role_source FROM users WHERE oidc_subject = 'ed'`); got != "viewer/manual" {
		t.Errorf("a role set after the upgrade reads %q on users after the way back, want viewer/manual", got)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_class WHERE relname = 'workspace_members'`); n != 0 {
		t.Error("workspace_members survives the way back")
	}
	for _, problem := range withoutSharedAfter(isolationProblemsExcept(t, raw, []string{"user_invites"}), 45) {
		t.Errorf("after the way back: %s", problem)
	}
}
