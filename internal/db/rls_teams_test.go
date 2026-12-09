package db_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

const foreignKeyViolation = "23503"

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func TestTeamsAndServiceAccountsOfTwoWorkspacesStayApart(t *testing.T) {
	t.Parallel()
	raw, d := oneConnection(t, "")
	w := seedTwoWorkspaces(t, raw, d)
	q := d.Queries()

	teamA, err := q.CreateTeam(w.a, dbsqlc.CreateTeamParams{Name: "Platform", CreatedByName: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	teamB, err := q.CreateTeam(w.b, dbsqlc.CreateTeamParams{Name: "platform", CreatedByName: "Bo"})
	if err != nil {
		t.Fatalf("workspace B cannot use a team name workspace A uses: %v", err)
	}
	if _, err := q.CreateTeam(w.b, dbsqlc.CreateTeamParams{Name: "PLATFORM", CreatedByName: "Bo"}); err == nil {
		t.Error("a team name repeated inside one workspace was created again")
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM teams WHERE id = $1`, teamA.ID); got != w.aID {
		t.Errorf("a team created in workspace A landed in %s", got)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM teams WHERE id = $1`, teamB.ID); got != w.bID {
		t.Errorf("a team created in workspace B landed in %s", got)
	}
	if teams, err := q.ListTeams(w.a, dbsqlc.ListTeamsParams{}); err != nil || len(teams) != 1 || teams[0].ID != teamA.ID {
		t.Errorf("workspace A lists %d teams, %v, want its own one", len(teams), err)
	}
	if _, err := q.GetTeam(w.a, teamB.ID); err == nil {
		t.Error("workspace A read workspace B's team")
	}
	if n, err := q.DeleteTeam(w.a, teamB.ID); err != nil || n != 0 {
		t.Errorf("workspace A deleted %d of workspace B's teams, %v", n, err)
	}

	if _, err := q.AddTeamMember(w.b, dbsqlc.AddTeamMemberParams{TeamID: teamB.ID, UserID: w.user}); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM team_members WHERE team_id = $1`, teamB.ID); got != w.bID {
		t.Errorf("a member added in workspace B landed in %s", got)
	}
	visitor := pgUUID(t, rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'vi', 'vi@example.com', 'Vi', 'editor', '{}') RETURNING id::text`))
	if _, err := q.AddTeamMember(w.a, dbsqlc.AddTeamMemberParams{TeamID: teamB.ID, UserID: visitor}); sqlState(err) != foreignKeyViolation {
		t.Errorf("workspace A adding a member to workspace B's team = %v, want a foreign key refusal", err)
	}
	if members, err := q.ListTeamMembers(w.a, []pgtype.UUID{teamA.ID, teamB.ID}); err != nil || len(members) != 0 {
		t.Errorf("workspace A lists %d members of the two teams, %v, want none", len(members), err)
	}
	if n, err := q.RemoveTeamMember(w.a, dbsqlc.RemoveTeamMemberParams{TeamID: teamB.ID, UserID: w.user}); err != nil || n != 0 {
		t.Errorf("workspace A removed %d of workspace B's members, %v", n, err)
	}

	accountA, err := q.UpsertProvisionedServiceAccount(w.a, dbsqlc.UpsertProvisionedServiceAccountParams{Name: "ci", Description: "a", Role: "editor"})
	if err != nil {
		t.Fatal(err)
	}
	accountB, err := q.UpsertProvisionedServiceAccount(w.b, dbsqlc.UpsertProvisionedServiceAccountParams{Name: "ci", Description: "b", Role: "viewer"})
	if err != nil {
		t.Fatalf("workspace B cannot provision a service account named as one in workspace A: %v", err)
	}
	if accountA.ID == accountB.ID {
		t.Error("one service account answers to both workspaces")
	}
	if again, err := q.UpsertProvisionedServiceAccount(w.b, dbsqlc.UpsertProvisionedServiceAccountParams{Name: "ci", Description: "b2", Role: "viewer"}); err != nil || again.ID != accountB.ID {
		t.Errorf("provisioning again in workspace B = %v, %v, want its own account updated", again.ID, err)
	}
	if got := rawScalar[string](t, raw, `SELECT description FROM service_accounts WHERE id = $1`, accountA.ID); got != "a" {
		t.Errorf("workspace A's account reads %q after workspace B provisioned the same name", got)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM service_accounts WHERE id = $1`, accountB.ID); got != w.bID {
		t.Errorf("an account provisioned in workspace B landed in %s", got)
	}
	if _, err := q.GetServiceAccount(w.a, accountB.ID); err == nil {
		t.Error("workspace A read workspace B's service account")
	}
	if n, err := q.DeleteServiceAccount(w.a, accountB.ID); err != nil || n != 0 {
		t.Errorf("workspace A deleted %d of workspace B's service accounts, %v", n, err)
	}

	hash := make([]byte, 32)
	key, err := q.CreateServiceAccountKey(w.b, dbsqlc.CreateServiceAccountKeyParams{ServiceAccountID: accountB.ID, Name: "k", DisplayPrefix: "so_", TokenHash: hash})
	if err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM service_account_keys WHERE id = $1`, key.ID); got != w.bID {
		t.Errorf("a key created in workspace B landed in %s", got)
	}
	if _, err := q.GetKeyPrincipal(w.a, hash); err == nil {
		t.Error("workspace A resolved workspace B's key")
	}
	if principal, err := q.GetKeyPrincipal(w.b, hash); err != nil || principal.ServiceAccountID != accountB.ID {
		t.Errorf("workspace B resolves its key to %v, %v", principal.ServiceAccountID, err)
	}
	other := make([]byte, 32)
	other[0] = 1
	if _, err := q.CreateServiceAccountKey(w.a, dbsqlc.CreateServiceAccountKeyParams{ServiceAccountID: accountB.ID, Name: "k", DisplayPrefix: "so_", TokenHash: other}); sqlState(err) != foreignKeyViolation {
		t.Errorf("workspace A creating a key for workspace B's account = %v, want a foreign key refusal", err)
	}
	if keys, err := q.ListServiceAccountKeys(w.a, dbsqlc.ListServiceAccountKeysParams{ServiceAccountID: accountB.ID}); err != nil || len(keys) != 0 {
		t.Errorf("workspace A lists %d keys of workspace B's account, %v", len(keys), err)
	}
}

func TestACompositeKeyRefusesAChildInAnotherWorkspaceThanItsParentOnTheOwnerPath(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	b := rawScalar[string](t, raw, `INSERT INTO workspaces (id, slug, name) VALUES (gen_random_uuid(), 'other', 'Other') RETURNING id::text`)
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'di', 'di@example.com', 'Di', 'editor', '{}') RETURNING id::text`)
	team := rawScalar[string](t, raw, `INSERT INTO teams (name, workspace_id) VALUES ('t', $1) RETURNING id::text`, b)
	account := rawScalar[string](t, raw, `INSERT INTO service_accounts (name, workspace_id) VALUES ('s', $1) RETURNING id::text`, b)
	if err := rawExec(raw, t, `INSERT INTO team_members (team_id, user_id, workspace_id) VALUES ($1, $2, $3)`, team, user, workspace.DefaultID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a member row in the default workspace for a team in another = %v, want a foreign key refusal", err)
	}
	if err := rawExec(raw, t, `INSERT INTO team_members (team_id, user_id, workspace_id) VALUES ($1, $2, $3)`, team, user, b); err != nil {
		t.Errorf("a member row in its team's workspace: %v", err)
	}
	if err := rawExec(raw, t, `INSERT INTO service_account_keys (service_account_id, name, display_prefix, token_hash, workspace_id) VALUES ($1, 'k', 'so_', decode(repeat('00', 32), 'hex'), $2)`, account, workspace.DefaultID); sqlState(err) != foreignKeyViolation {
		t.Errorf("a key row in the default workspace for an account in another = %v, want a foreign key refusal", err)
	}
	if err := rawExec(raw, t, `DELETE FROM teams WHERE id = $1`, team); err != nil {
		t.Fatal(err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM team_members WHERE user_id = $1`, user); n != 0 {
		t.Errorf("deleting a team left %d member rows", n)
	}
}

func rawExec(raw *dbtest.Database, t *testing.T, sql string, args ...any) error {
	t.Helper()
	_, err := raw.SQLDB(t).ExecContext(t.Context(), sql, args...)
	return err
}

func TestTeamsAndServiceAccountsOfAnOlderDatabaseLandInTheOneWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 19); err != nil {
		t.Fatal(err)
	}
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'ed', 'ed@example.com', 'Ed', 'editor', '{}') RETURNING id::text`)
	team := rawScalar[string](t, raw, `INSERT INTO teams (name, created_by_name) VALUES ('Core', 'Ed') RETURNING id::text`)
	raw.Exec(t, `INSERT INTO team_members (team_id, user_id) VALUES ($1, $2)`, team, user)
	account := rawScalar[string](t, raw, `INSERT INTO service_accounts (name, role) VALUES ('ci', 'editor') RETURNING id::text`)
	raw.Exec(t, `INSERT INTO service_account_keys (service_account_id, name, display_prefix, token_hash) VALUES ($1, 'k', 'so_', decode(repeat('00', 32), 'hex'))`, account)
	const files = `SELECT string_agg(relname || ':' || relfilenode, ',' ORDER BY relname) FROM pg_class WHERE relname IN ('teams', 'team_members', 'service_accounts', 'service_account_keys')`
	before := rawScalar[string](t, raw, files)

	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := rawScalar[string](t, raw, files); after != before {
		t.Errorf("the migration rewrote a table: %s, then %s", before, after)
	}
	for _, table := range []string{"teams", "team_members", "service_accounts", "service_account_keys"} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table+` WHERE workspace_id = $1`, workspace.DefaultID); n != 1 {
			t.Errorf("%s has %d rows in the one workspace, want 1", table, n)
		}
	}
	ctx := workspace.With(t.Context(), workspace.Default())
	q := d.Queries()
	if teams, err := q.ListTeams(ctx, dbsqlc.ListTeamsParams{}); err != nil || len(teams) != 1 {
		t.Errorf("the one workspace lists %d teams, %v, want 1", len(teams), err)
	}
	if members, err := q.ListTeamMembers(ctx, []pgtype.UUID{pgUUID(t, team)}); err != nil || len(members) != 1 {
		t.Errorf("the one workspace lists %d members, %v, want 1", len(members), err)
	}
	if keys, err := q.ListServiceAccountKeys(ctx, dbsqlc.ListServiceAccountKeysParams{ServiceAccountID: pgUUID(t, account)}); err != nil || len(keys) != 1 {
		t.Errorf("the one workspace lists %d keys, %v, want 1", len(keys), err)
	}
	other := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	if teams, err := q.ListTeams(other, dbsqlc.ListTeamsParams{}); err != nil || len(teams) != 0 {
		t.Errorf("another workspace lists %d teams, %v", len(teams), err)
	}
}
