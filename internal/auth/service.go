package auth

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/sync/singleflight"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/ratelimit"
)

var ErrPrincipalGone = errors.New("principal no longer exists")

type Config struct {
	PublicURL           *url.URL
	IssuerURL           string
	InternalURL         *url.URL
	ClientID            string
	ClientSecret        string
	SessionTTL          time.Duration
	AllowedEmailDomains []string
	AllowAnyEmailDomain bool
	ProviderName        string
	RolePolicy          RolePolicy
	Version             string
	Multi               bool
}

type Service struct {
	cfg           Config
	queries       *dbsqlc.Queries
	database      *db.DB
	changes       ChangeLog
	logger        *slog.Logger
	client        *http.Client
	csrf          *http.CrossOriginProtection
	secureCookies bool
	sessionCookie string
	loginCookie   string
	loginLimit    *ratelimit.Window

	providerMu   sync.Mutex
	discovery    singleflight.Group
	oidcProvider *oidc.Provider
	groupsScope  bool
}

func New(cfg Config, queries *dbsqlc.Queries, logger *slog.Logger) (*Service, error) {
	issuer, err := url.Parse(cfg.IssuerURL)
	if err != nil {
		return nil, fmt.Errorf("parse issuer url: %w", err)
	}
	if cfg.PublicURL == nil {
		return nil, errors.New("public url is required")
	}
	csrf := http.NewCrossOriginProtection()
	if err := csrf.AddTrustedOrigin(cfg.PublicURL.Scheme + "://" + cfg.PublicURL.Host); err != nil {
		return nil, fmt.Errorf("trust public origin: %w", err)
	}
	secure := SecureCookies(cfg.PublicURL)
	s := &Service{
		cfg:           cfg,
		queries:       queries,
		changes:       unrecorded{},
		logger:        logger,
		client:        newBackChannelClient(issuer, cfg.InternalURL),
		csrf:          csrf,
		secureCookies: secure,
		sessionCookie: CookieName("so_session", secure),
		loginCookie:   CookieName("so_login", secure),
		loginLimit:    ratelimit.New(loginsPerAddressPerMinute, time.Minute, nil),
	}
	return s, nil
}

func (s *Service) Mount(api *gin.RouterGroup) Routes {
	authRoutes := api.Group("/auth", noStore)
	authRoutes.GET("/login", s.login)
	authRoutes.GET("/callback", s.callback)
	authRoutes.POST("/logout", s.logout)
	authRoutes.GET("/session", s.session)

	authenticated := NewRoutes(api.Group("", s.require))
	authenticated.GET("/me", RoleSignedIn, s.me)
	authenticated.GET("/instance", RoleSignedIn, s.instance)
	s.mountServiceAccounts(authenticated)
	return authenticated
}

func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Next()
}

func manualRole(stored pgtype.Text) *Role {
	if !stored.Valid {
		return nil
	}
	role, ok := ParseRole(stored.String)
	if !ok {
		return nil
	}
	return &role
}

func setMembershipRoleParams(id pgtype.UUID, d RoleDecision) dbsqlc.SetMembershipRoleParams {
	return dbsqlc.SetMembershipRoleParams{
		ID:         id,
		Role:       string(d.Role),
		RoleSource: string(d.Source),
		RoleGroup:  pgtype.Text{String: d.Group, Valid: d.Group != ""},
	}
}

func (s *Service) assignRole(ctx context.Context, q *dbsqlc.Queries, user dbsqlc.UpsertUserRow, groups []string, emailVerified bool) error {
	if !emailVerified && s.cfg.RolePolicy.listsAdmin(user.Email) {
		s.logger.WarnContext(ctx, "admin email signed in unverified", slog.String("user_id", user.ID.String()))
	}
	return s.settleRole(ctx, q, user.ID, RoleInputs{Email: user.Email, EmailTrusted: emailVerified, Groups: groups, FirstUser: user.FirstUser}, !user.Inserted)
}

func (s *Service) installAdmin(kind PrincipalKind, role Role, source pgtype.Text) bool {
	if !s.cfg.Multi {
		return role == RoleAdmin
	}
	return kind == KindUser && source.Valid
}

func (s *Service) settleInstallAdmin(ctx context.Context, q *dbsqlc.Queries, id pgtype.UUID, in InstallAdminInputs) error {
	want := ResolveInstallAdmin(in, s.cfg.RolePolicy)
	if want == in.Current {
		return nil
	}
	return q.SetInstallAdminSource(ctx, dbsqlc.SetInstallAdminSourceParams{ID: id, Source: pgtype.Text{String: string(want), Valid: want != ""}})
}

func (s *Service) reconcileInstallAdmins(ctx context.Context) error {
	users, err := s.queries.ListUsersForInstallAdmins(ctx)
	if err != nil {
		return fmt.Errorf("list users for install admins: %w", err)
	}
	for _, u := range users {
		current := RoleSource(u.InstallAdminSource.String)
		in := InstallAdminInputs{Email: u.Email, EmailTrusted: current == SourceAdminEmails, FirstUser: u.FirstUser, Current: current}
		if err := s.settleInstallAdmin(ctx, s.queries, u.ID, in); err != nil {
			return fmt.Errorf("set install admin: %w", err)
		}
	}
	return nil
}

func (s *Service) writeRole(ctx context.Context, q *dbsqlc.Queries, id pgtype.UUID, decision RoleDecision) error {
	if err := q.SetMembershipRole(ctx, setMembershipRoleParams(id, decision)); err != nil {
		return err
	}
	return q.MirrorFirstWorkspaceMembership(ctx, id)
}

func (s *Service) settleRole(ctx context.Context, q *dbsqlc.Queries, id pgtype.UUID, in RoleInputs, record bool) error {
	if err := q.EnsureMembership(ctx, id); err != nil {
		return err
	}
	before, err := q.GetUserForRole(ctx, id)
	if err != nil {
		return err
	}
	in.Manual = manualRole(before.ManualRole)
	decision := ResolveRole(in, s.cfg.RolePolicy)
	if err := s.writeRole(ctx, q, id, decision); err != nil {
		return err
	}
	if !record || Role(before.Role) == decision.Role {
		return nil
	}
	self := Principal{Kind: KindUser, ID: id.String(), Name: before.Name, Email: before.Email}
	return s.changes.RoleChanged(ctx, q, self, RoleChange{UserID: id, Name: before.Name, From: Role(before.Role), To: decision.Role, Source: decision.Source})
}

func (s *Service) ReconcileRoles(ctx context.Context) error {
	if err := s.reconcileInstallAdmins(ctx); err != nil {
		return err
	}
	users, err := s.queries.ListUsersForRoles(ctx)
	if err != nil {
		return fmt.Errorf("list users for roles: %w", err)
	}
	changed := 0
	for _, u := range users {
		keepsAdminByEmail := RoleSource(u.RoleSource) == SourceAdminEmails
		in := RoleInputs{Email: u.Email, EmailTrusted: keepsAdminByEmail, Groups: u.Groups, FirstUser: u.FirstUser, Manual: manualRole(u.ManualRole)}
		want := setMembershipRoleParams(u.ID, ResolveRole(in, s.cfg.RolePolicy))
		if u.Role == want.Role && u.RoleSource == want.RoleSource && u.RoleGroup == want.RoleGroup {
			continue
		}
		if err := s.inTx(ctx, func(q *dbsqlc.Queries) error { return s.settleRole(ctx, q, u.ID, in, true) }); err != nil {
			return fmt.Errorf("set user role: %w", err)
		}
		changed++
	}
	s.logger.InfoContext(ctx, "roles reconciled", slog.Int("changed", changed))
	return nil
}

func (s *Service) Principal(ctx context.Context, kind PrincipalKind, id string) (Principal, error) {
	var uid pgtype.UUID
	if err := uid.Scan(id); err != nil {
		return Principal{}, ErrPrincipalGone
	}
	switch kind {
	case KindUser:
		row, err := s.queries.GetUserPrincipal(ctx, uid)
		if errors.Is(err, pgx.ErrNoRows) {
			return Principal{}, ErrPrincipalGone
		}
		if err != nil {
			return Principal{}, err
		}
		role := s.storedRole(ctx, "user_id", id, row.Role)
		return Principal{Kind: KindUser, ID: uid.String(), Email: row.Email, Name: row.Name, Role: role, Groups: row.Groups, InstallAdmin: s.installAdmin(KindUser, role, row.InstallAdminSource)}, nil
	case KindServiceAccount:
		row, err := s.queries.GetServiceAccountPrincipal(ctx, uid)
		if errors.Is(err, pgx.ErrNoRows) {
			return Principal{}, ErrPrincipalGone
		}
		if err != nil {
			return Principal{}, err
		}
		role := s.storedRole(ctx, "service_account_id", id, row.Role)
		return Principal{Kind: KindServiceAccount, ID: uid.String(), Name: row.Name, Role: role, InstallAdmin: s.installAdmin(KindServiceAccount, role, pgtype.Text{})}, nil
	}
	return Principal{}, fmt.Errorf("unknown principal kind %q", kind)
}
