package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/audit"
	"github.com/slashobserve/slashobserve/internal/clientgone"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/loginstates"
	"github.com/slashobserve/slashobserve/internal/opaquetoken"
	"github.com/slashobserve/slashobserve/internal/pkce"
)

const (
	cliTokenPrefix               = "sop_"
	cliCodePrefix                = "sol_"
	cliBrowserPrefix             = "soi_"
	cliBrowserCookieBase         = "so_cli_login"
	cliCallbackPath              = "/callback"
	cliRequestTTL                = 10 * time.Minute
	cliCodeTTL                   = time.Minute
	maxPendingCLILogins          = 5
	maxLiveCLISessions           = 20
	cliTokensPerAddressPerMinute = 30
	maxCLILabelRunes             = 64
	maxCLIStateBytes             = 256
)

const (
	sessionBrowser = "browser"
	sessionCLI     = "cli"
)

const CodePersonTokenScope = "person_token_scope"

const (
	actionCLIAuthorize  audit.Action = "auth.cli_authorize"
	actionCLIApprove    audit.Action = "auth.cli_approve"
	actionCLILogin      audit.Action = "auth.cli_login"
	actionCLILogout     audit.Action = "auth.cli_logout"
	actionScopeRejected audit.Action = "auth.scope_rejected"
)

const (
	personTokenScopeMessage = "a person token from observe login --browser reaches only install Admin routes; use a service-account key for everything else"
	otherCLIBrowserMessage  = "This sign-in was started in another browser. Allow only a sign-in you started yourself: run observe login --browser again."
)

var errNoActivePerson = errors.New("the person is deactivated or gone")

func cliToken(header string) (string, bool) {
	token, ok := bearerToken(header)
	return token, ok && opaquetoken.Shaped(token, cliTokenPrefix)
}

func personTokenReaches(floor Role) bool {
	return floor == RoleSignedIn || floor == RoleInstallAdmin
}

func refuseOutsideScope(c *gin.Context) {
	audit.Conclude(c.Request.Context(), audit.Result{Action: actionScopeRejected, Outcome: audit.OutcomeDenied, Reason: CodePersonTokenScope})
	abortError(c, http.StatusForbidden, CodePersonTokenScope, personTokenScopeMessage)
}

func (s *Service) cliPrincipal(ctx context.Context, token string) (Principal, func(), bool, error) {
	if !s.signInOn() {
		return Principal{}, nil, false, nil
	}
	row, err := s.queries.GetSessionUser(ctx, dbsqlc.GetSessionUserParams{TokenHash: opaquetoken.Hash(token), Kind: sessionCLI})
	if errors.Is(err, pgx.ErrNoRows) {
		return Principal{}, nil, false, nil
	}
	if err != nil {
		return Principal{}, nil, false, err
	}
	p := s.sessionPrincipalOf(ctx, row, audit.AuthCLISession)
	p.CLISession = row.SessionID.String()
	return p, func() { s.touchSeen(ctx, row) }, true, nil
}

func loopbackCallback(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || !bareCallback(u) {
		return "", false
	}
	host := u.Hostname()
	if host != "127.0.0.1" && host != "::1" {
		return "", false
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 || strconv.Itoa(port) != u.Port() {
		return "", false
	}
	if u.String() != raw {
		return "", false
	}
	return raw, true
}

func bareCallback(u *url.URL) bool {
	return u.Scheme == "http" && u.User == nil && u.Opaque == "" && u.Path == cliCallbackPath && u.RawPath == "" &&
		u.RawQuery == "" && u.Fragment == "" && !u.ForceQuery
}

func singleQuery(q url.Values, name string) (string, bool) {
	values := q[name]
	if len(values) != 1 {
		return "", false
	}
	return values[0], true
}

type cliLogin struct {
	redirect  string
	state     string
	challenge string
	label     pgtype.Text
}

func cliLoginOf(q url.Values) (cliLogin, string) {
	var in cliLogin
	state, ok := singleQuery(q, "state")
	if !ok || state == "" || len(state) > maxCLIStateBytes || hasControlChars(state) {
		return in, "state must be given once and be 1 to 256 bytes"
	}
	in.state = state
	challenge, okChallenge := singleQuery(q, "code_challenge")
	method, okMethod := singleQuery(q, "code_challenge_method")
	if !okChallenge || !okMethod || method != "S256" || !pkce.ValidChallenge(challenge) {
		return in, "a PKCE code_challenge with code_challenge_method S256 is required"
	}
	in.challenge = challenge
	if len(q["label"]) > 1 {
		return in, "label may be given once"
	}
	in.label = cliLabel(q.Get("label"))
	return in, ""
}

func cliLabel(raw string) pgtype.Text {
	label := strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, raw))
	label = truncateRunes(label, maxCLILabelRunes)
	return pgtype.Text{String: label, Valid: label != ""}
}

func answerLoopback(redirect string, values url.Values) string {
	return redirect + "?" + values.Encode()
}

func (s *Service) cliBrowser(r *http.Request) string {
	cookie, err := r.Cookie(s.cliBrowserCookie)
	if err != nil || !opaquetoken.Shaped(cookie.Value, cliBrowserPrefix) {
		return ""
	}
	return cookie.Value
}

func (s *Service) cliAuthorize(c *gin.Context) {
	ctx := c.Request.Context()
	if c.GetHeader("Authorization") != "" {
		audit.Conclude(ctx, audit.Result{Action: actionCLIAuthorize, Outcome: audit.OutcomeDenied, Reason: "unauthenticated"})
		abortError(c, http.StatusUnauthorized, "unauthenticated", "a CLI sign-in starts in a signed-in browser, never with a token")
		return
	}
	q := c.Request.URL.Query()
	raw, _ := singleQuery(q, "redirect_uri")
	redirect, ok := loopbackCallback(raw)
	if !ok {
		audit.Conclude(ctx, audit.Result{Action: actionCLIAuthorize, Outcome: audit.OutcomeDenied, Reason: "invalid_redirect"})
		c.String(http.StatusBadRequest, "This sign-in link is not valid: redirect_uri must be http://127.0.0.1:<port>/callback or http://[::1]:<port>/callback. Run observe login --browser again.")
		return
	}
	in, problem := cliLoginOf(q)
	in.redirect = redirect
	if problem != "" {
		s.refuseCLIAuthorize(c, in, "invalid_request", problem)
		return
	}
	if !s.loginLimit.Allow(ctx, loginAddress(c)) {
		s.refuseCLIAuthorize(c, in, "too_many_sign_ins", "too many sign-ins from this address; wait a minute")
		return
	}
	row, signedIn, err := s.sessionRow(c.Request)
	if err != nil {
		s.failCLIAuthorize(c, in, err)
		return
	}
	if !signedIn {
		c.Redirect(http.StatusFound, "/api/v1/auth/login?return_to="+url.QueryEscape(c.Request.URL.RequestURI()))
		return
	}
	s.sessionPrincipalOf(ctx, row, audit.AuthSession)
	browser := s.cliBrowser(c.Request)
	if browser == "" {
		browser, _, err = opaquetoken.New(cliBrowserPrefix)
		if err != nil {
			s.failCLIAuthorize(c, in, err)
			return
		}
	}
	var id pgtype.UUID
	err = s.inTx(ctx, func(q *dbsqlc.Queries) error {
		if _, err := q.LockActiveUser(ctx, row.ID); err != nil {
			return err
		}
		browserHash := opaquetoken.Hash(browser)
		draft := loginstates.Draft{Kind: loginstates.KindCLI, UserID: row.ID, RedirectURI: in.redirect, CodeChallenge: in.challenge, BrowserHash: browserHash, State: in.state}
		if err := draft.Check(); err != nil {
			return err
		}
		var err error
		id, err = q.CreateCLILoginRequest(ctx, dbsqlc.CreateCLILoginRequestParams{
			UserID:        row.ID,
			RedirectUri:   in.redirect,
			State:         in.state,
			CodeChallenge: in.challenge,
			Label:         in.label,
			BrowserHash:   browserHash,
			TtlSeconds:    cliRequestTTL.Seconds(),
			MaxPending:    maxPendingCLILogins,
		})
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Action: actionCLIAuthorize, Target: cliRequestTarget(id, in.label.String)})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		s.refuseCLIAuthorize(c, in, "too_many_pending", "you have 5 CLI sign-ins waiting; finish one or wait 10 minutes")
		return
	}
	if err != nil {
		s.failCLIAuthorize(c, in, err)
		return
	}
	http.SetCookie(c.Writer, BrowserCookie(s.cliBrowserCookie, browser, int(cliRequestTTL.Seconds()), s.secureCookies))
	c.Redirect(http.StatusFound, "/cli-login/"+id.String())
}

func cliRequestTarget(id pgtype.UUID, label string) audit.Target {
	return audit.Target{Kind: "cli_login_request", ID: id.String(), Name: label}
}

func (s *Service) refuseCLIAuthorize(c *gin.Context, in cliLogin, code, description string) {
	audit.Conclude(c.Request.Context(), audit.Result{Action: actionCLIAuthorize, Outcome: audit.OutcomeDenied, Reason: code})
	s.answerCLIError(c, in, code, description)
}

func (s *Service) failCLIAuthorize(c *gin.Context, in cliLogin, err error) {
	audit.Conclude(c.Request.Context(), audit.Result{Action: actionCLIAuthorize, Outcome: audit.OutcomeFailed, Reason: "server_error"})
	if !clientgone.Is(c.Request.Context(), err) {
		s.logger.ErrorContext(c.Request.Context(), "start a cli sign-in", logattrs.Failure("cli_login_failed", err)...)
	}
	s.answerCLIError(c, in, "server_error", "internal error")
}

func (s *Service) answerCLIError(c *gin.Context, in cliLogin, code, description string) {
	values := url.Values{"error": {code}, "error_description": {description}}
	if in.state != "" {
		values.Set("state", in.state)
	}
	c.Redirect(http.StatusFound, answerLoopback(in.redirect, values))
}

func (s *Service) requireBrowser(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if c.GetHeader("Authorization") != "" {
		abortError(c, http.StatusUnauthorized, "unauthenticated", "a CLI sign-in is answered in a signed-in browser, never with a token")
		return
	}
	s.requireSession(c)
}

type cliRequestJSON struct {
	ID           string        `json:"id"`
	Label        *string       `json:"label"`
	RedirectHost string        `json:"redirect_host"`
	Person       cliPersonJSON `json:"person"`
	ExpiresAt    string        `json:"expires_at"`
}

type cliPersonJSON struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

func (s *Service) boundCLIRequest(c *gin.Context) (dbsqlc.GetCLILoginRequestRow, []byte, bool) {
	ctx := c.Request.Context()
	id, err := db.ParseUUID(c.Param("id"))
	if err != nil {
		abortError(c, http.StatusNotFound, "not_found", "sign-in request not found")
		return dbsqlc.GetCLILoginRequestRow{}, nil, false
	}
	row, err := s.queries.GetCLILoginRequest(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && row.UserID != callerID(c) {
		abortError(c, http.StatusNotFound, "not_found", "sign-in request not found")
		return dbsqlc.GetCLILoginRequestRow{}, nil, false
	}
	if err != nil {
		s.abortCLIInternal(c, "read a cli sign-in", err)
		return dbsqlc.GetCLILoginRequestRow{}, nil, false
	}
	browser := s.cliBrowser(c.Request)
	if browser == "" || subtle.ConstantTimeCompare(row.BrowserHash, opaquetoken.Hash(browser)) != 1 {
		abortError(c, http.StatusForbidden, "browser_mismatch", otherCLIBrowserMessage)
		return dbsqlc.GetCLILoginRequestRow{}, nil, false
	}
	return row, opaquetoken.Hash(browser), true
}

func (s *Service) cliRequest(c *gin.Context) {
	row, _, ok := s.boundCLIRequest(c)
	if !ok {
		return
	}
	p, _ := FromContext(c.Request.Context())
	host := ""
	if u, err := url.Parse(row.RedirectUri); err == nil {
		host = u.Host
	}
	var label *string
	if row.Label != "" {
		label = &row.Label
	}
	c.JSON(http.StatusOK, cliRequestJSON{
		ID:           row.ID.String(),
		Label:        label,
		RedirectHost: host,
		Person:       cliPersonJSON{Name: p.Name, Email: p.Email},
		ExpiresAt:    formatTime(row.ExpiresAt.Time),
	})
}

func (s *Service) approveCLILogin(c *gin.Context) {
	ctx := c.Request.Context()
	row, browser, ok := s.boundCLIRequest(c)
	if !ok {
		return
	}
	code, codeHash, err := opaquetoken.New(cliCodePrefix)
	if err != nil {
		s.abortCLIInternal(c, "approve a cli sign-in", err)
		return
	}
	var answer dbsqlc.ApproveCLILoginRequestRow
	err = s.inTx(ctx, func(q *dbsqlc.Queries) error {
		var err error
		answer, err = q.ApproveCLILoginRequest(ctx, dbsqlc.ApproveCLILoginRequestParams{
			ID:          row.ID,
			UserID:      row.UserID,
			BrowserHash: browser,
			CodeHash:    codeHash,
			TtlSeconds:  cliCodeTTL.Seconds(),
		})
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Action: actionCLIApprove, Target: cliRequestTarget(row.ID, row.Label)})
	})
	if s.answeredCLIRequest(c, "approve a cli sign-in", err) {
		c.JSON(http.StatusOK, gin.H{"redirect_to": answerLoopback(answer.RedirectUri, url.Values{"code": {code}, "state": {answer.State}})})
	}
}

func (s *Service) denyCLILogin(c *gin.Context) {
	ctx := c.Request.Context()
	row, browser, ok := s.boundCLIRequest(c)
	if !ok {
		return
	}
	var answer dbsqlc.DenyCLILoginRequestRow
	err := s.inTx(ctx, func(q *dbsqlc.Queries) error {
		var err error
		answer, err = q.DenyCLILoginRequest(ctx, dbsqlc.DenyCLILoginRequestParams{ID: row.ID, UserID: row.UserID, BrowserHash: browser})
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Action: actionCLIApprove, Outcome: audit.OutcomeDenied, Reason: "access_denied", Target: cliRequestTarget(row.ID, row.Label)})
	})
	if s.answeredCLIRequest(c, "cancel a cli sign-in", err) {
		c.JSON(http.StatusOK, gin.H{"redirect_to": answerLoopback(answer.RedirectUri, url.Values{"error": {"access_denied"}, "state": {answer.State}})})
	}
}

func (s *Service) answeredCLIRequest(c *gin.Context, action string, err error) bool {
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		abortError(c, http.StatusNotFound, "not_found", "sign-in request not found")
	case err != nil:
		s.abortCLIInternal(c, action, err)
	default:
		return true
	}
	return false
}

func (s *Service) abortCLIInternal(c *gin.Context, action string, err error) {
	if clientgone.Handle(c, s.logger, action, err) {
		return
	}
	s.logger.ErrorContext(c.Request.Context(), action, logattrs.Failure("internal", err)...)
	abortError(c, http.StatusInternalServerError, "internal", "internal error")
}

type cliTokenRequest struct {
	Code         string `json:"code"`
	CodeVerifier string `json:"code_verifier"`
	RedirectURI  string `json:"redirect_uri"`
}

type cliTokenJSON struct {
	Token     string `json:"token"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	ExpiresAt string `json:"expires_at"`
}

func (s *Service) cliExchange(c *gin.Context) {
	ctx := c.Request.Context()
	if c.GetHeader("Authorization") != "" {
		s.refuseCLILogin(c, http.StatusBadRequest, "invalid_request", "send the code with no Authorization header")
		return
	}
	if !s.cliTokenLimit.Allow(ctx, loginAddress(c)) {
		s.refuseCLILogin(c, http.StatusTooManyRequests, "too_many_requests", "too many sign-in codes from this address; wait a minute")
		return
	}
	var in cliTokenRequest
	if !decodeBody(c, &in) {
		return
	}
	if !opaquetoken.Shaped(in.Code, cliCodePrefix) {
		s.refuseCLILogin(c, http.StatusBadRequest, "invalid_grant", "the sign-in code is not valid; run observe login --browser again")
		return
	}
	pending, err := s.queries.ConsumeCLILoginCode(ctx, opaquetoken.Hash(in.Code))
	if errors.Is(err, pgx.ErrNoRows) {
		s.refuseCLILogin(c, http.StatusBadRequest, "invalid_grant", "the sign-in code is not valid; run observe login --browser again")
		return
	}
	if err != nil {
		s.abortCLIInternal(c, "exchange a cli sign-in code", err)
		return
	}
	switch {
	case !pending.Live:
		s.refuseCLILogin(c, http.StatusBadRequest, "invalid_grant", "the sign-in code expired; run observe login --browser again")
		return
	case in.RedirectURI != pending.RedirectUri || !pkce.Matches(in.CodeVerifier, pending.CodeChallenge):
		s.refuseCLILogin(c, http.StatusBadRequest, "invalid_grant", "the sign-in code was issued for another request; run observe login --browser again")
		return
	}
	issued, err := s.issueCLISession(ctx, pending)
	if errors.Is(err, errNoActivePerson) {
		s.refuseCLILogin(c, http.StatusBadRequest, "account_deactivated", "this account is deactivated")
		return
	}
	if err != nil {
		s.abortCLIInternal(c, "exchange a cli sign-in code", err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, issued)
}

func (s *Service) issueCLISession(ctx context.Context, pending dbsqlc.ConsumeCLILoginCodeRow) (cliTokenJSON, error) {
	token, hash, err := opaquetoken.New(cliTokenPrefix)
	if err != nil {
		return cliTokenJSON{}, err
	}
	var created dbsqlc.CreateCLISessionRow
	var name string
	err = s.inTx(ctx, func(q *dbsqlc.Queries) error {
		var err error
		name, err = q.LockActiveUser(ctx, pending.UserID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoActivePerson
		}
		if err != nil {
			return err
		}
		if err := q.EndOldestCLISessions(ctx, dbsqlc.EndOldestCLISessionsParams{UserID: pending.UserID, Keep: maxLiveCLISessions - 1}); err != nil {
			return err
		}
		created, err = q.CreateCLISession(ctx, dbsqlc.CreateCLISessionParams{
			TokenHash: hash,
			UserID:    pending.UserID,
			ExpiresAt: pgtype.Timestamptz{Time: time.Now().Add(s.cfg.CLISessionTTL), Valid: true},
			Label:     pgtype.Text{String: pending.Label, Valid: pending.Label != ""},
		})
		if err != nil {
			return err
		}
		Authenticated(ctx, Principal{Kind: KindUser, ID: pending.UserID.String(), Name: name}, audit.AuthCLISession, created.ID.String())
		return audit.Record(ctx, q, audit.Event{Action: actionCLILogin, Target: cliSessionTarget(created.ID, pending.Label)})
	})
	if err != nil {
		return cliTokenJSON{}, err
	}
	return cliTokenJSON{Token: token, ID: created.ID.String(), Name: name, ExpiresAt: formatTime(created.ExpiresAt.Time)}, nil
}

func cliSessionTarget(id pgtype.UUID, label string) audit.Target {
	return audit.Target{Kind: "cli_session", ID: id.String(), Name: label}
}

func (s *Service) refuseCLILogin(c *gin.Context, status int, code, message string) {
	audit.Conclude(c.Request.Context(), audit.Result{Action: actionCLILogin, Outcome: audit.OutcomeDenied, Reason: code})
	abortError(c, status, code, message)
}

type cliSessionJSON struct {
	ID        string  `json:"id"`
	Label     *string `json:"label"`
	CreatedAt string  `json:"created_at"`
	ExpiresAt string  `json:"expires_at"`
	Current   bool    `json:"current"`
}

func (s *Service) listCLISessions(c *gin.Context) {
	p, _ := FromContext(c.Request.Context())
	rows, err := s.queries.ListCLISessions(c.Request.Context(), callerID(c))
	if err != nil {
		s.abortCLIInternal(c, "list cli sessions", err)
		return
	}
	sessions := make([]cliSessionJSON, 0, len(rows))
	for _, r := range rows {
		var label *string
		if r.Label.Valid {
			label = &r.Label.String
		}
		id := r.ID.String()
		sessions = append(sessions, cliSessionJSON{ID: id, Label: label, CreatedAt: formatTime(r.CreatedAt.Time), ExpiresAt: formatTime(r.ExpiresAt.Time), Current: id == p.CLISession})
	}
	c.JSON(http.StatusOK, gin.H{"sessions": sessions})
}

func (s *Service) endCLISession(c *gin.Context) {
	ctx := c.Request.Context()
	id, err := db.ParseUUID(c.Param("id"))
	if err != nil {
		abortError(c, http.StatusNotFound, "not_found", "CLI session not found")
		return
	}
	err = s.inTx(ctx, func(q *dbsqlc.Queries) error {
		label, err := q.EndCLISession(ctx, dbsqlc.EndCLISessionParams{ID: id, UserID: callerID(c)})
		if err != nil {
			return err
		}
		return audit.Record(ctx, q, audit.Event{Action: actionCLILogout, Target: cliSessionTarget(id, label.String)})
	})
	if errors.Is(err, pgx.ErrNoRows) {
		abortError(c, http.StatusNotFound, "not_found", "CLI session not found")
		return
	}
	if err != nil {
		s.abortCLIInternal(c, "end a cli session", err)
		return
	}
	c.Status(http.StatusNoContent)
}
