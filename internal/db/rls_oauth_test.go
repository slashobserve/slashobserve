package db_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func oauthHash(seed byte) []byte {
	out := make([]byte, 32)
	for i := range out {
		out[i] = seed
	}
	return out
}

func inAnHour() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: time.Now().Add(time.Hour), Valid: true}
}

func grantIn(ctx context.Context, q *dbsqlc.Queries, client string, user pgtype.UUID) (dbsqlc.CreateOAuthGrantRow, error) {
	return q.CreateOAuthGrant(ctx, dbsqlc.CreateOAuthGrantParams{ClientID: client, UserID: user, Resource: "https://so.example/mcp", ExpiresAt: inAnHour()})
}

func TestOAuthOfTwoWorkspacesStaysApart(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	scoped := db.ScopedPool(w.d)
	client := rawScalar[string](t, raw, `INSERT INTO oauth_clients (name, redirect_uris) VALUES ('Cursor', ARRAY['https://a.example/cb']) RETURNING id`)

	grantA, err := grantIn(w.a, q, client, w.user)
	if err != nil {
		t.Fatal(err)
	}
	grantB, err := grantIn(w.b, q, client, w.user)
	if err != nil {
		t.Fatalf("the same client and person hold a live grant in each workspace: %v", err)
	}
	if _, err := grantIn(w.a, q, client, w.user); sqlState(err) != "23505" {
		t.Errorf("a second live grant for the same client and person in one workspace = %v, want a unique violation", err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM oauth_grants WHERE id = $1`, grantB.ID); got != w.bID {
		t.Errorf("a grant made in workspace B landed in %s", got)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM oauth_grants`); n != 1 {
		t.Errorf("workspace A sees %d grants, want its own 1", n)
	}
	if tag, err := scoped.Exec(w.a, `UPDATE oauth_grants SET mode = 'propose' WHERE id = $1`, grantB.ID); err != nil || tag.RowsAffected() != 0 {
		t.Errorf("workspace A updated workspace B's grant: %v, %v", tag, err)
	}
	if tag, err := scoped.Exec(w.a, `DELETE FROM oauth_grants WHERE id = $1`, grantB.ID); err != nil || tag.RowsAffected() != 0 {
		t.Errorf("workspace A deleted workspace B's grant: %v, %v", tag, err)
	}

	if err := q.CreateOAuthToken(w.b, dbsqlc.CreateOAuthTokenParams{TokenHash: oauthHash(1), GrantID: grantB.ID, Kind: "access", ExpiresAt: inAnHour()}); err != nil {
		t.Fatal(err)
	}
	if got := rawScalar[string](t, raw, `SELECT workspace_id::text FROM oauth_tokens WHERE token_hash = $1`, oauthHash(1)); got != w.bID {
		t.Errorf("a token made in workspace B landed in %s", got)
	}
	if n := w.countIn(w.a, t, `SELECT count(*) FROM oauth_tokens`); n != 0 {
		t.Errorf("workspace A sees %d tokens of workspace B", n)
	}
	if _, err := q.GetOAuthAccess(w.a, oauthHash(1)); err == nil {
		t.Error("workspace A resolves workspace B's access token")
	}
	if _, err := q.GetOAuthAccess(w.b, oauthHash(1)); err != nil {
		t.Errorf("workspace B resolves its own access token: %v", err)
	}

	refused := func(what string, err error) {
		t.Helper()
		if sqlState(err) != foreignKeyViolation {
			t.Errorf("%s = %v, want a foreign key refusal", what, err)
		}
	}
	refused("a token of workspace A on workspace B's grant", q.CreateOAuthToken(w.a, dbsqlc.CreateOAuthTokenParams{TokenHash: oauthHash(2), GrantID: grantB.ID, Kind: "access", ExpiresAt: inAnHour()}))
	if err := q.CreateOAuthToken(w.a, dbsqlc.CreateOAuthTokenParams{TokenHash: oauthHash(3), GrantID: grantA.ID, Kind: "access", ExpiresAt: inAnHour()}); err != nil {
		t.Errorf("a token of workspace A on its own grant: %v", err)
	}

	codeHash := oauthHash(20)
	if err := q.CreateOAuthCode(w.a, dbsqlc.CreateOAuthCodeParams{CodeHash: codeHash, ClientID: client, UserID: w.user, RedirectUri: "https://a.example/cb", CodeChallenge: "c", Resource: "r", ExpiresAt: inAnHour()}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.GetOAuthCode(w.b, codeHash); err == nil {
		t.Error("workspace B reads workspace A's code")
	}
	_, err = scoped.Exec(w.a, `UPDATE oauth_codes SET used_at = now(), grant_id = $1 WHERE code_hash = $2`, grantB.ID, codeHash)
	refused("a code of workspace A used for workspace B's grant", err)
	if _, err := scoped.Exec(w.a, `UPDATE oauth_codes SET used_at = now(), grant_id = $1 WHERE code_hash = $2`, grantA.ID, codeHash); err != nil {
		t.Errorf("a code of workspace A used for its own grant: %v", err)
	}

	opsB := folderIn(w.b, t, q, "Ops")
	threadB, err := threadOnDashboard(w.b, q, dashboardIn(w.b, t, q, opsB.ID, w.user, "Board").ID)
	if err != nil {
		t.Fatal(err)
	}
	messageB, err := messageIn(w.b, q, threadB.ID, w.user, nil)
	if err != nil {
		t.Fatal(err)
	}
	mention := func(ctx context.Context, grant pgtype.UUID) error {
		return q.InsertMention(ctx, dbsqlc.InsertMentionParams{MessageID: messageB.ID, AgentGrantID: grant, Name: "agent"})
	}
	refused("a mention of workspace B naming workspace A's grant", mention(w.b, grantA.ID))
	if err := mention(w.b, grantB.ID); err != nil {
		t.Errorf("a mention of workspace B naming its own grant: %v", err)
	}

	if tag, err := scoped.Exec(w.b, `DELETE FROM oauth_grants WHERE id = $1`, grantB.ID); err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("workspace B deleted %v of its grants, %v", tag, err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM oauth_tokens WHERE workspace_id = $1`, w.bID); n != 0 {
		t.Errorf("deleting the grant left %d of its tokens", n)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM thread_mentions WHERE agent_grant_id = $1`, grantB.ID); n != 0 {
		t.Errorf("deleting the grant left %d of its mentions", n)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM oauth_grants WHERE id = $1`, grantA.ID); n != 1 {
		t.Errorf("workspace B deleting its grant removed workspace A's: %d left", n)
	}
	if !enforced(t, w.d) {
		t.Error("row security reads as not enforced")
	}
}

func TestOAuthClientsAreSharedByEveryWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	made, err := q.CreateOAuthClient(w.a, dbsqlc.CreateOAuthClientParams{Name: pgtype.Text{String: "Cursor", Valid: true}, RedirectUris: []string{"https://a.example/cb"}, MaxUnused: 10})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := q.GetOAuthClient(w.b, made.ID); err != nil || got.ID != made.ID {
		t.Errorf("workspace B reads a client registered from workspace A as %v, %v", got.ID, err)
	}
	if _, err := grantIn(w.b, q, made.ID, w.user); err != nil {
		t.Errorf("workspace B grants to a client registered from workspace A: %v", err)
	}
}

func TestAPendingOAuthRequestIsReadFromEveryWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	client := rawScalar[string](t, raw, `INSERT INTO oauth_clients (name, redirect_uris) VALUES ('Cursor', ARRAY['https://a.example/cb']) RETURNING id`)
	request, err := q.CreateOAuthRequest(w.b, dbsqlc.CreateOAuthRequestParams{
		ClientID: client, RedirectUri: "https://a.example/cb", CodeChallenge: strings.Repeat("a", 43), Resource: "r", ExpiresAt: inAnHour(), BrowserHash: oauthHash(4), MaxOutstanding: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := q.GetOAuthRequest(w.a, request); err != nil || got.Resource != "r" {
		t.Errorf("workspace A reads a request made from workspace B as %q, %v", got.Resource, err)
	}
}

func TestPendingOAuthRequestsLeaveTheirWorkspaceAndComeBackToTheDefault(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 51); err != nil {
		t.Fatal(err)
	}
	client := rawScalar[string](t, raw, `INSERT INTO oauth_clients (name, redirect_uris) VALUES ('Cursor', ARRAY['https://a.example/cb']) RETURNING id`)
	raw.Exec(t, `INSERT INTO oauth_requests (workspace_id, client_id, redirect_uri, code_challenge, resource, expires_at, browser_hash) VALUES ($1, $2, 'https://a.example/cb', $3, 'r', now() + interval '1 minute', $4)`, workspace.DefaultID, client, strings.Repeat("a", 43), oauthHash(4))

	if err := db.MigrateTo(t.Context(), d, 52); err != nil {
		t.Fatal(err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM oauth_requests`); n != 1 {
		t.Errorf("%d pending requests after the migration, want 1", n)
	}
	if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef('oauth_requests_expires_idx'::regclass)`); !strings.HasSuffix(got, "(expires_at)") {
		t.Errorf("oauth_requests_expires_idx is %s", got)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_class WHERE relname = 'oauth_requests' AND relrowsecurity`); n != 0 {
		t.Error("oauth_requests keeps row security")
	}

	if err := db.MigrateDownTo(t.Context(), d, 51); err != nil {
		t.Fatal(err)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM oauth_requests WHERE workspace_id = $1`, workspace.DefaultID); n != 1 {
		t.Errorf("%d pending requests in the default workspace after the way back, want 1", n)
	}
	if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef('oauth_requests_expires_idx'::regclass)`); !strings.Contains(got, "(workspace_id, expires_at)") {
		t.Errorf("oauth_requests_expires_idx after the way back is %s", got)
	}
	if err := d.EnsureAppRole(t.Context()); err != nil {
		t.Fatal(err)
	}
	if !enforced(t, d) {
		t.Error("row security reads as not enforced after the way back")
	}
}

func TestOAuthOfAnOlderDatabaseLandsInTheOneWorkspace(t *testing.T) {
	t.Parallel()
	raw := dbtest.NewUnmigrated(t)
	d := open(t, db.Config{URL: raw.URL()})
	if err := db.MigrateTo(t.Context(), d, 44); err != nil {
		t.Fatal(err)
	}
	user := rawScalar[string](t, raw, `INSERT INTO users (oidc_issuer, oidc_subject, email, name, role, groups)
		VALUES ('test', 'ed', 'ed@example.com', 'Ed', 'editor', '{}') RETURNING id::text`)
	client := rawScalar[string](t, raw, `INSERT INTO oauth_clients (name, redirect_uris) VALUES ('Cursor', ARRAY['https://a.example/cb']) RETURNING id`)
	grant := rawScalar[string](t, raw, `INSERT INTO oauth_grants (client_id, user_id, resource, expires_at) VALUES ($1, $2, 'r', now() + interval '1 day') RETURNING id::text`, client, user)
	raw.Exec(t, `INSERT INTO oauth_tokens (token_hash, grant_id, kind, expires_at) VALUES ($1, $2, 'access', now() + interval '1 hour')`, oauthHash(1), grant)
	raw.Exec(t, `INSERT INTO oauth_tokens (token_hash, grant_id, kind, expires_at) VALUES ($1, $2, 'refresh', now() + interval '1 day')`, oauthHash(2), grant)
	raw.Exec(t, `INSERT INTO oauth_codes (code_hash, client_id, user_id, redirect_uri, code_challenge, resource, expires_at) VALUES ($1, $2, $3, 'https://a.example/cb', 'c', 'r', now() + interval '1 minute')`, oauthHash(3), client, user)
	raw.Exec(t, `INSERT INTO oauth_requests (client_id, redirect_uri, code_challenge, resource, expires_at, browser_hash) VALUES ($1, 'https://a.example/cb', $2, 'r', now() + interval '1 minute', $3)`, client, strings.Repeat("a", 43), oauthHash(4))
	general := rawScalar[string](t, raw, `SELECT id::text FROM folders WHERE general`)
	dash := rawScalar[string](t, raw, `INSERT INTO dashboards (workspace_id, title, folder_id, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
		VALUES ($1, 'Board', $2, 1, 'user', $3, 'Ed', 'direct') RETURNING id::text`, workspace.DefaultID, general, user)
	raw.Exec(t, `INSERT INTO dashboard_versions (workspace_id, dashboard_id, version, spec, summary, author_kind, author_id, author_name) VALUES ($1, $2, 1, '{}', 's', 'user', $3, 'Ed')`, workspace.DefaultID, dash, user)
	thread := rawScalar[string](t, raw, `INSERT INTO threads (workspace_id, dashboard_id, dashboard_version) VALUES ($1, $2, 1) RETURNING id::text`, workspace.DefaultID, dash)
	message := rawScalar[string](t, raw, `INSERT INTO thread_messages (workspace_id, thread_id, body, author_kind, author_id, author_name) VALUES ($1, $2, 'hi', 'user', $3, 'Ed') RETURNING id::text`, workspace.DefaultID, thread, user)
	raw.Exec(t, `INSERT INTO thread_mentions (workspace_id, message_id, agent_grant_id, name) VALUES ($1, $2, $3, 'agent')`, workspace.DefaultID, message, grant)

	tables := []string{"oauth_requests", "oauth_codes", "oauth_grants", "oauth_tokens"}
	quoted := "'" + strings.Join(tables, "', '") + "'"
	files := `SELECT string_agg(relname || ':' || relfilenode, ',' ORDER BY relname) FROM pg_class WHERE relname IN (` + quoted + `)`
	before := rawScalar[string](t, raw, files)

	if _, err := d.Migrate(t.Context()); err != nil {
		t.Fatal(err)
	}
	if after := rawScalar[string](t, raw, files); after != before {
		t.Errorf("the migration rewrote a table: %s, then %s", before, after)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM oauth_requests`); n != 1 {
		t.Errorf("%d pending requests after the upgrade, want 1", n)
	}
	for table, want := range map[string]int{"oauth_codes": 1, "oauth_grants": 1, "oauth_tokens": 2} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table+` WHERE workspace_id = $1`, workspace.DefaultID); n != want {
			t.Errorf("%s has %d rows in the one workspace, want %d", table, n, want)
		}
	}
	for _, check := range []struct{ index, want string }{
		{"oauth_grants_live_idx", "(workspace_id, client_id, user_id) WHERE (revoked_at IS NULL)"},
		{"oauth_grants_created_idx", "(workspace_id, created_at DESC, id DESC)"},
		{"oauth_codes_expires_idx", "(workspace_id, expires_at)"},
		{"oauth_requests_expires_idx", "(expires_at)"},
		{"oauth_tokens_expires_idx", "(workspace_id, expires_at)"},
		{"oauth_grants_user_idx", "(user_id, created_at DESC, id DESC)"},
		{"oauth_tokens_grant_idx", "(grant_id)"},
	} {
		if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef($1::regclass)`, check.index); !strings.Contains(got, check.want) {
			t.Errorf("%s is %s, want %s", check.index, got, check.want)
		}
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_constraint WHERE conname IN ('oauth_codes_grant_id_fkey', 'oauth_tokens_grant_id_fkey', 'thread_mentions_agent_grant_id_fkey') AND pg_get_constraintdef(oid) LIKE 'FOREIGN KEY (workspace_id, %'`); n != 3 {
		t.Errorf("%d of the three grant keys are composite", n)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_index WHERE NOT indisvalid AND indrelid::regclass::text = ANY($1)`, tables); n != 0 {
		t.Errorf("%d invalid indexes after the migration", n)
	}
	ctx := workspace.With(t.Context(), workspace.Default())
	q := d.Queries()
	if _, err := q.GetOAuthAccess(ctx, oauthHash(1)); err != nil {
		t.Errorf("the one workspace resolves the access token seeded before the upgrade: %v", err)
	}
	other := workspace.With(t.Context(), workspace.Workspace{ID: uuid.New()})
	if _, err := q.GetOAuthAccess(other, oauthHash(1)); err == nil {
		t.Error("another workspace resolves the access token")
	}
	if !enforced(t, d) {
		t.Error("row security reads as not enforced after the upgrade")
	}
}

func TestTakingTheOAuthMigrationBackLeavesOnlyTheDefaultWorkspacesRows(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	w := seedTwoWorkspaces(t, raw, raw.DB)
	q := raw.Queries()
	client := rawScalar[string](t, raw, `INSERT INTO oauth_clients (name, redirect_uris) VALUES ('Cursor', ARRAY['https://a.example/cb']) RETURNING id`)
	grantA, err := grantIn(w.a, q, client, w.user)
	if err != nil {
		t.Fatal(err)
	}
	grantB, err := grantIn(w.b, q, client, w.user)
	if err != nil {
		t.Fatal(err)
	}
	for i, in := range []struct {
		ctx   context.Context
		grant pgtype.UUID
	}{{w.a, grantA.ID}, {w.b, grantB.ID}} {
		if err := q.CreateOAuthToken(in.ctx, dbsqlc.CreateOAuthTokenParams{TokenHash: oauthHash(byte(i + 1)), GrantID: in.grant, Kind: "access", ExpiresAt: inAnHour()}); err != nil {
			t.Fatal(err)
		}
	}

	if err := db.MigrateDownTo(t.Context(), raw.DB, 44); err != nil {
		t.Fatal(err)
	}
	for table, want := range map[string]int{"oauth_grants": 1, "oauth_tokens": 1} {
		if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM `+table); n != want {
			t.Errorf("%d rows in %s after the way back, want %d", n, table, want)
		}
	}
	if got := rawScalar[string](t, raw, `SELECT pg_get_indexdef('oauth_grants_live_idx'::regclass)`); !strings.Contains(got, "(client_id, user_id)") || strings.Contains(got, "workspace_id") {
		t.Errorf("oauth_grants_live_idx after the way back is %s", got)
	}
	if n := rawScalar[int](t, raw, `SELECT count(*)::int FROM pg_constraint WHERE conname IN ('oauth_codes_grant_id_fkey', 'oauth_tokens_grant_id_fkey', 'thread_mentions_agent_grant_id_fkey') AND pg_get_constraintdef(oid) LIKE 'FOREIGN KEY (workspace_id, %'`); n != 0 {
		t.Errorf("%d grant keys are still composite after the way back", n)
	}
	for _, problem := range isolationProblemsExcept(t, raw, []string{"oauth_codes", "oauth_grants", "oauth_requests", "oauth_tokens", "user_invites"}) {
		t.Errorf("after the way back: %s", problem)
	}
}
