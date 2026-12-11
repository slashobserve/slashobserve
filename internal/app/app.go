package app

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/a2a/inbound"
	"github.com/slashobserve/slashobserve/internal/a2adispatch"
	"github.com/slashobserve/slashobserve/internal/accessrequests"
	"github.com/slashobserve/slashobserve/internal/actions"
	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/agent/tools"
	"github.com/slashobserve/slashobserve/internal/agentsview"
	"github.com/slashobserve/slashobserve/internal/annotations"
	"github.com/slashobserve/slashobserve/internal/answers"
	"github.com/slashobserve/slashobserve/internal/assets"
	"github.com/slashobserve/slashobserve/internal/audit"
	auditexport "github.com/slashobserve/slashobserve/internal/audit/export"
	"github.com/slashobserve/slashobserve/internal/audit/trail"
	"github.com/slashobserve/slashobserve/internal/auditfolder"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/claims"
	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/conversations"
	"github.com/slashobserve/slashobserve/internal/dashboards"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/datasource/auditsource"
	"github.com/slashobserve/slashobserve/internal/datasource/provision"
	"github.com/slashobserve/slashobserve/internal/datasourceadmin"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/discoveryhttp"
	"github.com/slashobserve/slashobserve/internal/draftbudget"
	"github.com/slashobserve/slashobserve/internal/drafthttp"
	"github.com/slashobserve/slashobserve/internal/egress"
	"github.com/slashobserve/slashobserve/internal/egress/allowlist"
	"github.com/slashobserve/slashobserve/internal/events"
	"github.com/slashobserve/slashobserve/internal/events/stream"
	"github.com/slashobserve/slashobserve/internal/fleet"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/grafanaconn"
	"github.com/slashobserve/slashobserve/internal/health"
	"github.com/slashobserve/slashobserve/internal/homedash"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/imports"
	"github.com/slashobserve/slashobserve/internal/inboundmcp"
	"github.com/slashobserve/slashobserve/internal/links"
	"github.com/slashobserve/slashobserve/internal/livetext"
	"github.com/slashobserve/slashobserve/internal/llm/catalogue"
	"github.com/slashobserve/slashobserve/internal/llm/listing"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/loginstates"
	"github.com/slashobserve/slashobserve/internal/mcpauth"
	"github.com/slashobserve/slashobserve/internal/metrics"
	"github.com/slashobserve/slashobserve/internal/modelproviders"
	"github.com/slashobserve/slashobserve/internal/news"
	"github.com/slashobserve/slashobserve/internal/objects"
	"github.com/slashobserve/slashobserve/internal/observations"
	"github.com/slashobserve/slashobserve/internal/pins"
	"github.com/slashobserve/slashobserve/internal/placement"
	"github.com/slashobserve/slashobserve/internal/prompts"
	"github.com/slashobserve/slashobserve/internal/proposals"
	dashprovision "github.com/slashobserve/slashobserve/internal/provision"
	"github.com/slashobserve/slashobserve/internal/public"
	"github.com/slashobserve/slashobserve/internal/queryproxy"
	"github.com/slashobserve/slashobserve/internal/queryproxy/proxyhttp"
	"github.com/slashobserve/slashobserve/internal/repairs"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/runevents"
	"github.com/slashobserve/slashobserve/internal/runsession"
	"github.com/slashobserve/slashobserve/internal/savedsearches"
	"github.com/slashobserve/slashobserve/internal/scheduler"
	"github.com/slashobserve/slashobserve/internal/schemacheck"
	"github.com/slashobserve/slashobserve/internal/sealed"
	"github.com/slashobserve/slashobserve/internal/search"
	"github.com/slashobserve/slashobserve/internal/secretkeys"
	"github.com/slashobserve/slashobserve/internal/server"
	"github.com/slashobserve/slashobserve/internal/server/mcp"
	"github.com/slashobserve/slashobserve/internal/signals"
	"github.com/slashobserve/slashobserve/internal/stars"
	"github.com/slashobserve/slashobserve/internal/studio"
	"github.com/slashobserve/slashobserve/internal/tailhttp"
	"github.com/slashobserve/slashobserve/internal/transcript"
	"github.com/slashobserve/slashobserve/internal/users"
	"github.com/slashobserve/slashobserve/internal/viewers"
	"github.com/slashobserve/slashobserve/internal/webhooks"
	"github.com/slashobserve/slashobserve/internal/workspace"
	"github.com/slashobserve/slashobserve/internal/workspaces"
	"github.com/slashobserve/slashobserve/internal/workspacesettings"
	"github.com/slashobserve/slashobserve/pkg/extension"
)

var (
	Version = "dev"
	Commit  = "unknown"
)

const (
	connectTimeout    = 30 * time.Second
	readHeaderTimeout = 10 * time.Second
	readTimeout       = 60 * time.Second
	idleTimeout       = 120 * time.Second
	shutdownTimeout   = 15 * time.Second
	requestsCutAfter  = shutdownTimeout - 5*time.Second
	drainPeriod       = 5 * time.Second
)

// exitError is a fatal startup or serving failure. A driver, library or DSN error can echo hostnames, user names or
// URLs, so its text is logged only when the stage says it is a message the server or the standard library wrote from
// the operator's own settings; every other cause is reduced to its type and SQLSTATE.
type exitError struct {
	code   string
	detail string
	attrs  []any
	cause  error
}

func (e *exitError) Error() string { return e.code }
func (e *exitError) Unwrap() error { return e.cause }

func withheld(code string, cause error) error {
	return &exitError{code: code, cause: cause}
}

func described(code string, cause error) error {
	return &exitError{code: code, detail: cause.Error(), cause: cause}
}

// The host and port come from the parsed setting, never from the error text, which also names the user and database.
func databaseExit(cfg config.Config, err error) error {
	direct := errors.Is(err, db.ErrDirectURL)
	var parseErr *pgconn.ParseConfigError
	switch {
	case errors.Is(err, db.ErrDirectURLMismatch):
		return &exitError{code: "database_direct_url_mismatch", detail: "SLASHOBSERVE_DATABASE_DIRECT_URL reaches a different database than SLASHOBSERVE_DATABASE_URL", cause: err}
	case direct && errors.As(err, &parseErr):
		return &exitError{code: "invalid_database_direct_url", detail: "SLASHOBSERVE_DATABASE_DIRECT_URL is not a valid PostgreSQL connection string", cause: err}
	case errors.As(err, &parseErr):
		return &exitError{code: "invalid_database_url", detail: "SLASHOBSERVE_DATABASE_URL is not a valid PostgreSQL connection string", cause: err}
	}
	databaseURL := cfg.DatabaseURL
	if direct {
		databaseURL = cfg.DatabaseDirectURL
	}
	exit := &exitError{code: "database_unavailable", cause: err}
	if connCfg, parseErr := pgconn.ParseConfig(databaseURL); parseErr == nil {
		exit.attrs = []any{slog.String("db_host", connCfg.Host), slog.Int("db_port", int(connCfg.Port))}
	}
	if direct {
		exit.attrs = append(exit.attrs, slog.String("connection", "direct"))
	}
	return exit
}

func datasourcesExit(err error) error {
	exit := &exitError{code: "datasources_failed", cause: err}
	var buildErr *provision.BuildError
	if errors.As(err, &buildErr) {
		exit.attrs = []any{slog.String("datasource_uid", buildErr.UID)}
		exit.detail = buildErr.Message
	}
	return exit
}

func fileAdminsOnly(sources []config.Datasource) []string {
	var uids []string
	for _, ds := range sources {
		if ds.Audience == datasource.AudienceAdmins {
			uids = append(uids, ds.UID)
		}
	}
	return uids
}

func warnExposedAppDatasources(ctx context.Context, q *dbsqlc.Queries, sources []config.Datasource, logger *slog.Logger) {
	exposed, err := placement.ExposedAppDatasources(ctx, q, fileAdminsOnly(sources))
	if err != nil {
		logger.Warn("admins only datasources not checked", logattrs.Failure("datasource_audience_check_failed", err)...)
		return
	}
	for _, e := range exposed {
		logger.Warn("admins only datasource read outside admins only folders",
			slog.String("datasource_uid", e.Datasource), slog.Int("shared_items", e.Shared), slog.Int("personal_items", e.Personal))
	}
}

func checkDatabase(ctx context.Context, q *dbsqlc.Queries, sources []config.Datasource, logger *slog.Logger) (workspace.Workspace, error) {
	if err := checkFileAudiences(ctx, q, sources); err != nil {
		return workspace.Workspace{}, err
	}
	warnExposedAppDatasources(ctx, q, sources, logger)
	instance, err := q.GetInstance(ctx)
	if err != nil {
		return workspace.Workspace{}, withheld("instance_lookup_failed", err)
	}
	ws, err := workspace.LoadDefault(ctx, q)
	if err != nil {
		return workspace.Workspace{}, withheld("workspace_lookup_failed", err)
	}
	logger.Info("database ready", slog.String("instance_id", instance.ID.String()), slog.String("workspace_id", ws.ID.String()))
	return ws, nil
}

func refuseOtherWorkspaces(ctx context.Context, q *dbsqlc.Queries, mode config.WorkspacesMode) error {
	if mode == config.WorkspacesMulti {
		return nil
	}
	live, err := q.ListLiveWorkspaces(ctx)
	if err != nil {
		return withheld("workspace_lookup_failed", err)
	}
	if len(live) > 1 {
		return described("workspaces_refused", fmt.Errorf("SLASHOBSERVE_WORKSPACES is single, but %d workspaces exist; set it to multi to serve them", len(live)))
	}
	return nil
}

func otherFolders(mode config.WorkspacesMode, sets workspaces.Sets) func() []string {
	if mode != config.WorkspacesMulti {
		return nil
	}
	return sets.OtherSlugs
}

func registerPurge(jobs *scheduler.Scheduler, mode config.WorkspacesMode, service *workspaces.Service) {
	if mode == config.WorkspacesMulti {
		jobs.Register("workspace_purge", time.Minute, service.PurgeJob())
	}
}

func installAdminAPI(mode config.WorkspacesMode, handlers ...server.Registrar) []server.Registrar {
	if mode != config.WorkspacesMulti {
		return nil
	}
	return handlers
}

func watchWorkspaces(ctx context.Context, mode config.WorkspacesMode, watcher *workspaces.Watcher, logger *slog.Logger) func() {
	if mode != config.WorkspacesMulti {
		return func() {}
	}
	return startBackground(ctx, "workspace watcher", watcher.Run, logger)
}

func servedAtBoot(ctx context.Context, q *dbsqlc.Queries, first workspace.Workspace, mode config.WorkspacesMode) (workspaces.Sets, error) {
	rows, err := q.ListWorkspaces(ctx)
	if err != nil {
		return workspaces.Sets{}, withheld("workspace_lookup_failed", err)
	}
	if mode != config.WorkspacesMulti {
		rows = slices.DeleteFunc(rows, func(r dbsqlc.ListWorkspacesRow) bool { return r.ID.Bytes != first.ID })
	}
	sets := workspaces.NewSets()
	for _, row := range sets.Track(rows) {
		sets.Served.Serve(workspace.Workspace{ID: row.ID.Bytes}, row.Slug)
	}
	if mode != config.WorkspacesMulti {
		sets.Kept = sets.Served
	}
	return sets, nil
}

func rowSecurity(ctx context.Context, database *db.DB, logger *slog.Logger) string {
	enforced, err := database.RowSecurityEnforced(ctx)
	if err != nil {
		logger.WarnContext(ctx, "row security not measured", logattrs.Failure("row_security_unmeasured", err)...)
		return "unknown"
	}
	logger.InfoContext(ctx, "row security", slog.Bool("enforced", enforced))
	if enforced {
		return "enforced"
	}
	return "not_enforced"
}

func checkFileAudiences(ctx context.Context, q *dbsqlc.Queries, sources []config.Datasource) error {
	err := placement.CheckFileAudiences(ctx, q, fileAdminsOnly(sources))
	var misplaced *placement.MisplacedError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &misplaced):
		return &exitError{code: "datasource_audience_refused", detail: misplaced.Error(), cause: err,
			attrs: []any{slog.String("datasource_uid", misplaced.Datasource), slog.Int("count", misplaced.Shared+misplaced.Personal)}}
	}
	return withheld("datasource_audience_check_failed", err)
}

func serviceAccountsExit(err error) error {
	exit := &exitError{code: "service_accounts_failed", cause: err}
	var refused *auth.ProvisionRefusedError
	if errors.As(err, &refused) {
		exit.detail = refused.Error()
	}
	return exit
}

func mcpSourcesExit(err error) error {
	var invalid *inboundmcp.InvalidError
	switch {
	case errors.As(err, &invalid), errors.Is(err, inboundmcp.ErrUIDTaken), errors.Is(err, inboundmcp.ErrNoSecretKey), errors.Is(err, inboundmcp.ErrTooMany):
		return described("mcp_sources_failed", err)
	}
	return withheld("mcp_sources_failed", err)
}

func modelProvidersExit(path string, err error) error {
	var invalid *modelproviders.InvalidError
	if path != "" {
		err = fmt.Errorf("%s: %w", path, err)
	}
	switch {
	case errors.As(err, &invalid), errors.Is(err, modelproviders.ErrNoSecretKey), errors.Is(err, modelproviders.ErrNoEnvironmentProvider), errors.Is(err, modelproviders.ErrTooMany):
		return described("model_providers_failed", err)
	}
	return withheld("model_providers_failed", err)
}

func migrationExit(err error) error {
	if errors.Is(err, db.ErrNotUpgradable) || errors.Is(err, db.ErrPrefixInUse) {
		return described("migration_failed", err)
	}
	exit := &exitError{code: "migration_failed", cause: err}
	if version, ok := db.FailedMigrationVersion(err); ok {
		exit.attrs = append(exit.attrs, slog.Int64("migration_version", version))
	}
	if set, ok := db.FailedMigrationSet(err); ok {
		exit.attrs = append(exit.attrs, slog.String("migration_set", set))
	}
	return exit
}

func ExitAttrs(err error) []any {
	var exit *exitError
	if !errors.As(err, &exit) {
		return logattrs.Failure("internal", err)
	}
	if exit.detail != "" {
		return append([]any{slog.String("error_code", exit.code), slog.String("detail", exit.detail)}, exit.attrs...)
	}
	return logattrs.Failure(exit.code, exit.cause, exit.attrs...)
}

func rolePolicyOf(cfg config.Config) (auth.RolePolicy, error) {
	policy := auth.RolePolicy{AdminEmails: cfg.AdminEmails}
	for _, entry := range cfg.OIDCGroupRoles {
		role, ok := auth.ParseRole(entry.Role)
		if !ok {
			return auth.RolePolicy{}, fmt.Errorf("SLASHOBSERVE_OIDC_GROUP_ROLES: unknown role %q", entry.Role)
		}
		policy.GroupRoles = append(policy.GroupRoles, auth.GroupRole{Group: entry.Group, Role: role, Workspace: entry.Workspace})
	}
	return policy, nil
}

func reconcileStartup(ctx context.Context, database *db.DB, authService *auth.Service, keyring *secretkeys.Keyring, served *workspace.Served, cfg config.Config, logger *slog.Logger) (workspaceFiles, error) {
	if err := resealStoredSecrets(ctx, keyring, served, logger); err != nil {
		return workspaceFiles{}, err
	}
	if err := verifyDatasourceSecrets(ctx, keyring, served); err != nil {
		return workspaceFiles{}, err
	}
	if err := authService.ReconcileRoles(ctx); err != nil {
		return workspaceFiles{}, withheld("role_reconcile_failed", err)
	}
	files, err := loadWorkspaceFiles(ctx, database, served, cfg, os.LookupEnv)
	if err != nil {
		return workspaceFiles{}, err
	}
	providers := modelproviders.New(modelproviders.Deps{DB: database, Key: keyring, Env: catalogueOf(cfg.LLM), Logger: logger})
	return files, files.reconcile(ctx, database, authService, keyring, providers, logger)
}

func fileAccounts(accounts []config.ServiceAccount) []auth.FileAccount {
	out := make([]auth.FileAccount, len(accounts))
	for i, a := range accounts {
		out[i] = auth.FileAccount{Name: a.Name, Role: a.Role, Description: a.Description, TakesRuns: a.TakesRuns, TakesA2A: a.TakesA2A, Key: a.Key}
	}
	return out
}

func newAuthService(ctx context.Context, cfg config.Config, queries *dbsqlc.Queries, served *workspace.Served, builtinAgent func(context.Context) bool, logger *slog.Logger) (*auth.Service, error) {
	rolePolicy, err := rolePolicyOf(cfg)
	if err != nil {
		return nil, described("invalid_config", err)
	}
	service, err := auth.New(auth.Config{
		PublicURL:           cfg.PublicURL,
		IssuerURL:           cfg.OIDCIssuerURL,
		InternalURL:         cfg.OIDCInternalURL,
		ClientID:            cfg.OIDCClientID,
		ClientSecret:        cfg.OIDCClientSecret.Reveal(),
		SessionTTL:          cfg.SessionTTL,
		CLISessionTTL:       cfg.CLISessionTTL,
		AllowedEmailDomains: cfg.AllowedEmailDomains,
		AllowAnyEmailDomain: cfg.AllowAnyEmailDomain,
		ProviderName:        cfg.AuthProviderName,
		RolePolicy:          rolePolicy,
		Version:             Version,
		Multi:               cfg.Workspaces == config.WorkspacesMulti,
		Served:              served,
		BuiltinAgent:        builtinAgent,
	}, queries, logger)
	if err != nil {
		return nil, withheld("auth_setup_failed", err)
	}
	if cfg.BrowserSignIn {
		logger.Info("oidc login configured", slog.String("oidc_issuer", cfg.OIDCIssuerURL))
	} else {
		logger.Warn("browser sign-in is off; only service-account keys can authenticate")
	}
	if cfg.AllowAnyEmailDomain {
		logger.Warn("all identity-provider accounts may sign in")
	}
	return service, nil
}

func logDatasources(cfg config.Config, logger *slog.Logger) {
	if cfg.DatasourcesFile != "" && len(cfg.Datasources) == 0 {
		logger.Warn("datasources file lists no datasources", slog.String("path", cfg.DatasourcesFile))
	}
	logger.Info("datasources configured", slog.Int("count", len(cfg.Datasources)))
}

func Run(ctx context.Context, set extension.Set) error {
	cfg, err := loadSettings(set)
	if err != nil {
		return err
	}
	logger := newLogger(cfg)
	slog.SetDefault(logger)
	phases := server.StartPhases(logger, slog.String("version", Version), slog.String("commit", Commit))
	defer phases.Enter(server.PhaseStopped)

	registry, err := provision.Build(logger, cfg.Datasources)
	if err != nil {
		return datasourcesExit(err)
	}
	defer func() { _ = registry.Close() }()
	logDatasources(cfg, logger)

	serverMetrics := metrics.New()
	serverMetrics.ServerPhase(server.PhaseNames(), func() string { return string(phases.Current()) })

	module := newAgentModule(cfg)
	modelConfigured, err := module.checkModel(cfg, logger)
	if err != nil {
		return err
	}
	sidecar, err := prepareAgentRuntime(cfg, modelConfigured, serverMetrics.ModelCalls(), logger)
	if err != nil {
		return err
	}
	warnOptInLogging(logger, cfg)

	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Restore default signal handling so a second signal force-exits during shutdown.
	context.AfterFunc(ctx, stop)

	connectCtx, cancelConnect := context.WithTimeout(ctx, connectTimeout)
	database, err := db.Open(connectCtx, db.Config{URL: cfg.DatabaseURL, DirectURL: cfg.DatabaseDirectURL, MaxConnsFloor: poolFloor(cfg.Agent.Workers), MigrationSets: set.Migrations, BackfillCheckWarns: cfg.BackfillCheckWarns}, logger)
	cancelConnect()
	if err != nil {
		return databaseExit(cfg, err)
	}
	defer database.Close()
	serverMetrics.Pool(database.Stat)

	ctx = workspace.With(ctx, workspace.Default())
	workspaceSettings := workspacesettings.New(database, logger, cfg.WorkspaceFromEnv, module.settingsOptions()...)
	module = module.inWorkspaces(workspaceSettings)
	keyring := secretkeys.New(database, sealed.Key(cfg.SecretKey.Reveal()), logger)
	appliedMigrations, boot, prepareErr := prepareDatabase(ctx, database, workspaceSettings, cfg, logger, phases)

	serverID := instanceID()
	auditMetrics := serverMetrics.Audit()
	recorder := audit.New(audit.Config{
		DB: database, Server: serverID, Version: Version, Metrics: auditMetrics, Retention: cfg.AuditRetention, Logger: logger, Multi: cfg.Workspaces == config.WorkspacesMulti,
	})
	audit.Install(recorder)
	if prepareErr != nil {
		return recordAppliedBeforeExit(ctx, logger, recorder, appliedMigrations, prepareErr)
	}
	ws, sets := boot.first, boot.sets
	served, kept := sets.Served, sets.Kept
	ctx = workspace.With(ctx, ws)
	readyDetails := map[string]string{"row_security": rowSecurity(ctx, database, logger)}
	prepareAuditPartitions(ctx, recorder, logger)
	runEvents := runevents.New(database)
	prepareRunEventPartitions(ctx, runEvents, logger)
	untilServed := context.WithoutCancel(ctx)
	stopAudit := startBackground(untilServed, "audit writer", recorder.Run, logger)
	defer stopAudit()
	recordMigrations(ctx, logger, appliedMigrations)
	membership := fleet.New(database, serverID, Version, logger)
	serverMetrics.Fleet(membership.Live)
	stopFleet := startFleet(ctx, membership, logger)
	defer stopFleet()

	authService, err := newAuthService(ctx, cfg, database.Queries(), served, module.enabled, logger)
	if err != nil {
		return err
	}
	folderAccess := folders.NewAccess(database)
	accessRequests := accessrequests.New(database, folderAccess)
	authService.RecordChanges(database, accessrequests.ChangeLog{ChangeLog: activity.AuthChanges{}, Requests: accessRequests})
	authService.WarnPastKeyWalk(ctx)
	files, err := reconcileStartup(ctx, database, authService, keyring, served, cfg, logger)
	if err != nil {
		return err
	}

	auditReader := trail.NewReader(database, logger)
	slots, err := files.newSlots(ctx, cfg, registry, membership.Share, auditReader, logger)
	if err != nil {
		return err
	}
	serverMetrics.DatasourceSlots(func() []metrics.SlotUsage { return slotUsage(slots) })

	runner := queryproxy.NewRunner(registry, logger, queryproxy.WithSlots(slots), queryproxy.WithMetrics(serverMetrics.Proxy()))
	dashboardsService := dashboards.New(database, runner, folderAccess, logger)
	proposalsService := proposals.New(database, folderAccess, dashboardsService, logger)
	dashboardsService.SetProposer(proposalsService.Propose)
	proposalsService.LoadPrincipalsWith(authService.Principal)
	proxyRunner := queryproxy.NewRunner(registry, logger, queryproxy.WithSlots(slots), queryproxy.WithValueCache(), queryproxy.WithMetrics(serverMetrics.Proxy()))
	proxyHandler := proxyhttp.NewHandler(proxyRunner, dashboardsService, dashboardsService, folderAccess, registry, logger)
	signalsService := signals.New(signals.Deps{Datasources: registry, Runner: proxyRunner, Dashboards: signals.ListedDashboards{Lister: dashboardsService}, Logger: logger})

	importsService := imports.New(database, dashboardsService, folderAccess, registry, logger)
	annotationsService := annotations.New(database, folderAccess, annotations.WithPanels(dashboardsService))
	annotationsHandler := annotations.NewHandler(annotationsService, logger)
	activityStore := activity.NewStore(database, folderAccess)
	linkBase := links.NewBase(cfg.PublicURL, served, cfg.Workspaces == config.WorkspacesMulti)
	searchService := search.New(database, folderAccess, linkBase)
	savedSearchesService := savedsearches.New(database, folderAccess, registry, linkBase, logger)
	observationsService := observations.New(database, folderAccess, proxyHandler, linkBase, logger, observations.WithOutputs(dashboardsService, annotationsService), observations.WithPlacement(dashboardsService.Placement()))
	findingsService, err := answers.New(database, folderAccess, dashboardsService, observationsService, logger)
	if err != nil {
		return described("findings_setup_failed", err)
	}
	observationsService.ReadAnswersWith(findingsService.OfRun)
	publicLinks := public.New(database, folderAccess, dashboardsService, registry, linkBase, logger, public.WithRCAs(observationsService), public.WithVariableOptions(proxyHandler))
	publicLinksHandler := public.NewHandler(publicLinks, folderAccess, served, logger)
	const healthJob = "dashboard_health"
	viewersService := viewers.New(database)
	healthService := health.New(health.Deps{DB: database, Runner: runner, Access: folderAccess, Links: linkBase, Logger: logger, Job: healthJob})
	threadsService := conversations.NewService(database, folderAccess, dashboardsService, annotationsService, observationsService, proposalsService)
	proposalsService.OnClosed(threadsService)
	threadsService.ShowAnswersWith(findingsService.ShowIn, findingsService.HideFrom)
	sharePreview := previewShareOf(threadsService, findingsService)
	findingsService.ReadThreadsWith(func(ctx context.Context, by auth.Principal, messageID pgtype.UUID) error {
		_, err := threadsService.ReadMessage(ctx, by, messageID)
		return err
	})
	findingsService.NameDatasourcesWith(readableDatasourceNames(registry))
	findingsService.ResolveExistingWith(searchService)
	findingURL := savedFindingURL(linkBase)
	liveText := livetext.New(database, database.Listen, logger, served)
	baseObserveOpts := revisions.ObserveOptions{
		DashboardURL: func(ctx context.Context, id, title string) string {
			return links.Dashboard(linkBase.For(ctx), id, title)
		},
		ObservationURL:     func(ctx context.Context, id string) string { return links.Observation(linkBase.For(ctx), id) },
		Finding:            findingOfRequest(findingsService, findingURL),
		SaveAnswer:         saveAnswerOf(findingsService),
		LiveText:           liveText.Text,
		ShareTitle:         observationsService.RenameFromChat,
		ObservationVisible: observationsService.Visible,
	}
	revisionOpts := []revisions.Option{
		revisions.WithPanels(dashboardsService),
		revisions.WithSpecs(dashboardsService),
		revisions.WithBuilds(buildStore{dashboardsService}),
		revisions.WithObservations(runObservations{observationsService}),
		revisions.WithMentionables(contextMentionables{threadsService}),
		revisions.WithPrincipals(authService),
		revisions.WithAccess(folderAccess),
		revisions.WithConversations(conversations.NewRuns()),
		revisions.WithMetrics(serverMetrics.AgentRequests()),
		revisions.WithSettings(workspaceSettings),
		revisions.WithDatasourceCheck(func(ctx context.Context, by auth.Principal, uid string) bool {
			_, err := registry.Describe(datasource.WithAccess(ctx, datasource.Access{By: by}), uid)
			return err == nil
		}),
	}
	outbound := allowlist.New(database, allowlist.Lock{Locked: cfg.OutboundDomainsLocked, Domains: cfg.OutboundDomains}, logger)
	egressClient := egress.New(outbound, egress.Options{UserAgent: "SlashObserve/" + Version, Logger: logger})
	providers := modelproviders.New(modelproviders.Deps{
		DB: database, Key: keyring, Domains: outbound, OutboundLocked: cfg.OutboundDomainsLocked,
		Env: catalogueOf(cfg.LLM), EnvList: environmentList(cfg.LLM), EnvHost: hostOf(cfg.LLM.BaseURL), Lister: sidecar.modelLister(),
		Prices: cfg.LLM.Prices, Limits: workspaceSettings, Logger: logger,
	})
	observeOpts, revisionOpts := module.withBuiltInAgent(cfg.LLM, providers, baseObserveOpts, revisionOpts)
	revisionsService := revisions.NewService(database, logger, revisionOpts...)
	savedAgentTools := &savedAgentTools{}
	savedAgentsService := studio.New(studio.Config{
		DB: database, Access: folderAccess, Observations: observationsService, Tools: savedAgentTools, Principals: authService, Runs: revisionsService, AgentRuns: revisionsService,
		DatasourceReadable: func(ctx context.Context, by auth.Principal, uid string) bool {
			_, err := registry.Describe(datasource.WithAccess(ctx, datasource.Access{By: by}), uid)
			return err == nil
		},
		Choice:              chosenModel(revisionsService.ResolveChoice),
		Priced:              pricedBy(providers),
		Activity:            activityStore,
		Rules:               signalsService,
		TriggersStartPaused: cfg.LLM.Provider != config.LLMProviderReplay,
		BuiltIn:             module.enabled,
		Logger:              logger,
		Key:                 keyring,
		Egress:              egressClient,
	})
	revisionsService.SavedAgentsWith(savedAgentsService)
	revisionsService.A2ARunnersWith(savedAgentsService)
	threadsService.A2AAgentsWith(savedAgentsService)
	workspaceSettings.WhenBuiltInAgentTurnedOff(revisionsService.RefuseQueuedBuiltIn)
	objectKinds := objects.New(slices.Concat(
		dashboardsService.Objects(), observationsService.Objects(), proposalsService.Objects(), findingsService.Objects(),
		savedSearchesService.Objects(), registry.Objects(), signalsService.Objects(), savedAgentsService.Objects(), threadsService.Objects(),
	)...)
	threadsService.ReadAgentChatsWith(agentChatPlace(savedAgentsService, observationsService))
	revisionsService.ObjectsWith(objectKinds)
	findingsService.RecordAnswerReadsWith(revisionsService.RecordAnswerRead)
	threadsService.ReadChatsWith(revisionsService)
	threadsService.ReadAnswersWith(revisionsService, threadAnswers{findings: findingsService, runs: revisionsService, url: findingURL})
	revisionsService.ReadThreadsWith(func(ctx context.Context, by auth.Principal, messageID pgtype.UUID) error {
		_, err := threadsService.ReadMessage(ctx, by, messageID)
		return err
	})
	asks := conversations.NewAsks(threadsService, revisionsService)
	claimsConfig := claims.Config{
		DB: database, Runs: revisionsService, Listen: database.Listen, Served: served, Links: linkBase, InternalURL: sidecar.internalURL(),
		InstanceID: serverID, Model: sidecar.modelSettings(cfg), Providers: providers, Agent: sidecar.agentSettings(cfg), Settings: workspaceSettings, BuiltIn: module.enabled, Logger: logger,
	}
	claimsService := claims.New(claimsConfig)
	runSessions := runsession.New(runsession.Config{
		DB: database, Runs: revisionsService, Claims: claimsService, Builds: dashboardsService, Dashboards: dashboardsService,
		Imports: importsService, Statuses: registry, Datasources: registry, Steps: claimsService,
		Prices: cfg.LLM.Prices, Settings: workspaceSettings, Logger: logger,
		Input: &transcript.Builder{Cards: objectKinds, Log: activityStore, Access: folderAccess, Now: time.Now},
	})
	mcpSourcesService := inboundmcp.New(inboundmcp.Deps{
		DB: database, Key: keyring, Domains: outbound,
		Connector: inboundmcp.MCPConnector{Trip: egressClient.CallTripper(), PrivateTrip: egressClient.PrivateCallTripper(), Version: Version}, Logger: logger,
	})
	var startHealthRun func(context.Context)
	agentsHandler := agentsview.NewHandler(database, agentsview.Observe{Enabled: revisionsService.BuiltIn, ModuleOn: module.enabled, Provider: observeOpts.Provider, Model: observeOpts.Model}, logger)
	toolRegistry := tools.New(tools.Deps{
		StartHealthRun: func(ctx context.Context) { startHealthRun(ctx) },
		Datasources:    registry,
		Runner:         runner,
		Dashboards:     dashboardsService,
		Threads:        threadsService,
		Asks:           asks,
		Proposals:      proposalsService,
		Imports:        importsService,
		Folders:        folderAccess,
		Findings:       findingsService,
		Observations:   observationsService,
		SavedSearches:  savedSearchesService,
		SavedAgents:    savedAgentsService,
		AgentList:      agentsHandler,
		Objects:        objectKinds,
		Health:         healthService,
		Annotations:    annotationsService,
		Activity:       activityStore,
		Audit:          auditReader,
		Runs:           revisions.NewRunDesk(revisionsService, observeOpts),
		RunControls:    revisionsService,
		SharePreview:   sharePreview,
		Claims:         claimsService,
		RunSessions:    runSessions,
		LiveText:       liveText,
		Search:         searchService,
		Stars:          stars.New(database, folderAccess),
		AccessRequests: accessRequests,
		Viewers:        viewersService,
		Home:           homedash.New(database, folderAccess),
		Drafts:         sidecar.draftModel(),
		DraftQueue:     sidecar.draftQueue(),
		ModelListQueue: sidecar.modelListQueue(),
		DraftBudget:    draftbudget.New(database),
		Links:          linkBase,
		MCPSources:     mcpSourcesService,
		Models:         providers,
		PublicLinks:    publicLinks,
		Logger:         logger,
		LedgerTool:     cfg.Agent.InvestigationLoop,

		BuiltinAgentOff: !module.on,
		BuiltinAgent:    module.enabled,
	})
	savedAgentTools.registry = toolRegistry

	broker := events.NewBroker(database.Listen, logger, served)
	go broker.Run(ctx)
	stopClaims := startBackground(ctx, "claim listener", claimsService.Run, logger)
	defer stopClaims()
	stopLiveText := startBackground(ctx, "live text listener", liveText.Run, logger)
	defer stopLiveText()
	stopQueuedTurns := startBackground(ctx, "queued chat turns", func(ctx context.Context) { revisionsService.RunQueuedTurns(ctx, served) }, logger)
	defer stopQueuedTurns()

	supervisor, stopAgentRuntime := sidecar.start(ctx, cfg, claimsService, logger)
	defer stopAgentRuntime()
	stopModelLists := startBackground(ctx, "model lists", func(ctx context.Context) { providers.RunLists(ctx, served, modelproviders.ListRefreshEvery) }, logger)
	defer stopModelLists()
	parts, stopExtension, err := startExtension(ctx, set, editionEnv(logger, database, serverID, cfg.PublicURL))
	if err != nil {
		return err
	}
	defer stopExtension()
	jobs := scheduler.New(logger, database, serverMetrics.Scheduler(), serverID)
	jobs.Register(healthJob, time.Hour, scheduler.PerWorkspace(served, healthService.Run))
	jobs.Register("activity_prune", time.Hour, scheduler.PerWorkspace(kept, activity.PruneJob(database, workspaceSettings)))
	jobs.Register("audit_partitions", 24*time.Hour, recorder.PartitionJob())
	jobs.Register("run_event_partitions", 24*time.Hour, runEvents.Job())
	stopAuditExport := registerAuditExport(ctx, jobs, cfg.AuditExport, auditReader, database, auditMetrics, logger)
	defer stopAuditExport()
	jobs.Register("webhook_deliveries_prune", time.Hour, scheduler.PerWorkspace(kept, webhooks.PruneJob(database)))
	jobs.Register("oauth_prune", time.Hour, scheduler.PerWorkspace(kept, mcpauth.PruneJob(database)))
	jobs.Register("oauth_clients_prune", time.Hour, mcpauth.PruneClientsJob(database))
	jobs.Register("login_states_prune", time.Hour, loginstates.PruneJob(database))
	jobs.Register("run_tokens_prune", time.Hour, scheduler.PerWorkspace(kept, claims.PruneJob(database)))
	jobs.Register("agent_workers_prune", time.Hour, claims.PruneWorkersJob(database))
	jobs.Register("agent_requests_sweep", time.Minute, scheduler.PerWorkspace(served, revisionsService.Sweep))
	jobs.Register("saved_agent_budgets", time.Minute, scheduler.PerWorkspace(served, savedAgentsService.EnforceBudgets))
	dispatcher := a2adispatch.New(a2adispatch.Config{
		DB: database, Claims: claimsService, Runs: revisionsService, Agents: savedAgentsService, Finisher: runSessions, Egress: egressClient, Logger: logger,
		PublicURL: cfg.PublicURL, Share: membership.Share,
	})
	defer dispatcher.Close()
	savedAgentsService.A2ATasks = dispatcher
	module.registerA2ADispatch(jobs, served, dispatcher)
	module.registerTriggerJob(jobs, served, savedAgentsService.EvaluateTriggers)
	a2aTasks := a2aRuns{runs: revisionsService, findings: findingsService, base: linkBase, broker: broker, key: keyring, logger: logger}
	module.registerA2APushJob(jobs, served, inbound.Deliver(a2aTasks, a2aPoster{client: egressClient}, time.Now, logger))
	jobs.Register("query_terms_backfill", time.Minute, scheduler.PerWorkspace(served, func(ctx context.Context) error {
		return errors.Join(dashboardsService.BackfillTerms(ctx), observationsService.BackfillTerms(ctx))
	}))
	workspacesService := workspaces.New(database, keyring, logger)
	registerPurge(jobs, cfg.Workspaces, workspacesService)
	if err := registerJobs(jobs, parts.Jobs); err != nil {
		return err
	}
	stopScheduler := startScheduler(ctx, jobs, logger)
	defer stopScheduler()
	healthCtx, stopHealthRuns := context.WithCancel(ctx)
	healthHandler := health.NewHandler(healthCtx, healthService, health.NewRepairs(healthService, revisionsService), jobs)
	startHealthRun = healthHandler.StartRun
	defer func() {
		stopHealthRuns()
		healthHandler.Wait()
	}()

	auditSeeder := auditfolder.New(database, dashboardsService, folderAccess, served, dashprovision.Principal, logger)
	workspacesService.OnCreated(auditSeeder.Seed)
	stopAuditFolder := startInBackground(ctx, auditSeeder.Start)
	defer stopAuditFolder()

	provisioner := dashprovision.NewSet(logger, dashboardsService, folderAccess, database, files.targets, otherFolders(cfg.Workspaces, sets))
	provisionCtx, stopProvisioning := context.WithCancel(ctx)
	provisionDone := make(chan struct{})
	go func() {
		defer close(provisionDone)
		provisioner.Watch(provisionCtx, served)
	}()
	defer func() {
		stopProvisioning()
		<-provisionDone
	}()

	assetsClient := egress.New(outbound, egress.Options{UserAgent: "SlashObserve/" + Version, Logger: logger, CacheTTL: time.Hour, CacheBytes: 64 << 20})

	datasourceAdmin := datasourceadmin.New(datasourceadmin.Deps{
		DB: database, Registry: registry, Slots: slots, Key: keyring,
		Domains: outbound, OutboundLocked: cfg.OutboundDomainsLocked, Access: folderAccess, Served: served, Settings: workspaceSettings, Logger: logger,
	})
	if err := datasourceAdmin.Load(ctx); err != nil {
		return withheld("datasources_load_failed", err)
	}
	stopDatasourceSync := startBackground(ctx, "datasource sync", datasourceAdmin.Run, logger)
	defer stopDatasourceSync()

	grafanaCtx, stopGrafana := context.WithCancel(ctx)
	grafanaService := grafanaconn.New(grafanaCtx, grafanaconn.Deps{
		DB: database, Egress: egressClient, Domains: outbound, Imports: importsService, Access: folderAccess,
		Principals: authService, Served: served, InstanceID: serverID, SecretKey: keyring, Logger: logger,
	})
	grafanaService.Start()
	defer grafanaService.Wait()
	defer stopGrafana()

	stopApprovals := startBackground(ctx, "MCP source approvals", func(ctx context.Context) {
		files.approveListed(ctx, mcpSourcesService, logger)
	}, logger)
	defer stopApprovals()

	stopWorkspaceWatch := watchWorkspaces(ctx, cfg.Workspaces, workspaces.NewWatcher(database, sets, admission{
		db: database, cfg: cfg, lookup: os.LookupEnv, auth: authService, keyring: keyring, registry: registry,
		slots: slots, provisioner: provisioner, mcpSources: mcpSourcesService, providers: providers, settings: workspaceSettings, logger: logger,
	}.admit, authService.WarnPastKeyWalk, logger), logger)
	defer stopWorkspaceWatch()

	webhooksService := webhooks.NewService(webhooks.Deps{
		DB: database, Activity: activityStore, Principals: authService, Domains: outbound, Sender: egressClient, Key: keyring, Logger: logger,
	})
	stopWebhooks := startBackground(ctx, "webhook worker", webhooks.NewWorker(webhooks.WorkerDeps{
		DB: database, Activity: activityStore, Principals: authService, Sender: egressClient, Key: keyring,
		Followers: broker, Served: served, InstanceID: serverID, Logger: logger,
	}).Run, logger)
	defer stopWebhooks()

	oauthServer := mcpauth.New(mcpauth.Config{PublicURL: cfg.PublicURL, Logger: logger, Share: membership.Share, Served: served, Multi: cfg.Workspaces == config.WorkspacesMulti}, database, authService)
	handler, err := newHandler(server.Options{
		Logger:          logger,
		Workspace:       ws,
		Served:          served,
		Multi:           cfg.Workspaces == config.WorkspacesMulti,
		KeyWorkspace:    authService.KeyWorkspace,
		Landing:         authService,
		TrustedProxies:  cfg.TrustedProxies,
		Phase:           phases.Current,
		PublicURL:       cfg.PublicURL,
		Auth:            authService,
		Datasources:     registry,
		DatasourceUsage: dashboardsService,
		API: slices.Concat([]server.Registrar{
			dashboardsService,
			folders.NewHandler(database, folderAccess, logger).SettleSharingWith(accessRequests.SettleFolder).GuardOpeningWith(dashboardsService.Placement().OpeningGuard()),
			accessrequests.NewHandler(accessRequests, logger),
			proposals.NewHandler(proposalsService, folderAccess.RequireDashboard(folders.NeedView), logger),
			imports.NewHandler(importsService, folderAccess),
			grafanaconn.NewHandler(grafanaService, linkBase),
			webhooks.NewHandler(webhooksService, logger),
			secretkeys.NewHandler(keyring, logger),
			schemacheck.NewHandler(schemacheck.New(database, keyring), logger),
			workspacesettings.NewHandler(workspaceSettings, logger),
			repairs.NewHandler(repairs.New(repairs.Deps{DB: database, Access: folderAccess, Revisions: revisionsService, Links: linkBase, Logger: logger})),
			stream.NewHandler(broker, dashboardsService, authService, folderAccess, folderAccess.RequireDashboard(folders.NeedView), logger),
			stream.NewChatHandler(broker, authService, revisionsService, logger),
			activity.NewHandler(activityStore, logger),
			trail.NewHandler(auditReader, authService, logger),
			agentsHandler,
			search.NewHandler(searchService, logger),
			stream.NewActivityHandler(broker, activityStore, authService, logger),
			stream.NewAuditHandler(broker, auditReader, authService, logger),
			conversations.NewThreads(threadsService, asks, sharePreview),
			revisionsService,
			module.modelListRoute(revisions.NewObserveHandler(revisionsService, observeOpts)),
			proxyHandler,
			answers.NewHandler(findingsService, findingURL, logger),
			observations.NewHandler(observationsService, logger, observations.WithPanelChecker(toolRegistry)),
			observations.NewRCAHandler(observationsService, logger),
			savedsearches.NewHandler(savedSearchesService, logger, savedsearches.WithSaveGuard(toolRegistry)),
			studio.NewHandler(savedAgentsService, logger),
			proxyhttp.NewAnswerData(proxyHandler, findingsService),
			proxyhttp.NewObservationData(proxyHandler, observationsService),
			proxyhttp.NewProposalData(proxyHandler, proposalsService),
			users.NewHandler(database, authService, folderAccess, logger),
			scheduler.NewHandler(database, logger),
			outbound,
			prompts.NewHandler(database, logger),
			news.NewHandler(egressClient, logger),
			actions.NewHandler(dashboardsService, egressClient, folderAccess.RequireDashboard(folders.NeedEdit), logger),
			assets.NewHandler(assetsClient, logger),
			annotationsHandler,
			dashprovision.NewHandler(provisioner, logger),
			stars.NewHandler(stars.New(database, folderAccess), folderAccess.RequireDashboard(folders.NeedView), logger),
			viewers.NewHandler(viewersService, folderAccess, logger),
			homedash.NewHandler(homedash.New(database, folderAccess), logger),
			objects.NewHandler(objectKinds, logger),
			publicLinksHandler,
			dashprovision.NewApplyHandler(dashprovision.NewApplier(database, dashboardsService, folderAccess), logger),
			healthHandler,
			module.routes(drafthttp.NewHandler(toolRegistry, logger)),
			drafthttp.NewApplyHandler(toolRegistry, logger),
			discoveryhttp.NewHandler(toolRegistry, logger),
			datasourceadmin.NewHandler(datasourceAdmin, logger),
			inboundmcp.NewHandler(mcpSourcesService, logger),
			module.routes(modelproviders.NewHandler(providers, logger)),
			tailhttp.NewHandler(registry, proxyRunner, authService, logger),
			signals.NewHandler(signalsService, logger),
			pins.NewHandler(pins.New(database, folderAccess), logger),
			oauthServer,
		}, installAdminAPI(cfg.Workspaces,
			workspaces.NewHandler(workspacesService, authService, database, logger),
			trail.NewInstallHandler(trail.NewInstallReader(database, logger), logger))),
		Public:          []server.PublicRegistrar{publicLinksHandler, proxyhttp.NewPublicData(proxyHandler, publicLinks)},
		PublicWorkspace: publicLinksHandler.InLinkWorkspace,
		Mounts: slices.Concat([]server.Mount{{
			Path:        "/mcp",
			InWorkspace: true,
			Handler: mcp.NewHandler(toolRegistry, mcpCredentials{keys: authService, runs: claimsService, oauth: oauthServer, supervisor: supervisor}, mcp.Options{
				PublicURL: cfg.PublicURL, ResourceMetadataURL: oauthServer.ResourceMetadataURL, Version: Version, Logger: logger, Runs: runSessions, PanelApp: mcp.BuiltPanel(),
			}),
		}}, module.pushMounts(ctx, dispatcher, served), oauthMounts(oauthServer), metricsMounts(cfg.Metrics, serverMetrics), a2aMounts(cfg.PublicURL.String(), module,
			a2aTasks,
			a2aCallers{keys: authService, oauth: oauthServer}, logger)),
		Redirects:     server.Redirects{GrafanaDashboard: grafanaService.DashboardRedirect(authService.RequestPrincipal)},
		Metrics:       serverMetrics.HTTP(),
		Audit:         recorder,
		ContractCheck: cfg.APIContractCheck,
		Readiness: []server.Check{
			{Name: "database", Run: database.Ping},
			{Name: "migrations", Run: database.CheckMigrations},
		},
		ReadyDetails: readyDetails,
	}, parts)
	if err != nil {
		return err
	}
	return serveRecorded(ctx, logger, phases, cfg.HTTPAddr, serverID, handler, broker.Close)
}

func readableDatasourceNames(registry *datasource.Registry) answers.DatasourceNames {
	return func(ctx context.Context, by auth.Principal) map[string]string {
		names := map[string]string{}
		for _, in := range registry.Visible(datasource.WithAccess(ctx, datasource.Access{By: by})) {
			names[in.UID] = in.Name
		}
		return names
	}
}

func savedFindingURL(base links.Base) func(context.Context, answers.Answer) string {
	return func(ctx context.Context, f answers.Answer) string {
		if !f.Saved() {
			return ""
		}
		return links.Observation(base.For(ctx), f.ObservationID)
	}
}

func findingOfRequest(service *answers.Service, findingURL func(ctx context.Context, f answers.Answer) string) func(context.Context, auth.Principal, pgtype.UUID) (json.RawMessage, bool, error) {
	return func(ctx context.Context, by auth.Principal, requestID pgtype.UUID) (json.RawMessage, bool, error) {
		f, found, err := service.ForRequest(ctx, by, requestID)
		if err != nil || !found {
			return nil, found, err
		}
		raw, err := json.Marshal(answers.JSONOf(f, findingURL(ctx, f)))
		return raw, err == nil, err
	}
}

type threadAnswers struct {
	findings *answers.Service
	runs     *revisions.Service
	url      func(ctx context.Context, f answers.Answer) string
}

func (a threadAnswers) RunAnswer(ctx context.Context, by auth.Principal, run pgtype.UUID) (conversations.Answer, bool, error) {
	f, found, err := a.findings.ForRequest(ctx, by, run)
	if err != nil || !found {
		return conversations.Answer{}, false, err
	}
	answer, err := answerOf(run, f, by, a.url(ctx, f))
	if err != nil {
		return conversations.Answer{}, false, err
	}
	summary, found, err := a.runs.RunSummary(ctx, run, by)
	if err != nil {
		return conversations.Answer{}, false, err
	}
	if found {
		answer.Run = &summary
	}
	return answer, true, nil
}

func answerOf(run pgtype.UUID, f answers.Answer, by auth.Principal, url string) (conversations.Answer, error) {
	raw, err := json.Marshal(answers.JSONOf(f, url))
	if err != nil {
		return conversations.Answer{}, err
	}
	return conversations.Answer{
		RunID:           run.String(),
		FindingID:       f.ID,
		Title:           f.Title,
		Markdown:        f.Markdown,
		EvidencePanels:  len(f.Evidence),
		SuggestedChange: f.SuggestedChange,
		ObservationID:   f.ObservationID,
		CanSave:         f.SavableBy(by),
		Finding:         raw,
	}, nil
}

func saveAnswerOf(service *answers.Service) revisions.AnswerSaver {
	return func(ctx context.Context, by auth.Principal, requestID pgtype.UUID) (revisions.SavedAnswer, error) {
		f, outcome, err := service.SaveAsObservation(ctx, by, requestID)
		if err != nil {
			return revisions.SavedAnswer{}, saveAnswerError(err)
		}
		return revisions.SavedAnswer{ObservationID: f.ObservationID, Outcome: string(outcome)}, nil
	}
}

func saveAnswerError(err error) error {
	switch {
	case errors.Is(err, answers.ErrNotFound):
		return revisions.ErrNoAnswer
	case errors.Is(err, answers.ErrRequesterOnly):
		return revisions.ErrNotRequester
	}
	return err
}

func previewShareOf(service *conversations.Service, source *answers.Service) conversations.SharePreviewer {
	return func(ctx context.Context, by auth.Principal, in conversations.ShareInput) (json.RawMessage, error) {
		preview, err := service.PreviewShare(ctx, by, in)
		if err != nil {
			return nil, err
		}
		f, err := source.Get(ctx, by, preview.FindingID)
		if errors.Is(err, answers.ErrNotFound) {
			return nil, conversations.ErrNoAnswer
		}
		if err != nil {
			return nil, err
		}
		parts := answers.SharePreview{RunID: in.RunID.String(), Question: preview.Question, Datasources: map[string][]string{}, Target: shareTargetJSON(preview)}
		for _, panel := range f.Evidence {
			raw, err := json.Marshal(panel)
			if err != nil {
				return nil, fmt.Errorf("encode evidence panel: %w", err)
			}
			if parts.Datasources[panel.ID], err = placement.PanelRefs(raw, nil); err != nil {
				return nil, err
			}
		}
		if r := preview.Restricted; r != nil {
			parts.Restricted = &answers.ShareRestriction{RunRead: r.RunRead, Datasources: r.Datasources, Evidence: r.Evidence, Refused: r.Refused, ReadersWithoutAccess: r.ReadersWithoutAccess}
		}
		return json.Marshal(answers.SharePreviewJSONOf(f, parts))
	}
}

func shareTargetJSON(p conversations.SharePreview) answers.ShareTargetJSON {
	out := answers.ShareTargetJSON{Kind: string(p.Target.Kind), ID: p.Target.ID.String(), NewThread: !p.ThreadID.Valid, OnThePage: p.OnThePage}
	if p.ThreadID.Valid {
		id := p.ThreadID.String()
		out.ThreadID = &id
	}
	return out
}

type buildStore struct {
	service *dashboards.Service
}

func (b buildStore) ViewBuild(ctx context.Context, by auth.Principal, requestID pgtype.UUID) (revisions.BuildView, error) {
	build, err := b.service.ViewBuild(ctx, by, requestID)
	if err != nil {
		return revisions.BuildView{}, revisionsBuildError(err)
	}
	raw, err := json.Marshal(build.Spec)
	if err != nil {
		return revisions.BuildView{}, fmt.Errorf("marshal build spec: %w", err)
	}
	progress := build.Progress()
	view := revisions.BuildView{
		RequestID:     build.RequestID.String(),
		Saves:         build.Saves,
		PlannedPanels: progress.PlannedPanels,
		Panels:        progress.Panels,
		Spec:          raw,
		UpdatedAt:     httpapi.FormatTime(build.UpdatedAt),
	}
	if build.DashboardID.Valid {
		view.DashboardID, view.BaseVersion = build.DashboardID.String(), build.BaseVersion
	}
	return view, nil
}

func (b buildStore) SaveStoppedBuild(ctx context.Context, by auth.Principal, requestID pgtype.UUID) (revisions.SavedBuild, error) {
	dash, ver, replayed, err := b.service.SaveStoppedBuild(ctx, by, requestID)
	if err != nil {
		return revisions.SavedBuild{}, revisionsBuildError(err)
	}
	return revisions.SavedBuild{DashboardID: dash.ID, Version: ver.Number, Replayed: replayed}, nil
}

type savedAgentTools struct{ registry *tools.Registry }

func (t *savedAgentTools) Check(ctx context.Context, owner auth.Principal, names []string) error {
	return t.registry.CheckAllowlist(ctx, owner, names)
}

func (t *savedAgentTools) Allowable(ctx context.Context, owner auth.Principal) []studio.ToolInfo {
	found := t.registry.AllowableTools(ctx, owner)
	out := make([]studio.ToolInfo, len(found))
	for i, f := range found {
		out[i] = studio.ToolInfo{Name: f.Name, Description: f.Description}
	}
	return out
}

type contextMentionables struct {
	service *conversations.Service
}

func (m contextMentionables) Person(ctx context.Context, by auth.Principal, user pgtype.UUID, on revisions.ContextSubject) (string, bool, error) {
	return m.service.ReadablePerson(ctx, by, user, on)
}

func (m contextMentionables) Agent(ctx context.Context, by auth.Principal, id string) (string, bool, error) {
	return m.service.ReadableAgent(ctx, by, id)
}

type runObservations struct {
	service *observations.Service
}

func (r runObservations) OpenForRun(ctx context.Context, q *dbsqlc.Queries, in revisions.RunObservationOpen) (pgtype.UUID, error) {
	id, err := r.service.OpenForRun(ctx, q, observations.RunOpen{Run: in.Run, By: in.By, ObservationID: in.ObservationID, Strict: in.Strict})
	return id, openObservationError(err)
}

func openObservationError(err error) error {
	if errors.Is(err, observations.ErrNotFound) {
		return revisions.ErrObservationNotFound
	}
	return err
}

func revisionsBuildError(err error) error {
	var conflict *dashboards.ConflictError
	switch {
	case errors.As(err, &conflict):
		return &revisions.BuildConflictError{Latest: conflict.Latest}
	case errors.Is(err, dashboards.ErrNoBuild):
		return revisions.ErrNoBuild
	case errors.Is(err, dashboards.ErrBuildNotFound):
		return revisions.ErrBuildNotFound
	case errors.Is(err, dashboards.ErrBuildEmpty):
		return revisions.ErrBuildEmpty
	case errors.Is(err, dashboards.ErrBuildNotSavable):
		return revisions.ErrBuildNotSavable
	case errors.Is(err, dashboards.ErrNotFound):
		return revisions.ErrDashboardNotFound
	}
	return err
}

func (m mcpCredentials) Authenticate(ctx context.Context, header string) (mcp.Credential, bool, error) {
	if cred, ok, claimed := m.observeAgent(ctx, header); claimed {
		return cred, ok, nil
	}
	if p, ok, err := m.keys.BearerPrincipal(ctx, header); err != nil || ok {
		cred := mcp.Credential{Principal: p}
		if ok && p.Kind == auth.KindServiceAccount {
			cred.Claimer = &claims.Claimer{Kind: revisions.AssignServiceAccount, ID: p.ID}
		}
		return cred, ok, err
	}
	if run, ok, err := m.runs.Authenticate(ctx, header); err != nil || ok {
		return mcp.Credential{Principal: run.Request.RequestedBy, Run: &run.Request, Agent: run.Agent, Mode: run.Mode, Workspace: &run.Workspace}, ok, err
	}
	access, ok, err := m.oauth.Authenticate(ctx, header)
	if err != nil || !ok {
		return mcp.Credential{}, ok, err
	}
	claimer := &claims.Claimer{Kind: revisions.AssignGrant, ID: access.GrantID, Person: access.Principal.ID, Client: access.Client}
	return mcp.Credential{Principal: access.Principal, OAuth: true, Client: access.Client, Claimer: claimer, Mode: access.Mode, Workspace: &access.Workspace}, true, nil
}

func oauthMounts(oauthServer *mcpauth.Server) []server.Mount {
	paths := oauthServer.Paths()
	mounts := make([]server.Mount, len(paths))
	for i, path := range paths {
		mounts[i] = server.Mount{Path: path, Handler: oauthServer}
	}
	return mounts
}

func metricsMounts(enabled bool, registry *metrics.Registry) []server.Mount {
	if !enabled {
		return nil
	}
	return []server.Mount{{Path: "/metrics", Handler: registry.Handler()}}
}

func configuredModel(llm config.LLM) (provider, model string, ok bool) {
	if llm.Provider == "" {
		return "", "", false
	}
	return llm.Provider, cmp.Or(llm.Model, llm.Provider), true
}

func checkModel(cfg config.Config, logger *slog.Logger) (bool, error) {
	provider, model, ok := configuredModel(cfg.LLM)
	if !ok {
		logger.Info("no llm provider configured; the agent is off")
		return false, nil
	}
	logger.Info("llm provider configured", slog.String("provider", provider), slog.String("model", model))
	for _, name := range append([]string{model}, cfg.LLM.Models...) {
		if err := requirePricedModel(cfg, name); err != nil {
			return false, described("invalid_config", err)
		}
	}
	return true, nil
}

func requirePricedModel(cfg config.Config, model string) error {
	setting := ""
	switch {
	case cfg.Workspace.AgentRunMaxCostUSD > 0:
		setting = "SLASHOBSERVE_AGENT_RUN_MAX_COST_USD"
	case cfg.Workspace.AgentDailyMaxCostUSD > 0:
		setting = "SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD"
	}
	if model == "" || setting == "" {
		return nil
	}
	if price, ok := cfg.LLM.Prices.Lookup(model); !ok || !price.Complete() {
		return fmt.Errorf("%s is set but model %q has no price for every token class; add it to SLASHOBSERVE_LLM_PRICES_FILE", setting, model)
	}
	return nil
}

func warnOptInLogging(logger *slog.Logger, cfg config.Config) {
	if cfg.LLM.LogProviderErrors {
		logger.Warn("provider error messages are logged; a provider can echo prompt text in them")
	}
}

func withBuiltInAgent(cfg config.LLM, models catalogue.Source, observe revisions.ObserveOptions, opts []revisions.Option, capability func(context.Context) bool) (revisions.ObserveOptions, []revisions.Option) {
	provider, model, ok := configuredModel(cfg)
	if !ok {
		return observe, opts
	}
	observe.Provider, observe.Model = provider, model
	observe.Effort = reportedEffort(cfg)
	return observe, append(opts, revisions.WithBuiltInAgentWhen(capability), revisions.WithCatalogue(models))
}

func environmentList(llm config.LLM) listing.Request {
	if llm.Provider != config.LLMProviderAnthropic && llm.Provider != config.LLMProviderOpenAI {
		return listing.Request{}
	}
	req := listing.Request{Provider: llm.Provider, APIKey: llm.APIKey.Reveal()}
	if llm.BaseURL != nil {
		req.BaseURL = llm.BaseURL.String()
	}
	return req
}

func catalogueOf(llm config.LLM) catalogue.Input {
	defaultEffort := llm.Effort
	if llm.Provider == config.LLMProviderAnthropic {
		defaultEffort = cmp.Or(llm.Effort, "medium")
	}
	_, model, _ := configuredModel(llm)
	models := llm.Models
	if len(models) == 0 {
		models = []string{model}
	}
	return catalogue.Input{
		Provider:       llm.Provider,
		Models:         models,
		Efforts:        config.LLMEfforts(llm.Provider),
		Effort:         defaultEffort,
		QuestionEffort: llm.QuestionEffort,
		Prices:         llm.Prices,
	}
}

func chosenModel(resolve func(context.Context, *string, *string) (catalogue.Choice, error)) func(context.Context, *string, *string) (string, error) {
	return func(ctx context.Context, model, effort *string) (string, error) {
		choice, err := resolve(ctx, model, effort)
		return choice.Model, err
	}
}

func pricedBy(models catalogue.Source) func(context.Context, *string) (bool, error) {
	return func(ctx context.Context, model *string) (bool, error) {
		available, err := models.For(ctx)
		return available.Priced(model), err
	}
}

func hostOf(u *url.URL) string {
	if u == nil {
		return ""
	}
	return u.Hostname()
}

func reportedEffort(llm config.LLM) string {
	if llm.Provider == config.LLMProviderAnthropic {
		return cmp.Or(llm.Effort, "medium")
	}

	return ""
}

func seedSettings(ctx context.Context, settings *workspacesettings.Store, kept *workspace.Served) error {
	for _, w := range kept.All() {
		if err := settings.SeedFromEnvironment(workspace.With(ctx, w)); err != nil {
			return err
		}
	}
	return nil
}

type bootWorkspaces struct {
	first workspace.Workspace
	sets  workspaces.Sets
}

func prepareDatabase(ctx context.Context, database *db.DB, settings *workspacesettings.Store, cfg config.Config, logger *slog.Logger, phases *server.Phases) ([]db.AppliedMigration, bootWorkspaces, error) {
	phases.Enter(server.PhaseMigrating)
	applied, err := database.Migrate(ctx)
	if err != nil {
		return applied, bootWorkspaces{}, migrationExit(err)
	}
	ws, err := checkDatabase(ctx, database.Queries(), cfg.Datasources, logger)
	if err != nil {
		return applied, bootWorkspaces{}, err
	}
	if err := refuseOtherWorkspaces(ctx, database.Queries(), cfg.Workspaces); err != nil {
		return applied, bootWorkspaces{}, err
	}
	sets, err := servedAtBoot(workspace.With(ctx, ws), database.Queries(), ws, cfg.Workspaces)
	if err != nil {
		return applied, bootWorkspaces{}, err
	}
	if err := seedSettings(ctx, settings, sets.Kept); err != nil {
		return applied, bootWorkspaces{}, withheld("workspace_settings_failed", err)
	}
	phases.Enter(server.PhaseProvisioning)
	return applied, bootWorkspaces{first: ws, sets: sets}, nil
}

func resealStoredSecrets(ctx context.Context, keyring *secretkeys.Keyring, served *workspace.Served, logger *slog.Logger) error {
	for _, w := range served.All() {
		wctx := workspace.With(ctx, w)
		if err := keyring.Ensure(wctx); err != nil {
			return withheld("secret_keys_failed", err)
		}
		done, err := keyring.Reseal(wctx)
		if err != nil {
			return withheld("secret_keys_failed", err)
		}
		if done.Unreadable > 0 {
			logger.WarnContext(wctx, "stored secrets cannot be read with SLASHOBSERVE_SECRET_KEY and were left as they are", slog.Int("count", done.Unreadable))
		}
	}
	return nil
}

const unreadableListed = 5

func verifyDatasourceSecrets(ctx context.Context, keyring *secretkeys.Keyring, served *workspace.Served) error {
	for _, w := range served.All() {
		unreadable, err := keyring.UnreadableDatasourceSecrets(workspace.With(ctx, w))
		if err != nil {
			return withheld("secret_keys_failed", err)
		}
		if len(unreadable) == 0 {
			continue
		}
		listed := make([]string, 0, unreadableListed)
		for _, u := range unreadable[:min(len(unreadable), unreadableListed)] {
			listed = append(listed, u.String())
		}
		return described("sealed_secrets_unreadable", fmt.Errorf("workspace %s holds %d datasource secrets that SLASHOBSERVE_SECRET_KEY cannot open, such as %s; start with the key the install was sealed with", w.ID, len(unreadable), strings.Join(listed, ", ")))
	}
	return nil
}

func recordAppliedBeforeExit(ctx context.Context, logger *slog.Logger, recorder *audit.Recorder, applied []db.AppliedMigration, exit error) error {
	if len(applied) > 0 {
		prepareAuditPartitions(ctx, recorder, logger)
		recordMigrations(ctx, logger, applied)
	}
	return exit
}

func prepareAuditPartitions(ctx context.Context, recorder *audit.Recorder, logger *slog.Logger) {
	if err := recorder.PartitionJob()(ctx); err != nil {
		logger.Warn("audit partitions not prepared", logattrs.Failure("audit_partitions_failed", err)...)
	}
}

func prepareRunEventPartitions(ctx context.Context, partitions *runevents.Partitions, logger *slog.Logger) {
	if err := partitions.Job()(ctx); err != nil {
		logger.Warn("run event partitions not prepared", logattrs.Failure("run_event_partitions_failed", err)...)
	}
}

func poolFloor(workers int) int { return 2*workers + 8 }

func registerAuditExport(ctx context.Context, jobs *scheduler.Scheduler, export config.AuditExport, reader *trail.Reader, database *db.DB, m metrics.Audit, logger *slog.Logger) func() {
	if export.Endpoint == nil {
		return func() {}
	}
	cursor := auditexport.NewCursor(database)
	sender := auditexport.NewSender(export.Endpoint, export.Headers)
	exporter := auditexport.New(reader, cursor, sender.Send, m, logger)
	jobs.Register(auditexport.JobName, auditexport.JobEvery, exporter.Run)
	return startBackground(ctx, "audit export lag", auditexport.NewLagWatcher(cursor, m, logger).Run, logger)
}

func startScheduler(ctx context.Context, jobs *scheduler.Scheduler, logger *slog.Logger) func() {
	schedulerCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		jobs.Run(schedulerCtx)
	}()
	return func() {
		cancel()
		select {
		case <-done:
		case <-time.After(shutdownTimeout):
			logger.Warn("scheduled jobs did not stop in time")
		}
	}
}

func startBackground(ctx context.Context, name string, run func(context.Context), logger *slog.Logger) func() {
	loopCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		run(loopCtx)
	}()
	return func() {
		cancel()
		select {
		case <-done:
		case <-time.After(shutdownTimeout):
			logger.Warn("background loop did not stop in time", slog.String("loop", name))
		}
	}
}

func maxConcurrentQueries(datasources []config.Datasource) map[string]int {
	totals := make(map[string]int, len(datasources))
	for _, ds := range datasources {
		totals[ds.UID] = ds.MaxConcurrentQueries
	}
	return totals
}

func startInBackground(ctx context.Context, work func(context.Context)) func() {
	workCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		work(workCtx)
	}()
	return func() {
		stop()
		<-done
	}
}

func addAuditDatasource(registry *datasource.Registry, slots *queryproxy.Slots, reader *trail.Reader, logger *slog.Logger) error {
	in, err := auditsource.Instance(reader, logger)
	if err != nil {
		return err
	}
	if err := registry.AddBuiltIn(in); err != nil {
		return fmt.Errorf("the audit datasource needs the uid %q, which the datasources file already uses: %w", auditsource.UID, err)
	}
	slots.SetOwnedTotal(auditsource.UID, auditsource.MaxConcurrentQueries)
	return nil
}

func slotUsage(slots *queryproxy.Slots) []metrics.SlotUsage {
	var out []metrics.SlotUsage
	for _, u := range slots.UsageOfEveryWorkspace() {
		if u.Datasource != auditsource.UID {
			out = append(out, metrics.SlotUsage{Datasource: u.Datasource, InUse: u.InUse, Limit: u.Limit})
		}
	}
	return out
}

func startFleet(ctx context.Context, membership *fleet.Membership, logger *slog.Logger) func() {
	fleetCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		membership.Run(fleetCtx)
	}()
	return func() {
		cancel()
		select {
		case <-done:
		case <-time.After(shutdownTimeout):
			logger.Warn("server heartbeat did not stop in time")
		}
	}
}

func instanceID() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "server"
	}
	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	return host + "-" + hex.EncodeToString(suffix)
}

func newLogger(cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	if cfg.LogFormat == config.LogFormatText {
		return slog.New(workspace.LogHandler(slog.NewTextHandler(os.Stderr, opts)))
	}
	return slog.New(workspace.LogHandler(slog.NewJSONHandler(os.Stderr, opts)))
}

func serve(ctx context.Context, logger *slog.Logger, phases *server.Phases, listener net.Listener, handler http.Handler, onShutdown ...func()) error {
	requests, cutRequests := context.WithCancel(context.Background())
	defer cutRequests()
	// WriteTimeout is deliberately unset: a write deadline would cut SSE streams.
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
		BaseContext:       func(net.Listener) context.Context { return requests },
	}
	for _, f := range onShutdown {
		srv.RegisterOnShutdown(f)
	}
	phases.Enter(server.PhaseReady, slog.String("addr", listener.Addr().String()))
	serveErr := make(chan error, 1)
	go func() {
		if err := srv.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serveErr <- err
		}
	}()

	select {
	case err := <-serveErr:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	phases.Enter(server.PhaseStopping, slog.Duration("timeout", shutdownTimeout))
	return shutdown(srv, cutRequests, drainPeriod, requestsCutAfter, shutdownTimeout)
}

func shutdown(srv *http.Server, cutRequests context.CancelFunc, drain, cutAfter, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cut := time.AfterFunc(cutAfter, cutRequests)
	defer cut.Stop()
	time.Sleep(drain)
	return srv.Shutdown(ctx)
}

func agentChatPlace(agents *studio.Service, places *observations.Service) conversations.AgentChatReader {
	return func(ctx context.Context, by auth.Principal, agent pgtype.UUID) (conversations.Place, error) {
		found, err := agents.Get(ctx, by, agent)
		if errors.Is(err, studio.ErrNotFound) {
			return conversations.Place{}, conversations.ErrNotFound
		}
		if err != nil {
			return conversations.Place{}, err
		}
		observation, err := db.ParseUUID(found.ObservationID)
		if err != nil {
			return conversations.Place{}, nil
		}
		placement, err := places.Access(ctx, by, observation)
		if err != nil {
			return conversations.Place{}, nil
		}
		return conversations.Place{Folder: placement.Folder.String(), AdminsOnly: placement.AdminsOnly}, nil
	}
}
