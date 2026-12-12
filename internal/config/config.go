package config

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/egress/domains"
	"github.com/slashobserve/slashobserve/internal/llm/pricing"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

type LogFormat string

const (
	groundingOff     = "off"
	groundingEnforce = "enforce"

	defaultInvestigationCallsMax = 40
)

const (
	LogFormatJSON LogFormat = "json"
	LogFormatText LogFormat = "text"
)

type WorkspacesMode string

const (
	WorkspacesSingle WorkspacesMode = "single"
	WorkspacesMulti  WorkspacesMode = "multi"
)

const ipv4InIPv6Bits = 96

const (
	defaultActivityRetention = 4320 * time.Hour
	minActivityRetention     = 24 * time.Hour
	maxActivityRetention     = 87600 * time.Hour

	defaultAuditRetention = 8760 * time.Hour
	minAuditRetention     = 24 * time.Hour
	maxAuditRetention     = 87600 * time.Hour
)

const (
	defaultHTTPAddr   = ":8080"
	defaultSessionTTL = 168 * time.Hour
	defaultCLITTL     = 12 * time.Hour
	minSessionTTL     = 5 * time.Minute
	maxSessionTTL     = 720 * time.Hour
	maxProviderName   = 64
	allowAnyDomain    = "*"

	outboundDomainsNone = "none"
	MaxOutboundDomains  = 100

	maxAdminEmails    = 100
	maxGroupRoles     = 100
	maxGroupNameBytes = 256

	LLMProviderAnthropic = "anthropic"
	LLMProviderOpenAI    = "openai"
	LLMProviderReplay    = "replay"

	defaultLLMModel          = "claude-sonnet-5-5"
	defaultLLMMaxTokens      = 16000
	maxLLMModels             = 20
	maxLLMModelBytes         = 200
	minLLMMaxTokens          = 1024
	maxLLMMaxTokens          = 64000
	defaultLLMRequestTimeout = 10 * time.Minute
	minLLMRequestTimeout     = 10 * time.Second
	maxLLMRequestTimeout     = 60 * time.Minute
	defaultLLMIdleTimeout    = 180 * time.Second
	minLLMIdleTimeout        = 10 * time.Second
	maxLLMIdleTimeout        = 60 * time.Minute

	defaultAgentRunTimeout = 0
	minAgentRunTimeout     = time.Minute

	minAgentSessionRenewKiB = 32
	maxAgentSessionRenewKiB = 4096
	maxAgentRunCostUSD      = 10000
	maxAgentDailyCostUSD    = 1000000
	minAgentRunModelCalls   = 20
	maxAgentRunModelCalls   = 2000

	defaultAgentWorkers = 8
	minAgentWorkers     = 1
	maxAgentWorkers     = 64

	minAgentInvestigationCalls = 6
	maxAgentInvestigationCalls = 60

	minSecretKeyBytes = 32
)

var instanceRoles = []string{"admin", "editor", "commenter", "viewer"}

const DefaultQuestionEffort = "high"

var llmEfforts = map[string][]string{
	LLMProviderAnthropic: {"low", "medium", "high", "xhigh", "max"},
	LLMProviderOpenAI:    {"none", "minimal", "low", "medium", "high", "xhigh"},
}

func LLMEfforts(provider string) []string {
	if provider == LLMProviderReplay {
		provider = LLMProviderAnthropic
	}
	return slices.Clone(llmEfforts[provider])
}

var emailDomainPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

const (
	envHTTPAddr          = "SLASHOBSERVE_HTTP_ADDR"
	envDatabaseURL       = "SLASHOBSERVE_DATABASE_URL"
	envDatabaseDirectURL = "SLASHOBSERVE_DATABASE_DIRECT_URL"
	envLogLevel          = "SLASHOBSERVE_LOG_LEVEL"
	envLogFormat         = "SLASHOBSERVE_LOG_FORMAT"

	envPublicURL          = "SLASHOBSERVE_PUBLIC_URL"
	envOIDCIssuerURL      = "SLASHOBSERVE_OIDC_ISSUER_URL"
	envOIDCInternalURL    = "SLASHOBSERVE_OIDC_INTERNAL_URL"
	envOIDCClientID       = "SLASHOBSERVE_OIDC_CLIENT_ID"
	envOIDCClientSecret   = "SLASHOBSERVE_OIDC_CLIENT_SECRET"
	envSessionTTL         = "SLASHOBSERVE_SESSION_TTL"
	envCLISessionTTL      = "SLASHOBSERVE_CLI_SESSION_TTL"
	envActivityRetention  = "SLASHOBSERVE_ACTIVITY_RETENTION"
	envAuditRetention     = "SLASHOBSERVE_AUDIT_RETENTION"
	envAuditOTLPEndpoint  = "SLASHOBSERVE_AUDIT_OTLP_ENDPOINT"
	envAuditOTLPHeaders   = "SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE"
	envAllowedEmailDomain = "SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS"
	envAuthProviderName   = "SLASHOBSERVE_AUTH_PROVIDER_NAME"

	envDatasourcesFile = "SLASHOBSERVE_DATASOURCES_FILE"

	envServiceAccountsFile = "SLASHOBSERVE_SERVICE_ACCOUNTS_FILE"

	envMCPSourcesFile     = "SLASHOBSERVE_MCP_SOURCES_FILE"
	envModelProvidersFile = "SLASHOBSERVE_MODEL_PROVIDERS_FILE"

	envAPIContractCheck = "SLASHOBSERVE_API_CONTRACT_CHECK"

	envOutboundDomains = "SLASHOBSERVE_OUTBOUND_DOMAINS"

	envTrustedProxies = "SLASHOBSERVE_TRUSTED_PROXIES"

	envAdminEmails    = "SLASHOBSERVE_ADMIN_EMAILS"
	envOIDCGroupRoles = "SLASHOBSERVE_OIDC_GROUP_ROLES"

	envLLMProvider       = "SLASHOBSERVE_LLM_PROVIDER"
	envLLMModel          = "SLASHOBSERVE_LLM_MODEL"
	envLLMModels         = "SLASHOBSERVE_LLM_MODELS"
	envLLMAPIKey         = "SLASHOBSERVE_LLM_API_KEY"      //nolint:gosec // an environment variable name, not a credential
	envLLMAPIKeyFile     = "SLASHOBSERVE_LLM_API_KEY_FILE" //nolint:gosec // an environment variable name, not a credential
	envLLMBaseURL        = "SLASHOBSERVE_LLM_BASE_URL"
	envLLMEffort         = "SLASHOBSERVE_LLM_EFFORT"
	envLLMMaxTokens      = "SLASHOBSERVE_LLM_MAX_TOKENS" //nolint:gosec // an environment variable name, not a credential
	envLLMRequestTimeout = "SLASHOBSERVE_LLM_REQUEST_TIMEOUT"
	envLLMIdleTimeout    = "SLASHOBSERVE_LLM_IDLE_TIMEOUT"
	envLLMReplayDir      = "SLASHOBSERVE_LLM_REPLAY_DIR"

	envLLMLogProviderErrors = "SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS"
	envLLMPricesFile        = "SLASHOBSERVE_LLM_PRICES_FILE"

	envAgentRunTimeout         = "SLASHOBSERVE_AGENT_RUN_TIMEOUT"
	envAgentSessionRenewKiB    = "SLASHOBSERVE_AGENT_SESSION_RENEW_KIB"
	envAgentWorkers            = "SLASHOBSERVE_AGENT_WORKERS"
	envAgentInvestigationCalls = "SLASHOBSERVE_AGENT_INVESTIGATION_CALLS"
	envAgentInvestigationLoop  = "SLASHOBSERVE_AGENT_INVESTIGATION_LOOP"
	envAgentInvestigationMax   = "SLASHOBSERVE_AGENT_INVESTIGATION_CALLS_MAX"
	envAgentFindingGrounding   = "SLASHOBSERVE_AGENT_FINDING_GROUNDING"
	envAgentInvestigationBrief = "SLASHOBSERVE_AGENT_INVESTIGATION_BRIEF"
	envAgentRunMaxCostUSD      = "SLASHOBSERVE_AGENT_RUN_MAX_COST_USD"
	envAgentDailyMaxCostUSD    = "SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD"
	envAgentRunMaxModelCalls   = "SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS"
	envAgentCodeMode           = "SLASHOBSERVE_AGENT_CODE_MODE"

	envPrivateChatConnectedAgents = "SLASHOBSERVE_PRIVATE_CHAT_CONNECTED_AGENTS"
	envPrivateChatServiceAccounts = "SLASHOBSERVE_PRIVATE_CHAT_SERVICE_ACCOUNTS"
	envPrivateChatA2AAgents       = "SLASHOBSERVE_PRIVATE_CHAT_A2A_AGENTS"

	envWorkspaces   = "SLASHOBSERVE_WORKSPACES"
	envBuiltinAgent = "SLASHOBSERVE_BUILTIN_AGENT"

	envProvisionDir  = "SLASHOBSERVE_PROVISION_DIR"
	envMetrics       = "SLASHOBSERVE_METRICS"
	envBackfillCheck = "SLASHOBSERVE_BACKFILL_CHECK"
	envSecretKey     = "SLASHOBSERVE_SECRET_KEY"
)

var serverEnvNames = []string{
	envHTTPAddr, envDatabaseURL, envDatabaseDirectURL, envLogLevel, envLogFormat,
	envPublicURL, envOIDCIssuerURL, envOIDCInternalURL, envOIDCClientID, envOIDCClientSecret,
	envSessionTTL, envCLISessionTTL, envActivityRetention, envAuditRetention, envAuditOTLPEndpoint, envAuditOTLPHeaders, envAllowedEmailDomain, envAuthProviderName, envDatasourcesFile, envAPIContractCheck, envOutboundDomains, envTrustedProxies,
	envAdminEmails, envOIDCGroupRoles,
	envLLMProvider, envLLMModel, envLLMModels, envLLMAPIKey, envLLMAPIKeyFile, envLLMBaseURL,
	envLLMEffort, envLLMMaxTokens, envLLMRequestTimeout, envLLMIdleTimeout, envLLMReplayDir,
	envLLMLogProviderErrors, envLLMPricesFile, envAgentRunTimeout, envAgentRunMaxCostUSD, envAgentDailyMaxCostUSD, envAgentRunMaxModelCalls, envAgentSessionRenewKiB, envAgentWorkers, envAgentInvestigationCalls, envAgentInvestigationLoop, envAgentInvestigationMax, envAgentFindingGrounding, envAgentInvestigationBrief, envAgentCodeMode,
	envPrivateChatConnectedAgents, envPrivateChatServiceAccounts, envPrivateChatA2AAgents,
	envProvisionDir, envMetrics, envBackfillCheck, envSecretKey, envServiceAccountsFile, envMCPSourcesFile, envModelProvidersFile, envWorkspaces, envBuiltinAgent,
}

type GroupRoleSetting struct {
	Group     string
	Role      string
	Workspace string
}

type LLM struct {
	Provider       string
	Model          string
	Models         []string
	APIKey         datasource.Secret
	BaseURL        *url.URL
	Effort         string
	QuestionEffort string
	MaxTokens      int
	RequestTimeout time.Duration
	IdleTimeout    time.Duration
	ReplayDir      string
	Prices         pricing.Table

	LogProviderErrors bool
}

type Agent struct {
	SessionRenewBytes  int
	Workers            int
	InvestigationCalls int
	InvestigationLoop  bool

	InvestigationCallsMax int
	FindingGrounding      string
	InvestigationBrief    bool
	CodeMode              bool
}

type Config struct {
	HTTPAddr          string
	DatabaseURL       string
	DatabaseDirectURL string
	LogLevel          slog.Level
	LogFormat         LogFormat

	PublicURL           *url.URL
	BrowserSignIn       bool
	OIDCIssuerURL       string
	OIDCInternalURL     *url.URL
	OIDCClientID        string
	OIDCClientSecret    datasource.Secret
	SessionTTL          time.Duration
	CLISessionTTL       time.Duration
	AuditRetention      time.Duration
	AuditExport         AuditExport
	AllowedEmailDomains []string
	AllowAnyEmailDomain bool
	AuthProviderName    string
	AdminEmails         []string
	OIDCGroupRoles      []GroupRoleSetting

	DatasourcesFile string
	Datasources     []Datasource

	ServiceAccountsFile string
	ServiceAccounts     []ServiceAccount

	MCPSourcesFile     string
	MCPSources         []MCPSource
	ModelProvidersFile string
	ModelProviders     []ModelProvider

	APIContractCheck bool
	LLM              LLM
	Agent            Agent

	Workspace        WorkspaceSettings
	WorkspaceFromEnv map[string]string

	OutboundDomainsLocked bool
	OutboundDomains       domains.List

	TrustedProxies []netip.Prefix

	ProvisionDir string
	Metrics      bool
	SecretKey    datasource.Secret

	BackfillCheckWarns bool

	Workspaces WorkspacesMode

	BuiltinAgent bool
}

func loadBackfillCheck(lookup func(string) (string, bool), cfg *Config) []error {
	switch mode := get(lookup, envBackfillCheck); mode {
	case "", "stop":
	case "warn":
		cfg.BackfillCheckWarns = true
	default:
		return []error{fmt.Errorf("%s: must be stop or warn, got %q", envBackfillCheck, mode)}
	}
	return nil
}

func loadWorkspacesMode(lookup func(string) (string, bool), cfg *Config) []error {
	switch mode := WorkspacesMode(get(lookup, envWorkspaces)); mode {
	case "":
	case WorkspacesSingle, WorkspacesMulti:
		cfg.Workspaces = mode
	default:
		return []error{fmt.Errorf("%s: must be %s or %s, got %q", envWorkspaces, WorkspacesSingle, WorkspacesMulti, mode)}
	}
	return nil
}

func loadBuiltinAgent(lookup func(string) (string, bool), cfg *Config) []error {
	switch v := get(lookup, envBuiltinAgent); v {
	case "", "on":
		cfg.BuiltinAgent = true
	case "off":
		if cfg.ModelProvidersFile != "" {
			return []error{fmt.Errorf("%s: a model providers file needs %s=on", envModelProvidersFile, envBuiltinAgent)}
		}
	default:
		return []error{fmt.Errorf("%s: must be on or off, got %q", envBuiltinAgent, v)}
	}
	return nil
}

func loadModel(lookup func(string) (string, bool), cfg *Config) []error {
	if !cfg.BuiltinAgent {
		return nil
	}
	errs := loadLLM(lookup, cfg)
	logged, err := loadBool(lookup, envLLMLogProviderErrors, false)
	if err != nil {
		errs = append(errs, err)
	}
	cfg.LLM.LogProviderErrors = logged
	return errs
}

func Load(lookup func(string) (string, bool)) (Config, error) {
	cfg := Config{LogLevel: slog.LevelInfo, LogFormat: LogFormatJSON, SessionTTL: defaultSessionTTL, AuditRetention: defaultAuditRetention, Workspace: DefaultWorkspaceSettings(), Workspaces: WorkspacesSingle}
	var errs []error

	httpAddr, err := HTTPAddr(lookup)
	if err != nil {
		errs = append(errs, err)
	}
	cfg.HTTPAddr = httpAddr

	cfg.DatabaseURL = get(lookup, envDatabaseURL)
	cfg.DatabaseDirectURL = get(lookup, envDatabaseDirectURL)
	if cfg.DatabaseURL == "" {
		errs = append(errs, fmt.Errorf("%s is required", envDatabaseURL))
	}

	if v := get(lookup, envLogLevel); v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(v)); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", envLogLevel, err))
		}
	}

	if v := get(lookup, envLogFormat); v != "" {
		switch format := LogFormat(strings.ToLower(v)); format {
		case LogFormatJSON, LogFormatText:
			cfg.LogFormat = format
		default:
			errs = append(errs, fmt.Errorf("%s: must be json or text, got %q", envLogFormat, v))
		}
	}

	errs = append(errs, loadWorkspacesMode(lookup, &cfg)...)
	errs = append(errs, loadURLs(lookup, &cfg)...)
	errs = append(errs, loadOIDC(lookup, &cfg)...)
	errs = append(errs, loadSessionTTL(lookup, &cfg)...)
	errs = append(errs, loadAuditRetention(lookup, &cfg)...)
	errs = append(errs, loadWorkspaceSettings(lookup, &cfg)...)
	errs = append(errs, loadAuditExport(lookup, &cfg)...)
	errs = append(errs, loadEmailDomains(lookup, &cfg)...)
	errs = append(errs, loadProviderName(lookup, &cfg)...)
	errs = append(errs, loadAdminEmails(lookup, &cfg)...)
	errs = append(errs, loadGroupRoles(lookup, &cfg)...)

	if path := get(lookup, envDatasourcesFile); path != "" {
		cfg.DatasourcesFile = path
		datasources, err := loadDatasources(path, lookup)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", envDatasourcesFile, err))
		}
		cfg.Datasources = datasources
	}

	if path := get(lookup, envServiceAccountsFile); path != "" {
		cfg.ServiceAccountsFile = path
		accounts, err := loadServiceAccounts(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", envServiceAccountsFile, err))
		}
		cfg.ServiceAccounts = accounts
	}

	errs = append(errs, loadMCPSourcesSetting(lookup, &cfg)...)
	errs = append(errs, loadModelProvidersSetting(lookup, &cfg)...)

	cfg.APIContractCheck, err = loadBool(lookup, envAPIContractCheck, false)
	if err != nil {
		errs = append(errs, err)
	}
	errs = append(errs, loadBuiltinAgent(lookup, &cfg)...)
	errs = append(errs, loadModel(lookup, &cfg)...)
	errs = append(errs, loadAgent(lookup, &cfg)...)
	cfg.Agent.InvestigationLoop, err = loadBool(lookup, envAgentInvestigationLoop, true)
	if err != nil {
		errs = append(errs, err)
	}
	errs = append(errs, loadOutboundDomains(lookup, &cfg)...)
	errs = append(errs, loadTrustedProxies(lookup, &cfg)...)
	errs = append(errs, loadSecretKey(lookup, &cfg)...)
	errs = append(errs, loadBackfillCheck(lookup, &cfg)...)

	cfg.ProvisionDir = get(lookup, envProvisionDir)
	cfg.Metrics, err = loadBool(lookup, envMetrics, true)
	if err != nil {
		errs = append(errs, err)
	}

	return cfg, errors.Join(errs...)
}

func loadURLs(lookup func(string) (string, bool), cfg *Config) []error {
	var errs []error

	if v := get(lookup, envPublicURL); v == "" {
		errs = append(errs, fmt.Errorf("%s is required", envPublicURL))
	} else if u, err := parseBaseURL(v); err != nil {
		errs = append(errs, fmt.Errorf("%s: %w", envPublicURL, err))
	} else {
		cfg.PublicURL = u
	}

	return errs
}

func loadOIDC(lookup func(string) (string, bool), cfg *Config) []error {
	settings := []string{envOIDCIssuerURL, envOIDCClientID, envOIDCClientSecret}
	var missing []string
	for _, name := range settings {
		if get(lookup, name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) == len(settings) {
		var signInOnly []string
		for _, name := range []string{envOIDCInternalURL, envAllowedEmailDomain, envAdminEmails, envOIDCGroupRoles, envAuthProviderName} {
			if get(lookup, name) != "" {
				signInOnly = append(signInOnly, name)
			}
		}
		if len(signInOnly) > 0 {
			return []error{fmt.Errorf("%s: only browser sign-in reads them; set all of %s, or remove them for a server that only takes keys", strings.Join(signInOnly, ", "), strings.Join(settings, ", "))}
		}
		return nil
	}
	if len(missing) > 0 {
		return []error{fmt.Errorf("%s: set all of %s for browser sign-in, or none of them for a server that only takes keys", strings.Join(missing, ", "), strings.Join(settings, ", "))}
	}

	var errs []error
	issuer := get(lookup, envOIDCIssuerURL)
	if u, err := url.Parse(issuer); err != nil || !isAbsoluteHTTP(u) {
		errs = append(errs, fmt.Errorf("%s: must be an absolute http or https URL", envOIDCIssuerURL))
	} else {
		cfg.OIDCIssuerURL = issuer
	}
	if v := get(lookup, envOIDCInternalURL); v != "" {
		if u, err := parseBaseURL(v); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", envOIDCInternalURL, err))
		} else {
			cfg.OIDCInternalURL = u
		}
	}
	cfg.OIDCClientID = get(lookup, envOIDCClientID)
	cfg.OIDCClientSecret = datasource.NewSecret(get(lookup, envOIDCClientSecret))
	cfg.BrowserSignIn = true
	return errs
}

func loadSessionTTL(lookup func(string) (string, bool), cfg *Config) []error {
	var errs []error

	if v := get(lookup, envSessionTTL); v != "" {
		ttl, err := time.ParseDuration(v)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", envSessionTTL, err))
		case ttl < minSessionTTL || ttl > maxSessionTTL:
			errs = append(errs, fmt.Errorf("%s: must be between %s and %s, got %q", envSessionTTL, minSessionTTL, maxSessionTTL, v))
		default:
			cfg.SessionTTL = ttl
		}
	}

	cfg.CLISessionTTL = min(defaultCLITTL, cfg.SessionTTL)
	if v := get(lookup, envCLISessionTTL); v != "" {
		ttl, err := time.ParseDuration(v)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", envCLISessionTTL, err))
		case ttl < minSessionTTL || ttl > cfg.SessionTTL:
			errs = append(errs, fmt.Errorf("%s: must be between %s and %s (%s), got %q", envCLISessionTTL, minSessionTTL, envSessionTTL, cfg.SessionTTL, v))
		default:
			cfg.CLISessionTTL = ttl
		}
	}

	return errs
}

func loadAuditRetention(lookup func(string) (string, bool), cfg *Config) []error {
	v := get(lookup, envAuditRetention)
	if v == "" {
		return nil
	}
	retention, err := parseRetention(envAuditRetention, v, minAuditRetention, maxAuditRetention)
	if err != nil {
		return []error{err}
	}
	cfg.AuditRetention = retention
	return nil
}

func parseRetention(name, v string, lowest, highest time.Duration) (time.Duration, error) {
	retention, err := time.ParseDuration(v)
	switch {
	case err != nil:
		return 0, fmt.Errorf("%s: %w", name, err)
	case retention < lowest || retention > highest:
		return 0, fmt.Errorf("%s: must be between %s and %s, got %q", name, lowest, highest, v)
	}
	return retention, nil
}

func loadEmailDomains(lookup func(string) (string, bool), cfg *Config) []error {
	if !cfg.BrowserSignIn {
		return nil
	}
	var errs []error

	if v := get(lookup, envAllowedEmailDomain); v == "" {
		errs = append(errs, fmt.Errorf("%s is required; list the allowed domains or set it to %s to allow every account", envAllowedEmailDomain, allowAnyDomain))
	} else if v == allowAnyDomain {
		cfg.AllowAnyEmailDomain = true
	} else if domains, err := parseEmailDomains(v); err != nil {
		errs = append(errs, err)
	} else {
		cfg.AllowedEmailDomains = domains
	}

	return errs
}

func loadOutboundDomains(lookup func(string) (string, bool), cfg *Config) []error {
	v := get(lookup, envOutboundDomains)
	if v == "" {
		return nil
	}
	cfg.OutboundDomainsLocked = true
	if strings.EqualFold(v, outboundDomainsNone) {
		return nil
	}
	var errs []error
	seen := map[string]bool{}
	for _, item := range strings.Split(v, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		pattern, err := domains.ParsePattern(item)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %q: %w", envOutboundDomains, item, err))
			continue
		}
		if !seen[pattern.String()] {
			seen[pattern.String()] = true
			cfg.OutboundDomains = append(cfg.OutboundDomains, pattern)
		}
	}
	if len(cfg.OutboundDomains) > MaxOutboundDomains {
		errs = append(errs, fmt.Errorf("%s: at most %d entries, got %d", envOutboundDomains, MaxOutboundDomains, len(cfg.OutboundDomains)))
	}
	return errs
}

func loadTrustedProxies(lookup func(string) (string, bool), cfg *Config) []error {
	var errs []error
	for _, item := range strings.Split(get(lookup, envTrustedProxies), ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		prefix, err := parseProxyEntry(item)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %q: %w", envTrustedProxies, item, err))
			continue
		}
		cfg.TrustedProxies = append(cfg.TrustedProxies, prefix)
	}
	return errs
}

func parseProxyEntry(item string) (netip.Prefix, error) {
	errNotAddress := errors.New("not an IP address or a CIDR range")
	if !strings.Contains(item, "/") {
		addr, err := netip.ParseAddr(item)
		if err != nil || addr.Zone() != "" {
			return netip.Prefix{}, errNotAddress
		}
		addr = addr.Unmap()
		return netip.PrefixFrom(addr, addr.BitLen()), nil
	}
	prefix, err := netip.ParsePrefix(item)
	if err != nil || prefix.Addr().Zone() != "" {
		return netip.Prefix{}, errNotAddress
	}
	bits := prefix.Bits()
	if prefix.Addr().Is4In6() {
		bits -= ipv4InIPv6Bits
		prefix = netip.PrefixFrom(prefix.Addr().Unmap(), max(bits, 0))
	}
	if bits <= 0 {
		return netip.Prefix{}, errors.New("a range with no network bits would trust every address")
	}
	return prefix.Masked(), nil
}

func loadSecretKey(lookup func(string) (string, bool), cfg *Config) []error {
	v := get(lookup, envSecretKey)
	if v == "" {
		return nil
	}
	key, ok := decodeSecretKey(v)
	if !ok || len(key) < minSecretKeyBytes {
		return []error{fmt.Errorf("%s: must be at least %d bytes written as hex or base64", envSecretKey, minSecretKeyBytes)}
	}
	cfg.SecretKey = datasource.NewSecret(string(key))
	return nil
}

func decodeSecretKey(v string) ([]byte, bool) {
	if key, err := hex.DecodeString(v); err == nil {
		return key, true
	}
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if key, err := enc.DecodeString(v); err == nil {
			return key, true
		}
	}
	return nil, false
}

func loadProviderName(lookup func(string) (string, bool), cfg *Config) []error {
	name := get(lookup, envAuthProviderName)
	if utf8.RuneCountInString(name) > maxProviderName {
		return []error{fmt.Errorf("%s: must be at most %d characters", envAuthProviderName, maxProviderName)}
	}
	cfg.AuthProviderName = name

	return nil
}

func loadAdminEmails(lookup func(string) (string, bool), cfg *Config) []error {
	var errs []error
	for i, item := range strings.Split(get(lookup, envAdminEmails), ",") {
		email := strings.ToLower(strings.TrimSpace(item))
		if email == "" {
			continue
		}
		local, domain, found := strings.Cut(email, "@")
		if !found || local == "" || domain == "" || strings.Contains(domain, "@") {
			errs = append(errs, fmt.Errorf("%s: entry %d is not an email address", envAdminEmails, i+1))
			continue
		}
		if !slices.Contains(cfg.AdminEmails, email) {
			cfg.AdminEmails = append(cfg.AdminEmails, email)
		}
	}
	if len(cfg.AdminEmails) > maxAdminEmails {
		errs = append(errs, fmt.Errorf("%s: at most %d entries, got %d", envAdminEmails, maxAdminEmails, len(cfg.AdminEmails)))
	}
	return errs
}

func loadGroupRoles(lookup func(string) (string, bool), cfg *Config) []error {
	var errs []error
	entries := 0
	for i, item := range strings.Split(get(lookup, envOIDCGroupRoles), ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		entries++
		cut := strings.LastIndex(item, "=")
		if cut < 0 {
			errs = append(errs, fmt.Errorf("%s: entry %d must be group=role", envOIDCGroupRoles, i+1))
			continue
		}
		group, role := strings.TrimSpace(item[:cut]), strings.ToLower(strings.TrimSpace(item[cut+1:]))

		if len(group) < 1 || len(group) > maxGroupNameBytes || strings.ContainsFunc(group, unicode.IsControl) {
			errs = append(errs, fmt.Errorf("%s: entry %d needs a group name of 1 to %d bytes without control characters", envOIDCGroupRoles, i+1, maxGroupNameBytes))
			continue
		}
		slug, role, scoped := strings.Cut(role, ":")
		if !scoped {
			slug, role = "", slug
		}
		if scoped && !workspace.ValidSlug(slug) {
			errs = append(errs, fmt.Errorf("%s: entry %d names workspace %q, want lowercase letters, digits and single hyphens", envOIDCGroupRoles, i+1, slug))
			continue
		}
		if !slices.Contains(instanceRoles, role) {
			errs = append(errs, fmt.Errorf("%s: entry %d has role %q, want one of %s", envOIDCGroupRoles, i+1, role, strings.Join(instanceRoles, ", ")))
			continue
		}
		cfg.OIDCGroupRoles = append(cfg.OIDCGroupRoles, GroupRoleSetting{Group: group, Role: role, Workspace: slug})
	}
	if entries > maxGroupRoles {
		errs = append(errs, fmt.Errorf("%s: at most %d entries, got %d", envOIDCGroupRoles, maxGroupRoles, entries))
	}
	return errs
}

func loadLLM(lookup func(string) (string, bool), cfg *Config) []error {
	llm := LLM{
		MaxTokens:      defaultLLMMaxTokens,
		RequestTimeout: defaultLLMRequestTimeout,
		IdleTimeout:    defaultLLMIdleTimeout,
		Model:          get(lookup, envLLMModel),
		ReplayDir:      get(lookup, envLLMReplayDir),
	}
	var errs []error

	switch provider := strings.ToLower(get(lookup, envLLMProvider)); provider {
	case "", LLMProviderAnthropic, LLMProviderOpenAI, LLMProviderReplay:
		llm.Provider = provider
	default:
		errs = append(errs, fmt.Errorf("%s: must be %s, %s or %s, got %q", envLLMProvider, LLMProviderAnthropic, LLMProviderOpenAI, LLMProviderReplay, provider))
	}

	key, err := loadLLMAPIKey(lookup, llm.Provider)
	if err != nil {
		errs = append(errs, err)
	}
	llm.APIKey = datasource.NewSecret(key)

	if v := get(lookup, envLLMBaseURL); v != "" {
		if u, err := parseURLWithPath(v); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", envLLMBaseURL, err))
		} else {
			llm.BaseURL = u
		}
	}

	if err := loadEffort(lookup, &llm); err != nil {
		errs = append(errs, err)
	}

	if v := get(lookup, envLLMMaxTokens); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < minLLMMaxTokens || n > maxLLMMaxTokens {
			errs = append(errs, fmt.Errorf("%s: must be a number between %d and %d, got %q", envLLMMaxTokens, minLLMMaxTokens, maxLLMMaxTokens, v))
		} else {
			llm.MaxTokens = n
		}
	}

	timeout, err := loadTimeout(lookup, envLLMRequestTimeout, defaultLLMRequestTimeout, minLLMRequestTimeout, maxLLMRequestTimeout)
	if err != nil {
		errs = append(errs, err)
	}
	llm.RequestTimeout = timeout

	idle, err := loadTimeout(lookup, envLLMIdleTimeout, defaultLLMIdleTimeout, minLLMIdleTimeout, maxLLMIdleTimeout)
	if err != nil {
		errs = append(errs, err)
	}
	llm.IdleTimeout = idle

	prices, err := loadPrices(lookup)
	if err != nil {
		errs = append(errs, err)
	}
	llm.Prices = prices

	errs = append(errs, requireLLMSettings(&llm)...)
	models, err := loadModels(lookup, llm)
	if err != nil {
		errs = append(errs, err)
	}
	llm.Models = models
	cfg.LLM = llm
	return errs
}

func loadModels(lookup func(string) (string, bool), llm LLM) ([]string, error) {
	v := get(lookup, envLLMModels)
	switch {
	case v == "" && (llm.Provider == "" || llm.Model == ""):
		return nil, nil
	case v == "":
		return []string{llm.Model}, nil
	case llm.Provider == "":
		return nil, fmt.Errorf("%s needs %s", envLLMModels, envLLMProvider)
	case llm.Model == "":
		return nil, fmt.Errorf("%s needs %s, the default model", envLLMModels, envLLMModel)
	}
	models := []string{llm.Model}
	for _, name := range strings.Split(v, ",") {
		name = strings.TrimSpace(name)
		if err := checkModelName(name); err != nil {
			return nil, fmt.Errorf("%s: %w", envLLMModels, err)
		}
		if !slices.Contains(models, name) {
			models = append(models, name)
		}
	}
	if len(models) > maxLLMModels {
		return nil, fmt.Errorf("%s: at most %d models besides %s, got %d", envLLMModels, maxLLMModels-1, envLLMModel, len(models)-1)
	}
	return models, nil
}

func checkModelName(name string) error {
	switch {
	case name == "":
		return errors.New("a model name is empty")
	case len(name) > maxLLMModelBytes:
		return fmt.Errorf("a model name is longer than %d bytes", maxLLMModelBytes)
	case strings.IndexFunc(name, func(r rune) bool { return r <= ' ' || r == 0x7f || r > '~' }) >= 0:
		return fmt.Errorf("model %q holds a space or a character outside printable ASCII", name)
	}
	return nil
}

func loadPrices(lookup func(string) (string, bool)) (pricing.Table, error) {
	path := get(lookup, envLLMPricesFile)
	if path == "" {
		return pricing.Default(), nil
	}
	table, err := pricing.Load(path)
	if err != nil {
		return pricing.Default(), fmt.Errorf("%s: %w", envLLMPricesFile, err)
	}
	return table, nil
}

func loadAgent(lookup func(string) (string, bool), cfg *Config) []error {
	var errs []error
	if v := get(lookup, envAgentSessionRenewKiB); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < minAgentSessionRenewKiB || n > maxAgentSessionRenewKiB {
			errs = append(errs, fmt.Errorf("%s: must be a number of KiB between %d and %d, got %q", envAgentSessionRenewKiB, minAgentSessionRenewKiB, maxAgentSessionRenewKiB, v))
		} else {
			cfg.Agent.SessionRenewBytes = n << 10
		}
	}
	cfg.Agent.Workers = defaultAgentWorkers
	if v := get(lookup, envAgentWorkers); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < minAgentWorkers || n > maxAgentWorkers {
			errs = append(errs, fmt.Errorf("%s: must be a whole number from %d to %d, got %q", envAgentWorkers, minAgentWorkers, maxAgentWorkers, v))
		} else {
			cfg.Agent.Workers = n
		}
	}
	errs = append(errs, loadInvestigationCalls(lookup, cfg)...)
	mode, err := groundingMode(get(lookup, envAgentFindingGrounding))
	if err != nil {
		errs = append(errs, fmt.Errorf("%s: %w", envAgentFindingGrounding, err))
	}
	cfg.Agent.FindingGrounding = mode
	if cfg.Agent.InvestigationBrief, err = loadOnOff(lookup, envAgentInvestigationBrief, true); err != nil {
		errs = append(errs, err)
	}
	if cfg.Agent.CodeMode, err = loadBool(lookup, envAgentCodeMode, false); err != nil {
		errs = append(errs, err)
	}
	return errs
}

func groundingMode(raw string) (string, error) {
	switch raw {
	case "":
		return groundingEnforce, nil
	case groundingOff, groundingEnforce:
		return raw, nil
	case "report":
		return groundingOff, errors.New("report is no longer a mode, because the agent sends an ungrounded finding back or stores it as it is; use enforce, the default, or off")
	}
	return groundingOff, fmt.Errorf("must be off or enforce, got %q", raw)
}

func loadInvestigationCalls(lookup func(string) (string, bool), cfg *Config) []error {
	var errs []error
	if v := get(lookup, envAgentInvestigationCalls); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < minAgentInvestigationCalls || n > maxAgentInvestigationCalls {
			errs = append(errs, fmt.Errorf("%s: must be a whole number from %d to %d, got %q", envAgentInvestigationCalls, minAgentInvestigationCalls, maxAgentInvestigationCalls, v))
		} else {
			cfg.Agent.InvestigationCalls = n
		}
	}
	cfg.Agent.InvestigationCallsMax = max(defaultInvestigationCallsMax, cfg.Agent.InvestigationCalls)
	if v := get(lookup, envAgentInvestigationMax); v != "" {
		floor := max(minAgentInvestigationCalls, cfg.Agent.InvestigationCalls)
		n, err := strconv.Atoi(v)
		if err != nil || n < floor || n > maxAgentInvestigationCalls {
			errs = append(errs, fmt.Errorf("%s: must be a whole number from %d, and not below %s, to %d, got %q", envAgentInvestigationMax, floor, envAgentInvestigationCalls, maxAgentInvestigationCalls, v))
		} else {
			cfg.Agent.InvestigationCallsMax = n
		}
	}
	return errs
}

func loadEffort(lookup func(string) (string, bool), llm *LLM) error {
	var err error
	if v, allowed := strings.ToLower(get(lookup, envLLMEffort)), llmEfforts[llm.Provider]; v != "" && allowed != nil {
		if !slices.Contains(allowed, v) {
			err = fmt.Errorf("%s: for provider %s must be one of %s, got %q", envLLMEffort, llm.Provider, strings.Join(allowed, ", "), v)
		} else {
			llm.Effort = v
		}
	}
	llm.QuestionEffort = llm.Effort
	if llm.Effort == "" && llm.Provider == LLMProviderAnthropic {
		llm.QuestionEffort = DefaultQuestionEffort
	}
	return err
}

func parseCostLimit(name, v string, most int) (float64, error) {
	usd, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(usd) || math.IsInf(usd, 0) || usd < 0 || usd > float64(most) {
		return 0, fmt.Errorf("%s: must be a number of US dollars above 0 and at most %d, or 0 for no limit, got %q", name, most, v)
	}
	return usd, nil
}

func loadTimeout(lookup func(string) (string, bool), name string, def, minimum, maximum time.Duration) (time.Duration, error) {
	v := get(lookup, name)
	if v == "" {
		return def, nil
	}
	return parseTimeout(name, v, def, minimum, maximum)
}

func parseTimeout(name, v string, def, minimum, maximum time.Duration) (time.Duration, error) {
	d, err := time.ParseDuration(v)
	switch {
	case err != nil:
		return def, fmt.Errorf("%s: %w", name, err)
	case d == 0:
		return 0, nil
	case maximum > 0 && (d < minimum || d > maximum):
		return def, fmt.Errorf("%s: must be 0 or between %s and %s, got %q", name, minimum, maximum, v)
	case d < minimum:
		return def, fmt.Errorf("%s: must be 0 or at least %s, got %q", name, minimum, v)
	}
	return d, nil
}

func requireLLMSettings(llm *LLM) []error {
	var errs []error
	switch llm.Provider {
	case LLMProviderAnthropic:
		if llm.Model == "" {
			llm.Model = defaultLLMModel
		}
		if llm.APIKey.IsZero() {
			errs = append(errs, fmt.Errorf("%s or %s is required when %s is %s", envLLMAPIKey, envLLMAPIKeyFile, envLLMProvider, llm.Provider))
		}
	case LLMProviderOpenAI:
		if llm.Model == "" {
			errs = append(errs, fmt.Errorf("%s is required when %s is %s", envLLMModel, envLLMProvider, llm.Provider))
		}
	case LLMProviderReplay:
		if llm.ReplayDir == "" {
			errs = append(errs, fmt.Errorf("%s is required when %s is %s", envLLMReplayDir, envLLMProvider, llm.Provider))
		}
	}
	return errs
}

func loadLLMAPIKey(lookup func(string) (string, bool), provider string) (string, error) {
	key, file := get(lookup, envLLMAPIKey), get(lookup, envLLMAPIKeyFile)
	switch {
	case key != "" && file != "":
		return "", fmt.Errorf("%s and %s are mutually exclusive", envLLMAPIKey, envLLMAPIKeyFile)
	case file == "" || (provider != LLMProviderAnthropic && provider != LLMProviderOpenAI):
		return key, nil
	}
	b, err := os.ReadFile(file) //nolint:gosec // the path is operator configuration
	if err != nil {
		return "", fmt.Errorf("%s: cannot read the file: %w", envLLMAPIKeyFile, err)
	}
	key = strings.TrimSpace(string(b))
	if key == "" {
		return "", fmt.Errorf("%s: the file is empty", envLLMAPIKeyFile)
	}
	return key, nil
}

func parseURLWithPath(v string) (*url.URL, error) {
	u, err := url.Parse(v)
	if err != nil || !isAbsoluteHTTP(u) {
		return nil, errors.New("must be an absolute http or https URL")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.User != nil {
		return nil, errors.New("must not have a query, fragment or user info")
	}
	u.Host = strings.ToLower(u.Host)
	return u, nil
}

func parseBaseURL(v string) (*url.URL, error) {
	u, err := url.Parse(v)
	if err != nil || !isAbsoluteHTTP(u) {
		return nil, errors.New("must be an absolute http or https URL")
	}
	if u.Path != "" && u.Path != "/" {
		return nil, errors.New("must not have a path")
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.User != nil {
		return nil, errors.New("must not have a query, fragment or user info")
	}
	u.Path, u.RawPath = "", ""
	u.Host = strings.ToLower(u.Host)
	return u, nil
}

func isAbsoluteHTTP(u *url.URL) bool {
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.Hostname() != ""
}

func parseEmailDomains(v string) ([]string, error) {
	var domains []string
	seen := map[string]bool{}
	for item := range strings.SplitSeq(v, ",") {
		item = strings.ToLower(strings.TrimSpace(item))
		if item == "" {
			continue
		}
		if item == allowAnyDomain {
			return nil, fmt.Errorf("%s: %s cannot be combined with domains", envAllowedEmailDomain, allowAnyDomain)
		}
		if !emailDomainPattern.MatchString(item) {
			return nil, fmt.Errorf("%s: invalid domain %q", envAllowedEmailDomain, item)
		}
		if !seen[item] {
			seen[item] = true
			domains = append(domains, item)
		}
	}
	if len(domains) == 0 {
		return nil, fmt.Errorf("%s: at least one domain is required", envAllowedEmailDomain)
	}
	return domains, nil
}

func HTTPAddr(lookup func(string) (string, bool)) (string, error) {
	addr := defaultHTTPAddr
	if v := get(lookup, envHTTPAddr); v != "" {
		addr = v
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr, fmt.Errorf("%s: %w", envHTTPAddr, err)
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		return addr, fmt.Errorf("%s: port must be a number between 1 and 65535, got %q", envHTTPAddr, port)
	}
	return addr, nil
}

func loadOnOff(lookup func(string) (string, bool), key string, def bool) (bool, error) {
	switch v := get(lookup, key); v {
	case "":
		return def, nil
	case "off":
		return false, nil
	case "on":
		return true, nil
	default:
		return def, fmt.Errorf("%s: must be on or off, got %q", key, v)
	}
}

func loadBool(lookup func(string) (string, bool), key string, def bool) (bool, error) {
	switch v := get(lookup, key); v {
	case "":
		return def, nil
	case "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return def, fmt.Errorf("%s: must be true or false, got %q", key, v)
	}
}

const editionPrefix = "SLASHOBSERVE_EE_"

func EditionLookup(lookup func(string) (string, bool)) func(string) (string, bool) {
	return func(name string) (string, bool) {
		if !strings.HasPrefix(name, editionPrefix) {
			return "", false
		}
		return lookup(name)
	}
}

func get(lookup func(string) (string, bool), key string) string {
	v, _ := lookup(key)
	return strings.TrimSpace(v)
}
