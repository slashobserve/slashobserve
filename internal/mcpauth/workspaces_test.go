package mcpauth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/opaquetoken"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

type secondWorkspace struct {
	id     workspace.Workspace
	client string
	user   auth.Principal
	both   *Server
}

func (e *env) secondWorkspace() secondWorkspace {
	e.t.Helper()
	b := workspace.Workspace{ID: uuid.New()}
	e.d.Exec(e.t, `INSERT INTO workspaces (id, slug, name) VALUES ($1, $2, 'B')`, b.ID, "b-"+b.ID.String()[:8])
	user := e.person("Bea", auth.RoleEditor)
	e.d.Exec(e.t, `INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'editor')`, b.ID, user.ID)
	public, err := url.Parse(publicURL)
	if err != nil {
		e.t.Fatal(err)
	}
	both := New(Config{PublicURL: public, Served: workspace.NewServed(workspace.Default(), b)}, e.d.DB, e.srv.people)
	return secondWorkspace{id: b, client: e.register(clientName, callback), user: user, both: both}
}

func (s secondWorkspace) grant(e *env) (access, refresh, grantID string) {
	e.t.Helper()
	access, accessHash, err := opaquetoken.New(accessPrefix)
	if err != nil {
		e.t.Fatal(err)
	}
	refresh, refreshHash, err := opaquetoken.New(refreshPrefix)
	if err != nil {
		e.t.Fatal(err)
	}
	grantID = e.scalar(`INSERT INTO oauth_grants (workspace_id, client_id, user_id, resource, expires_at) VALUES ($1, $2, $3, $4, now() + interval '30 days') RETURNING id::text`, s.id.ID, s.client, s.user.ID, resourceURL)
	e.d.Exec(e.t, `INSERT INTO oauth_tokens (workspace_id, token_hash, grant_id, kind, expires_at) VALUES ($1, $2, $3, 'access', now() + interval '1 hour')`, s.id.ID, accessHash, grantID)
	e.d.Exec(e.t, `INSERT INTO oauth_tokens (workspace_id, token_hash, grant_id, kind, expires_at) VALUES ($1, $2, $3, 'refresh', now() + interval '30 days')`, s.id.ID, refreshHash, grantID)
	return access, refresh, grantID
}

func TestAnAccessTokenOfASecondWorkspaceOpensThatWorkspace(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.secondWorkspace()
	access, _, grantID := s.grant(e)

	got, ok, err := s.both.Authenticate(t.Context(), "Bearer "+access)
	if err != nil || !ok {
		t.Fatalf("a server serving both workspaces: %v, %v", ok, err)
	}
	if got.Workspace.ID != s.id.ID || got.GrantID != grantID {
		t.Errorf("the token opened workspace %s grant %s, want %s grant %s", got.Workspace.ID, got.GrantID, s.id.ID, grantID)
	}
	if _, ok, err := e.srv.Authenticate(t.Context(), "Bearer "+access); ok || err != nil {
		t.Errorf("a server that does not serve the workspace accepted its token: %v, %v", ok, err)
	}
	e.person("Ana", auth.RoleEditor)
	mine := e.connect("Ana")
	if got, ok, err := s.both.Authenticate(t.Context(), "Bearer "+mine.tokens.AccessToken); err != nil || !ok || got.Workspace != workspace.Default() {
		t.Errorf("a token of the first workspace on a server serving both = %v, %v, %v", got.Workspace.ID, ok, err)
	}
}

func TestACodeAndARefreshTokenOfASecondWorkspaceExchangeThere(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.secondWorkspace()
	code, codeHash, err := opaquetoken.New(codePrefix)
	if err != nil {
		t.Fatal(err)
	}
	e.d.Exec(t, `INSERT INTO oauth_codes (workspace_id, code_hash, client_id, user_id, redirect_uri, code_challenge, resource, expires_at) VALUES ($1, $2, $3, $4, $5, $6, $7, now() + interval '1 minute')`,
		s.id.ID, codeHash, s.client, s.user.ID, callback, challengeOf(verifier), resourceURL)

	if _, err := e.srv.exchangeCode(t.Context(), tokenForm{code: code, clientID: s.client, redirectURI: callback, verifier: verifier, resource: resourceURL}); !errors.Is(err, errInvalidGrant) {
		t.Errorf("a code of a workspace the server does not serve = %v, want invalid_grant", err)
	}
	resp, err := s.both.exchangeCode(t.Context(), tokenForm{code: code, clientID: s.client, redirectURI: callback, verifier: verifier, resource: resourceURL})
	if err != nil {
		t.Fatal(err)
	}
	if got := e.scalar(`SELECT workspace_id::text FROM oauth_grants WHERE user_id = $1`, s.user.ID); got != s.id.ID.String() {
		t.Errorf("the grant made from the code landed in workspace %s", got)
	}
	if got := e.scalar(`SELECT count(*)::text FROM oauth_tokens WHERE workspace_id = $1`, s.id.ID); got != "2" {
		t.Errorf("%s tokens in the second workspace after the exchange, want 2", got)
	}

	if _, err := e.srv.refresh(t.Context(), tokenForm{refreshToken: resp.RefreshToken, clientID: s.client}); !errors.Is(err, errInvalidGrant) {
		t.Errorf("a refresh token of a workspace the server does not serve = %v, want invalid_grant", err)
	}
	if _, err := s.both.refresh(t.Context(), tokenForm{refreshToken: resp.RefreshToken, clientID: s.client}); err != nil {
		t.Fatalf("refresh on a server serving both: %v", err)
	}
	if got := e.scalar(`SELECT count(*)::text FROM oauth_tokens WHERE workspace_id = $1`, s.id.ID); got != "4" {
		t.Errorf("%s tokens in the second workspace after the refresh, want 4", got)
	}
	if got := e.scalar(`SELECT count(*)::text FROM oauth_tokens WHERE workspace_id = $1`, workspace.DefaultID); got != "0" {
		t.Errorf("the first workspace holds %s of the second's tokens", got)
	}
}

func TestRevokingATokenOfASecondWorkspaceRevokesItsGrant(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.secondWorkspace()
	access, _, grantID := s.grant(e)
	revoke := func(srv *Server) {
		t.Helper()
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/oauth/revoke", nil)
		if err := srv.revokeToken(r, access, s.client); err != nil {
			t.Fatal(err)
		}
	}
	revoke(e.srv)
	if got := e.scalar(`SELECT coalesce(revoked_reason, 'live') FROM oauth_grants WHERE id = $1`, grantID); got != "live" {
		t.Errorf("a server that does not serve the workspace revoked its grant: %s", got)
	}
	revoke(s.both)
	if got := e.scalar(`SELECT coalesce(revoked_reason, 'live') FROM oauth_grants WHERE id = $1`, grantID); got != "client" {
		t.Errorf("the grant reads %s after its token was revoked", got)
	}
}

func TestPruneClientsKeepsAClientThatOnlyAnotherWorkspaceUses(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.secondWorkspace()
	s.grant(e)
	unused := e.register("Unused", callback)
	e.d.Exec(t, `UPDATE oauth_clients SET registered_at = now() - interval '2 days'`)

	if err := PruneJob(e.d.DB)(workspace.With(t.Context(), workspace.Default())); err != nil {
		t.Fatal(err)
	}
	if err := PruneClientsJob(e.d.DB)(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := e.scalar(`SELECT count(*)::text FROM oauth_clients WHERE id = $1`, s.client); got != "1" {
		t.Errorf("a client with a grant in another workspace was pruned")
	}
	if got := e.scalar(`SELECT count(*)::text FROM oauth_grants WHERE client_id = $1`, s.client); got != "1" {
		t.Errorf("pruning removed the grant of that client")
	}
	if got := e.scalar(`SELECT count(*)::text FROM oauth_clients WHERE id = $1`, unused); got != "0" {
		t.Errorf("a client no workspace uses survived the prune")
	}
}
