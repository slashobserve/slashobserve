package config_test

import (
	"encoding/base64"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/config"
)

const (
	dbURL     = "postgres://db.internal/slashobserve"
	publicURL = "https://observe.example.com"
)

func lookupOf(vars map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		v, ok := vars[name]
		return v, ok
	}
}

func load(t *testing.T, overrides map[string]string) (config.Config, error) {
	t.Helper()
	vars := map[string]string{
		"SLASHOBSERVE_DATABASE_URL": dbURL,
		"SLASHOBSERVE_PUBLIC_URL":   publicURL,
	}
	for k, v := range overrides {
		vars[k] = v
	}
	return config.Load(lookupOf(vars))
}

func mustLoad(t *testing.T, overrides map[string]string) config.Config {
	t.Helper()
	cfg, err := load(t, overrides)
	if err != nil {
		t.Fatalf("Load(%v): %v", overrides, err)
	}
	return cfg
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

var signIn = map[string]string{
	"SLASHOBSERVE_OIDC_ISSUER_URL":            "https://id.example.com/realms/main",
	"SLASHOBSERVE_OIDC_CLIENT_ID":             "slashobserve",
	"SLASHOBSERVE_OIDC_CLIENT_SECRET":         "oidc-secret",
	"SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS": "example.com",
}

func with(base map[string]string, pairs ...string) map[string]string {
	out := map[string]string{}
	for k, v := range base {
		out[k] = v
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		out[pairs[i]] = pairs[i+1]
	}
	return out
}

func TestDefaults(t *testing.T) {
	t.Parallel()
	cfg := mustLoad(t, nil)
	got := map[string]any{
		"HTTPAddr":              cfg.HTTPAddr,
		"DatabaseURL":           cfg.DatabaseURL,
		"DatabaseDirectURL":     cfg.DatabaseDirectURL,
		"LogLevel":              cfg.LogLevel,
		"LogFormat":             cfg.LogFormat,
		"PublicURL":             cfg.PublicURL.String(),
		"BrowserSignIn":         cfg.BrowserSignIn,
		"SessionTTL":            cfg.SessionTTL,
		"CLISessionTTL":         cfg.CLISessionTTL,
		"Workspaces":            cfg.Workspaces,
		"Workspace":             cfg.Workspace,
		"WorkspaceFromEnv":      len(cfg.WorkspaceFromEnv),
		"AuditRetention":        cfg.AuditRetention,
		"AuditExport":           cfg.AuditExport.Endpoint == nil && cfg.AuditExport.Headers == nil,
		"APIContractCheck":      cfg.APIContractCheck,
		"LLM.Provider":          cfg.LLM.Provider,
		"LLM.Model":             cfg.LLM.Model,
		"LLM.Models":            cfg.LLM.Models,
		"LLM.APIKey":            cfg.LLM.APIKey.IsZero(),
		"LLM.MaxTokens":         cfg.LLM.MaxTokens,
		"LLM.RequestTimeout":    cfg.LLM.RequestTimeout,
		"LLM.IdleTimeout":       cfg.LLM.IdleTimeout,
		"LLM.Effort":            cfg.LLM.Effort,
		"LLM.QuestionEffort":    cfg.LLM.QuestionEffort,
		"LLM.LogProviderErrors": cfg.LLM.LogProviderErrors,
		"Agent":                 cfg.Agent,
		"OutboundDomainsLocked": cfg.OutboundDomainsLocked,
		"TrustedProxies":        len(cfg.TrustedProxies),
		"SecretKey":             cfg.SecretKey.IsZero(),
		"Metrics":               cfg.Metrics,
		"ProvisionDir":          cfg.ProvisionDir,
	}
	want := map[string]any{
		"HTTPAddr":              ":8080",
		"DatabaseURL":           dbURL,
		"DatabaseDirectURL":     "",
		"LogLevel":              slog.LevelInfo,
		"LogFormat":             config.LogFormatJSON,
		"PublicURL":             publicURL,
		"BrowserSignIn":         false,
		"SessionTTL":            168 * time.Hour,
		"CLISessionTTL":         12 * time.Hour,
		"Workspace":             config.WorkspaceSettings{ActivityRetention: 4320 * time.Hour, BuiltinAgent: true, PrivateChatResponders: allPrivateChatResponders},
		"Workspaces":            config.WorkspacesSingle,
		"WorkspaceFromEnv":      0,
		"AuditRetention":        8760 * time.Hour,
		"AuditExport":           true,
		"APIContractCheck":      false,
		"LLM.Provider":          "",
		"LLM.Model":             "",
		"LLM.Models":            []string(nil),
		"LLM.APIKey":            true,
		"LLM.MaxTokens":         16000,
		"LLM.RequestTimeout":    10 * time.Minute,
		"LLM.IdleTimeout":       180 * time.Second,
		"LLM.Effort":            "",
		"LLM.QuestionEffort":    "",
		"LLM.LogProviderErrors": false,
		"Agent":                 config.Agent{Workers: 8, InvestigationLoop: true, InvestigationCallsMax: 40, FindingGrounding: "enforce", InvestigationBrief: true},
		"OutboundDomainsLocked": false,
		"TrustedProxies":        0,
		"SecretKey":             true,
		"Metrics":               true,
		"ProvisionDir":          "",
	}
	for name, w := range want {
		if !reflect.DeepEqual(got[name], w) {
			t.Errorf("%s = %#v, want %#v", name, got[name], w)
		}
	}
	if _, ok := cfg.LLM.Prices.Lookup("claude-sonnet-5-5"); !ok {
		t.Error("the built-in price table does not price the default model")
	}
}

func TestAnEditionReadsOnlyItsOwnPrefix(t *testing.T) {
	t.Parallel()
	vars := map[string]string{"SLASHOBSERVE_EE_LICENSE": "k", "SLASHOBSERVE_DATABASE_URL": dbURL, "OTHER": "x", "SLASHOBSERVE_EE": "bare", "slashobserve_ee_license": "lower"}
	lookup := config.EditionLookup(lookupOf(vars))
	if v, ok := lookup("SLASHOBSERVE_EE_LICENSE"); !ok || v != "k" {
		t.Errorf("its own setting = %q, %v", v, ok)
	}
	if _, ok := lookup("SLASHOBSERVE_EE_MISSING"); ok {
		t.Error("an unset edition setting was found")
	}
	for _, name := range []string{"SLASHOBSERVE_DATABASE_URL", "OTHER", "SLASHOBSERVE_EE", "slashobserve_ee_license"} {
		if v, ok := lookup(name); ok || v != "" {
			t.Errorf("%s = %q, %v", name, v, ok)
		}
	}
}

func TestEveryVariableIsRead(t *testing.T) {
	t.Parallel()
	hexKey := strings.Repeat("ab", 32)
	keyFile := writeFile(t, "llm-key", "  sk-from-file \n")
	prices := writeFile(t, "prices.yaml", "models:\n  house-model:\n    input: 1\n    output: 2\n")
	cases := []struct {
		name string
		vars map[string]string
		read func(config.Config) any
		want any
	}{
		{"http addr", map[string]string{"SLASHOBSERVE_HTTP_ADDR": " 127.0.0.1:9090 "}, func(c config.Config) any { return c.HTTPAddr }, "127.0.0.1:9090"},
		{"direct database url", map[string]string{"SLASHOBSERVE_DATABASE_DIRECT_URL": "postgres://primary/so"}, func(c config.Config) any { return c.DatabaseDirectURL }, "postgres://primary/so"},
		{"log level", map[string]string{"SLASHOBSERVE_LOG_LEVEL": "debug"}, func(c config.Config) any { return c.LogLevel }, slog.LevelDebug},
		{"log level offset", map[string]string{"SLASHOBSERVE_LOG_LEVEL": "WARN+2"}, func(c config.Config) any { return c.LogLevel }, slog.LevelWarn + 2},
		{"log format", map[string]string{"SLASHOBSERVE_LOG_FORMAT": "TEXT"}, func(c config.Config) any { return c.LogFormat }, config.LogFormatText},
		{"public url", map[string]string{"SLASHOBSERVE_PUBLIC_URL": "HTTP://Observe.Example.COM:8443/"}, func(c config.Config) any { return c.PublicURL.String() }, "http://observe.example.com:8443"},
		{"session ttl", map[string]string{"SLASHOBSERVE_SESSION_TTL": "5m"}, func(c config.Config) any { return c.SessionTTL }, 5 * time.Minute},
		{"cli session ttl under a short session", map[string]string{"SLASHOBSERVE_SESSION_TTL": "1h"}, func(c config.Config) any { return c.CLISessionTTL }, time.Hour},
		{"cli session ttl", map[string]string{"SLASHOBSERVE_CLI_SESSION_TTL": "168h"}, func(c config.Config) any { return c.CLISessionTTL }, 168 * time.Hour},
		{"activity retention", map[string]string{"SLASHOBSERVE_ACTIVITY_RETENTION": "24h"}, func(c config.Config) any { return c.Workspace.ActivityRetention }, 24 * time.Hour},
		{"audit retention", map[string]string{"SLASHOBSERVE_AUDIT_RETENTION": "87600h"}, func(c config.Config) any { return c.AuditRetention }, 87600 * time.Hour},
		{"audit endpoint", map[string]string{"SLASHOBSERVE_AUDIT_OTLP_ENDPOINT": "https://OTLP.example.com/v1/logs"}, func(c config.Config) any { return c.AuditExport.Endpoint.String() }, "https://otlp.example.com/v1/logs"},
		{"contract check", map[string]string{"SLASHOBSERVE_API_CONTRACT_CHECK": "true"}, func(c config.Config) any { return c.APIContractCheck }, true},
		{"provider errors", map[string]string{"SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS": "true"}, func(c config.Config) any { return c.LLM.LogProviderErrors }, true},
		{"provision dir", map[string]string{"SLASHOBSERVE_PROVISION_DIR": "/etc/so"}, func(c config.Config) any { return c.ProvisionDir }, "/etc/so"},
		{"metrics off", map[string]string{"SLASHOBSERVE_METRICS": "false"}, func(c config.Config) any { return c.Metrics }, false},
		{"backfill check warn", map[string]string{"SLASHOBSERVE_BACKFILL_CHECK": "warn"}, func(c config.Config) any { return c.BackfillCheckWarns }, true},
		{"backfill check stop", map[string]string{"SLASHOBSERVE_BACKFILL_CHECK": "stop"}, func(c config.Config) any { return c.BackfillCheckWarns }, false},
		{"workspaces multi", map[string]string{"SLASHOBSERVE_WORKSPACES": "multi"}, func(c config.Config) any { return c.Workspaces }, config.WorkspacesMulti},
		{"built-in agent unset", nil, func(c config.Config) any { return c.BuiltinAgent }, true},
		{"built-in agent on", map[string]string{"SLASHOBSERVE_BUILTIN_AGENT": "on"}, func(c config.Config) any { return c.BuiltinAgent }, true},
		{"built-in agent off", map[string]string{"SLASHOBSERVE_BUILTIN_AGENT": "off"}, func(c config.Config) any { return c.BuiltinAgent }, false},
		{"built-in agent off reads no llm setting", map[string]string{"SLASHOBSERVE_BUILTIN_AGENT": "off", "SLASHOBSERVE_LLM_PROVIDER": "anthropic", "SLASHOBSERVE_LLM_EFFORT": "bogus", "SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS": "maybe"}, func(c config.Config) any { return c.LLM.Provider }, ""},
		{"secret key hex", map[string]string{"SLASHOBSERVE_SECRET_KEY": hexKey}, func(c config.Config) any { return len(c.SecretKey.Reveal()) }, 32},
		{"secret key base64", map[string]string{"SLASHOBSERVE_SECRET_KEY": base64.StdEncoding.EncodeToString([]byte(strings.Repeat("k", 33)))}, func(c config.Config) any { return c.SecretKey.Reveal() }, strings.Repeat("k", 33)},
		{"secret key raw url base64", map[string]string{"SLASHOBSERVE_SECRET_KEY": base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("\xfb", 32)))}, func(c config.Config) any { return c.SecretKey.Reveal() }, strings.Repeat("\xfb", 32)},
		{"outbound none", map[string]string{"SLASHOBSERVE_OUTBOUND_DOMAINS": "NONE"}, func(c config.Config) any { return [2]any{c.OutboundDomainsLocked, len(c.OutboundDomains)} }, [2]any{true, 0}},
		{"outbound list", map[string]string{"SLASHOBSERVE_OUTBOUND_DOMAINS": "api.example.com, *.example.org,, API.example.com"}, func(c config.Config) any {
			var out []string
			for _, p := range c.OutboundDomains {
				out = append(out, p.String())
			}
			return [2]any{c.OutboundDomainsLocked, strings.Join(out, " ")}
		}, [2]any{true, "api.example.com *.example.org"}},
		{"trusted proxies", map[string]string{"SLASHOBSERVE_TRUSTED_PROXIES": "10.0.0.7, 10.1.2.3/16,,::ffff:10.2.0.0/112, 2001:db8::1/32, ::ffff:10.3.3.3"}, func(c config.Config) any { return c.TrustedProxies }, []netip.Prefix{
			netip.MustParsePrefix("10.0.0.7/32"), netip.MustParsePrefix("10.1.0.0/16"), netip.MustParsePrefix("10.2.0.0/16"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("10.3.3.3/32"),
		}},
		{"anthropic", map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "Anthropic", "SLASHOBSERVE_LLM_API_KEY": "sk-env"}, func(c config.Config) any {
			return []any{c.LLM.Provider, c.LLM.Model, c.LLM.Models, c.LLM.APIKey.Reveal(), c.LLM.Effort, c.LLM.QuestionEffort}
		}, []any{"anthropic", "claude-sonnet-5-5", []string{"claude-sonnet-5-5"}, "sk-env", "", "high"}},
		{"anthropic effort and key file", map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "anthropic", "SLASHOBSERVE_LLM_API_KEY_FILE": keyFile, "SLASHOBSERVE_LLM_EFFORT": "MAX"}, func(c config.Config) any {
			return []any{c.LLM.APIKey.Reveal(), c.LLM.Effort, c.LLM.QuestionEffort}
		}, []any{"sk-from-file", "max", "max"}},
		{"openai", map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "openai", "SLASHOBSERVE_LLM_MODEL": "gpt-x", "SLASHOBSERVE_LLM_EFFORT": "minimal", "SLASHOBSERVE_LLM_BASE_URL": "https://LLM.example.com/v1"}, func(c config.Config) any {
			return []any{c.LLM.Model, c.LLM.Effort, c.LLM.QuestionEffort, c.LLM.BaseURL.String(), c.LLM.APIKey.IsZero()}
		}, []any{"gpt-x", "minimal", "minimal", "https://llm.example.com/v1", true}},
		{"openai without effort", map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "openai", "SLASHOBSERVE_LLM_MODEL": "gpt-x"}, func(c config.Config) any { return c.LLM.QuestionEffort }, ""},
		{"replay ignores key file and effort", map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "replay", "SLASHOBSERVE_LLM_REPLAY_DIR": "/replays", "SLASHOBSERVE_LLM_API_KEY_FILE": "/missing", "SLASHOBSERVE_LLM_EFFORT": "bogus"}, func(c config.Config) any {
			return []any{c.LLM.ReplayDir, c.LLM.APIKey.IsZero(), c.LLM.Effort, c.LLM.Models}
		}, []any{"/replays", true, "", []string(nil)}},
		{"models", map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "openai", "SLASHOBSERVE_LLM_MODEL": "m1", "SLASHOBSERVE_LLM_MODELS": "m2, m1 ,m3,m2"}, func(c config.Config) any { return c.LLM.Models }, []string{"m1", "m2", "m3"}},
		{"max tokens", map[string]string{"SLASHOBSERVE_LLM_MAX_TOKENS": "64000"}, func(c config.Config) any { return c.LLM.MaxTokens }, 64000},
		{"timeouts", map[string]string{"SLASHOBSERVE_LLM_REQUEST_TIMEOUT": "0", "SLASHOBSERVE_LLM_IDLE_TIMEOUT": "60m"}, func(c config.Config) any { return [2]time.Duration{c.LLM.RequestTimeout, c.LLM.IdleTimeout} }, [2]time.Duration{0, time.Hour}},
		{"prices file", map[string]string{"SLASHOBSERVE_LLM_PRICES_FILE": prices}, func(c config.Config) any {
			_, house := c.LLM.Prices.Lookup("house-model")
			_, builtIn := c.LLM.Prices.Lookup("claude-sonnet-5-5")
			return [2]bool{house, builtIn}
		}, [2]bool{true, false}},
		{"agent", map[string]string{
			"SLASHOBSERVE_AGENT_RUN_TIMEOUT":         "1m",
			"SLASHOBSERVE_AGENT_SESSION_RENEW_KIB":   "32",
			"SLASHOBSERVE_AGENT_WORKERS":             "64",
			"SLASHOBSERVE_AGENT_INVESTIGATION_CALLS": "50",
			"SLASHOBSERVE_AGENT_INVESTIGATION_LOOP":  "false",
			"SLASHOBSERVE_AGENT_FINDING_GROUNDING":   "off",
			"SLASHOBSERVE_AGENT_INVESTIGATION_BRIEF": "off",
			"SLASHOBSERVE_AGENT_RUN_MAX_COST_USD":    "2.5",
			"SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD":  "1000000",
			"SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS": "2000",
			"SLASHOBSERVE_AGENT_CODE_MODE":           "true",
		}, func(c config.Config) any { return []any{c.Agent, c.Workspace} }, []any{config.Agent{
			SessionRenewBytes: 32 << 10, Workers: 64, InvestigationCalls: 50, InvestigationCallsMax: 50,
			FindingGrounding: "off", CodeMode: true,
		}, config.WorkspaceSettings{
			ActivityRetention: 4320 * time.Hour, AgentRunTimeout: time.Minute, AgentRunMaxCostUSD: 2.5, AgentDailyMaxCostUSD: 1000000, AgentRunMaxModelCalls: 2000, BuiltinAgent: true, PrivateChatResponders: allPrivateChatResponders,
		}}},
		{"investigation calls and max", map[string]string{"SLASHOBSERVE_AGENT_INVESTIGATION_CALLS": "6", "SLASHOBSERVE_AGENT_INVESTIGATION_CALLS_MAX": "60", "SLASHOBSERVE_AGENT_INVESTIGATION_BRIEF": "on", "SLASHOBSERVE_AGENT_FINDING_GROUNDING": "enforce"}, func(c config.Config) any {
			return []any{c.Agent.InvestigationCalls, c.Agent.InvestigationCallsMax, c.Agent.InvestigationBrief, c.Agent.FindingGrounding}
		}, []any{6, 60, true, "enforce"}},
		{"no limits", map[string]string{"SLASHOBSERVE_AGENT_RUN_TIMEOUT": "0", "SLASHOBSERVE_AGENT_RUN_MAX_COST_USD": "0"}, func(c config.Config) any { return [2]any{c.Workspace.AgentRunTimeout, c.Workspace.AgentRunMaxCostUSD} }, [2]any{time.Duration(0), 0.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.read(mustLoad(t, tc.vars)); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestBrowserSignIn(t *testing.T) {
	t.Parallel()
	cfg := mustLoad(t, with(signIn,
		"SLASHOBSERVE_OIDC_INTERNAL_URL", "http://Dex:5556",
		"SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS", "Example.com, example.com,b.example.org",
		"SLASHOBSERVE_AUTH_PROVIDER_NAME", strings.Repeat("é", 64),
		"SLASHOBSERVE_ADMIN_EMAILS", " Ada@Example.com,,ada@example.com, bob@example.com",
		"SLASHOBSERVE_OIDC_GROUP_ROLES", "ops=Admin, team=a=editor ,, readers = viewer, pay=Payments:Admin",
	))
	got := []any{cfg.BrowserSignIn, cfg.OIDCIssuerURL, cfg.OIDCInternalURL.String(), cfg.OIDCClientID, cfg.OIDCClientSecret.Reveal(), cfg.AllowedEmailDomains, cfg.AllowAnyEmailDomain, cfg.AuthProviderName, cfg.AdminEmails, cfg.OIDCGroupRoles}
	want := []any{true, "https://id.example.com/realms/main", "http://dex:5556", "slashobserve", "oidc-secret", []string{"example.com", "b.example.org"}, false, strings.Repeat("é", 64),
		[]string{"ada@example.com", "bob@example.com"},
		[]config.GroupRoleSetting{{Group: "ops", Role: "admin"}, {Group: "team=a", Role: "editor"}, {Group: "readers", Role: "viewer"}, {Group: "pay", Role: "admin", Workspace: "payments"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v\nwant %#v", got, want)
	}
	anyDomain := mustLoad(t, with(signIn, "SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS", "*"))
	if !anyDomain.AllowAnyEmailDomain || anyDomain.AllowedEmailDomains != nil {
		t.Errorf("* = %v %v", anyDomain.AllowAnyEmailDomain, anyDomain.AllowedEmailDomains)
	}
}

func TestAuditExportHeaders(t *testing.T) {
	t.Parallel()
	headers := writeFile(t, "headers", "\nAuthorization: Bearer abc:def\n  x-scope-orgid :\ttenant\t1 \n")
	cfg := mustLoad(t, map[string]string{"SLASHOBSERVE_AUDIT_OTLP_ENDPOINT": "http://collector:4318/v1/logs", "SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE": headers})
	got := map[string]string{}
	for k, v := range cfg.AuditExport.Headers {
		got[k] = v.Reveal()
	}
	if want := map[string]string{"Authorization": "Bearer abc:def", "X-Scope-Orgid": "tenant\t1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("headers = %v, want %v", got, want)
	}
}

func TestRefusedValues(t *testing.T) {
	t.Parallel()
	emptyKey := writeFile(t, "empty-key", " \n")
	badPrices := writeFile(t, "prices.yaml", "models: {}\n---\nmodels: {}\n")
	dir := t.TempDir()
	missing := filepath.Join(dir, "missing")
	headers := func(content string) string { return writeFile(t, "headers", content) }
	endpoint := "SLASHOBSERVE_AUDIT_OTLP_ENDPOINT"
	headersFile := "SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE"
	manyDomains := make([]string, 101)
	manyEmails := make([]string, 101)
	manyRoles := make([]string, 101)
	manyModels := make([]string, 20)
	for i := range manyDomains {
		manyDomains[i] = "d" + strconv.Itoa(i) + ".example.com"
		manyEmails[i] = "u" + strconv.Itoa(i) + "@example.com"
		manyRoles[i] = "g" + strconv.Itoa(i) + "=viewer"
	}
	for i := range manyModels {
		manyModels[i] = "m" + strconv.Itoa(i)
	}
	openai := map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "openai", "SLASHOBSERVE_LLM_MODEL": "m"}
	cases := []struct {
		name string
		vars map[string]string
		want string
	}{
		{"database url", map[string]string{"SLASHOBSERVE_DATABASE_URL": " "}, "SLASHOBSERVE_DATABASE_URL is required"},
		{"addr without port", map[string]string{"SLASHOBSERVE_HTTP_ADDR": "8080"}, "SLASHOBSERVE_HTTP_ADDR: address 8080: missing port in address"},
		{"addr port 0", map[string]string{"SLASHOBSERVE_HTTP_ADDR": ":0"}, `SLASHOBSERVE_HTTP_ADDR: port must be a number between 1 and 65535, got "0"`},
		{"addr port too high", map[string]string{"SLASHOBSERVE_HTTP_ADDR": ":65536"}, `SLASHOBSERVE_HTTP_ADDR: port must be a number between 1 and 65535, got "65536"`},
		{"addr named port", map[string]string{"SLASHOBSERVE_HTTP_ADDR": ":http"}, `SLASHOBSERVE_HTTP_ADDR: port must be a number between 1 and 65535, got "http"`},
		{"log level", map[string]string{"SLASHOBSERVE_LOG_LEVEL": "loud"}, `SLASHOBSERVE_LOG_LEVEL: slog: level string "loud": unknown name`},
		{"log format", map[string]string{"SLASHOBSERVE_LOG_FORMAT": "xml"}, `SLASHOBSERVE_LOG_FORMAT: must be json or text, got "xml"`},
		{"public url missing", map[string]string{"SLASHOBSERVE_PUBLIC_URL": ""}, "SLASHOBSERVE_PUBLIC_URL is required"},
		{"public url scheme", map[string]string{"SLASHOBSERVE_PUBLIC_URL": "ftp://observe.example.com"}, "SLASHOBSERVE_PUBLIC_URL: must be an absolute http or https URL"},
		{"public url relative", map[string]string{"SLASHOBSERVE_PUBLIC_URL": "observe.example.com"}, "SLASHOBSERVE_PUBLIC_URL: must be an absolute http or https URL"},
		{"public url no hostname", map[string]string{"SLASHOBSERVE_PUBLIC_URL": "https://:443"}, "SLASHOBSERVE_PUBLIC_URL: must be an absolute http or https URL"},
		{"public url unparsable", map[string]string{"SLASHOBSERVE_PUBLIC_URL": "https://exa mple.com/%zz"}, "SLASHOBSERVE_PUBLIC_URL: must be an absolute http or https URL"},
		{"public url path", map[string]string{"SLASHOBSERVE_PUBLIC_URL": "https://observe.example.com/app"}, "SLASHOBSERVE_PUBLIC_URL: must not have a path"},
		{"public url query", map[string]string{"SLASHOBSERVE_PUBLIC_URL": "https://observe.example.com/?a=1"}, "SLASHOBSERVE_PUBLIC_URL: must not have a query, fragment or user info"},
		{"public url empty query", map[string]string{"SLASHOBSERVE_PUBLIC_URL": "https://observe.example.com?"}, "SLASHOBSERVE_PUBLIC_URL: must not have a query, fragment or user info"},
		{"public url fragment", map[string]string{"SLASHOBSERVE_PUBLIC_URL": "https://observe.example.com#top"}, "SLASHOBSERVE_PUBLIC_URL: must not have a query, fragment or user info"},
		{"public url user", map[string]string{"SLASHOBSERVE_PUBLIC_URL": "https://admin@observe.example.com"}, "SLASHOBSERVE_PUBLIC_URL: must not have a query, fragment or user info"},
		{"oidc partial", map[string]string{"SLASHOBSERVE_OIDC_CLIENT_ID": "x"}, "SLASHOBSERVE_OIDC_ISSUER_URL, SLASHOBSERVE_OIDC_CLIENT_SECRET: set all of SLASHOBSERVE_OIDC_ISSUER_URL, SLASHOBSERVE_OIDC_CLIENT_ID, SLASHOBSERVE_OIDC_CLIENT_SECRET for browser sign-in, or none of them for a server that only takes keys"},
		{"sign-in settings without oidc", map[string]string{"SLASHOBSERVE_OIDC_INTERNAL_URL": "http://dex", "SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS": "*", "SLASHOBSERVE_ADMIN_EMAILS": "a@b.c", "SLASHOBSERVE_OIDC_GROUP_ROLES": "g=admin", "SLASHOBSERVE_AUTH_PROVIDER_NAME": "Okta"}, "SLASHOBSERVE_OIDC_INTERNAL_URL, SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS, SLASHOBSERVE_ADMIN_EMAILS, SLASHOBSERVE_OIDC_GROUP_ROLES, SLASHOBSERVE_AUTH_PROVIDER_NAME: only browser sign-in reads them; set all of SLASHOBSERVE_OIDC_ISSUER_URL, SLASHOBSERVE_OIDC_CLIENT_ID, SLASHOBSERVE_OIDC_CLIENT_SECRET, or remove them for a server that only takes keys"},
		{"oidc issuer", with(signIn, "SLASHOBSERVE_OIDC_ISSUER_URL", "id.example.com"), "SLASHOBSERVE_OIDC_ISSUER_URL: must be an absolute http or https URL"},
		{"oidc internal url", with(signIn, "SLASHOBSERVE_OIDC_INTERNAL_URL", "http://dex:5556/dex"), "SLASHOBSERVE_OIDC_INTERNAL_URL: must not have a path"},
		{"email domains required", with(signIn, "SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS", ""), "SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS is required; list the allowed domains or set it to * to allow every account"},
		{"email domains with *", with(signIn, "SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS", "example.com,*"), "SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS: * cannot be combined with domains"},
		{"email domain invalid", with(signIn, "SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS", "example.com,localhost"), `SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS: invalid domain "localhost"`},
		{"email domains empty", with(signIn, "SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS", " , "), "SLASHOBSERVE_AUTH_ALLOWED_EMAIL_DOMAINS: at least one domain is required"},
		{"provider name", with(signIn, "SLASHOBSERVE_AUTH_PROVIDER_NAME", strings.Repeat("x", 65)), "SLASHOBSERVE_AUTH_PROVIDER_NAME: must be at most 64 characters"},
		{"admin email", with(signIn, "SLASHOBSERVE_ADMIN_EMAILS", "a@example.com, nobody"), "SLASHOBSERVE_ADMIN_EMAILS: entry 2 is not an email address"},
		{"admin email empty local", with(signIn, "SLASHOBSERVE_ADMIN_EMAILS", "@example.com"), "SLASHOBSERVE_ADMIN_EMAILS: entry 1 is not an email address"},
		{"admin email two ats", with(signIn, "SLASHOBSERVE_ADMIN_EMAILS", "a@b@example.com"), "SLASHOBSERVE_ADMIN_EMAILS: entry 1 is not an email address"},
		{"admin emails too many", with(signIn, "SLASHOBSERVE_ADMIN_EMAILS", strings.Join(manyEmails, ",")), "SLASHOBSERVE_ADMIN_EMAILS: at most 100 entries, got 101"},
		{"group role shape", with(signIn, "SLASHOBSERVE_OIDC_GROUP_ROLES", "ops"), "SLASHOBSERVE_OIDC_GROUP_ROLES: entry 1 must be group=role"},
		{"group name", with(signIn, "SLASHOBSERVE_OIDC_GROUP_ROLES", "ok=viewer, =admin"), "SLASHOBSERVE_OIDC_GROUP_ROLES: entry 2 needs a group name of 1 to 256 bytes without control characters"},
		{"group name control", with(signIn, "SLASHOBSERVE_OIDC_GROUP_ROLES", "a\x01b=admin"), "SLASHOBSERVE_OIDC_GROUP_ROLES: entry 1 needs a group name of 1 to 256 bytes without control characters"},
		{"group name long", with(signIn, "SLASHOBSERVE_OIDC_GROUP_ROLES", strings.Repeat("g", 257)+"=admin"), "SLASHOBSERVE_OIDC_GROUP_ROLES: entry 1 needs a group name of 1 to 256 bytes without control characters"},
		{"group role", with(signIn, "SLASHOBSERVE_OIDC_GROUP_ROLES", "ops=Owner"), `SLASHOBSERVE_OIDC_GROUP_ROLES: entry 1 has role "owner", want one of admin, editor, commenter, viewer`},
		{"group role workspace", with(signIn, "SLASHOBSERVE_OIDC_GROUP_ROLES", "ops=pay--ments:admin"), `SLASHOBSERVE_OIDC_GROUP_ROLES: entry 1 names workspace "pay--ments", want lowercase letters, digits and single hyphens`},
		{"group role workspace role", with(signIn, "SLASHOBSERVE_OIDC_GROUP_ROLES", "ops=payments:owner"), `SLASHOBSERVE_OIDC_GROUP_ROLES: entry 1 has role "owner", want one of admin, editor, commenter, viewer`},
		{"workspaces mode", map[string]string{"SLASHOBSERVE_WORKSPACES": "Multi"}, `SLASHOBSERVE_WORKSPACES: must be single or multi, got "Multi"`},
		{"built-in agent", map[string]string{"SLASHOBSERVE_BUILTIN_AGENT": "maybe"}, `SLASHOBSERVE_BUILTIN_AGENT: must be on or off, got "maybe"`},
		{"group roles too many", with(signIn, "SLASHOBSERVE_OIDC_GROUP_ROLES", strings.Join(manyRoles, ",")), "SLASHOBSERVE_OIDC_GROUP_ROLES: at most 100 entries, got 101"},
		{"session ttl unit", map[string]string{"SLASHOBSERVE_SESSION_TTL": "7d"}, `SLASHOBSERVE_SESSION_TTL: time: unknown unit "d" in duration "7d"`},
		{"session ttl short", map[string]string{"SLASHOBSERVE_SESSION_TTL": "4m59s"}, `SLASHOBSERVE_SESSION_TTL: must be between 5m0s and 720h0m0s, got "4m59s"`},
		{"session ttl long", map[string]string{"SLASHOBSERVE_SESSION_TTL": "721h"}, `SLASHOBSERVE_SESSION_TTL: must be between 5m0s and 720h0m0s, got "721h"`},
		{"cli session ttl unit", map[string]string{"SLASHOBSERVE_CLI_SESSION_TTL": "1d"}, `SLASHOBSERVE_CLI_SESSION_TTL: time: unknown unit "d" in duration "1d"`},
		{"cli session ttl short", map[string]string{"SLASHOBSERVE_CLI_SESSION_TTL": "1m"}, `SLASHOBSERVE_CLI_SESSION_TTL: must be between 5m0s and SLASHOBSERVE_SESSION_TTL (168h0m0s), got "1m"`},
		{"cli session ttl past the session", map[string]string{"SLASHOBSERVE_SESSION_TTL": "24h", "SLASHOBSERVE_CLI_SESSION_TTL": "25h"}, `SLASHOBSERVE_CLI_SESSION_TTL: must be between 5m0s and SLASHOBSERVE_SESSION_TTL (24h0m0s), got "25h"`},
		{"activity retention", map[string]string{"SLASHOBSERVE_ACTIVITY_RETENTION": "23h"}, `SLASHOBSERVE_ACTIVITY_RETENTION: must be between 24h0m0s and 87600h0m0s, got "23h"`},
		{"activity retention unparsable", map[string]string{"SLASHOBSERVE_ACTIVITY_RETENTION": "forever"}, `SLASHOBSERVE_ACTIVITY_RETENTION: time: invalid duration "forever"`},
		{"audit retention", map[string]string{"SLASHOBSERVE_AUDIT_RETENTION": "87601h"}, `SLASHOBSERVE_AUDIT_RETENTION: must be between 24h0m0s and 87600h0m0s, got "87601h"`},
		{"audit headers without endpoint", map[string]string{headersFile: "/x"}, "SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE requires SLASHOBSERVE_AUDIT_OTLP_ENDPOINT"},
		{"audit endpoint", map[string]string{endpoint: "https://otlp.example.com/v1/logs?x=1"}, "SLASHOBSERVE_AUDIT_OTLP_ENDPOINT: must not have a query, fragment or user info"},
		{"audit endpoint relative", map[string]string{endpoint: "/v1/logs"}, "SLASHOBSERVE_AUDIT_OTLP_ENDPOINT: must be an absolute http or https URL"},
		{"audit headers missing", map[string]string{endpoint: "https://o.example.com", headersFile: missing}, "SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE: cannot read the file: open " + missing + ": no such file or directory"},
		{"audit headers directory", map[string]string{endpoint: "https://o.example.com", headersFile: dir}, "SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE: cannot read the file: read " + dir + ": is a directory"},
		{"audit header shape", map[string]string{endpoint: "https://o.example.com", headersFile: headers("A: 1\nno colon\n")}, "SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE: line 2: must be a header name, a colon and a value"},
		{"audit header name", map[string]string{endpoint: "https://o.example.com", headersFile: headers("Bad Name: 1\n")}, "SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE: line 1: must be a header name, a colon and a value"},
		{"audit header empty value", map[string]string{endpoint: "https://o.example.com", headersFile: headers("A:  \n")}, `SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE: line 1: the value of header "A" is empty or holds a control character`},
		{"audit header control", map[string]string{endpoint: "https://o.example.com", headersFile: headers("A: x\x7fy\n")}, `SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE: line 1: the value of header "A" is empty or holds a control character`},
		{"audit header twice", map[string]string{endpoint: "https://o.example.com", headersFile: headers("x-token: 1\n\nX-Token: 2\n")}, `SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE: line 3: header "X-Token" is already set on line 1`},
		{"audit headers none", map[string]string{endpoint: "https://o.example.com", headersFile: headers("\n\n")}, "SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE: the file has no header"},
		{"audit header too long", map[string]string{endpoint: "https://o.example.com", headersFile: headers("A: " + strings.Repeat("v", 70000) + "\n")}, "SLASHOBSERVE_AUDIT_OTLP_HEADERS_FILE: cannot read the file: bufio.Scanner: token too long"},
		{"contract check", map[string]string{"SLASHOBSERVE_API_CONTRACT_CHECK": "yes"}, `SLASHOBSERVE_API_CONTRACT_CHECK: must be true or false, got "yes"`},
		{"provider", map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "Gemini"}, `SLASHOBSERVE_LLM_PROVIDER: must be anthropic, openai or replay, got "gemini"`},
		{"anthropic key", map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "anthropic"}, "SLASHOBSERVE_LLM_API_KEY or SLASHOBSERVE_LLM_API_KEY_FILE is required when SLASHOBSERVE_LLM_PROVIDER is anthropic"},
		{"openai model", map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "openai"}, "SLASHOBSERVE_LLM_MODEL is required when SLASHOBSERVE_LLM_PROVIDER is openai"},
		{"replay dir", map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "replay"}, "SLASHOBSERVE_LLM_REPLAY_DIR is required when SLASHOBSERVE_LLM_PROVIDER is replay"},
		{"key and key file", with(openai, "SLASHOBSERVE_LLM_API_KEY", "k", "SLASHOBSERVE_LLM_API_KEY_FILE", "/k"), "SLASHOBSERVE_LLM_API_KEY and SLASHOBSERVE_LLM_API_KEY_FILE are mutually exclusive"},
		{"key file missing", with(openai, "SLASHOBSERVE_LLM_API_KEY_FILE", missing), "SLASHOBSERVE_LLM_API_KEY_FILE: cannot read the file: open " + missing + ": no such file or directory"},
		{"key file empty", with(openai, "SLASHOBSERVE_LLM_API_KEY_FILE", emptyKey), "SLASHOBSERVE_LLM_API_KEY_FILE: the file is empty"},
		{"base url", map[string]string{"SLASHOBSERVE_LLM_BASE_URL": "https://u:p" + "@llm.example.com"}, "SLASHOBSERVE_LLM_BASE_URL: must not have a query, fragment or user info"},
		{"base url scheme", map[string]string{"SLASHOBSERVE_LLM_BASE_URL": "unix:///run/llm.sock"}, "SLASHOBSERVE_LLM_BASE_URL: must be an absolute http or https URL"},
		{"anthropic effort", map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "anthropic", "SLASHOBSERVE_LLM_API_KEY": "k", "SLASHOBSERVE_LLM_EFFORT": "none"}, `SLASHOBSERVE_LLM_EFFORT: for provider anthropic must be one of low, medium, high, xhigh, max, got "none"`},
		{"openai effort", with(openai, "SLASHOBSERVE_LLM_EFFORT", "max"), `SLASHOBSERVE_LLM_EFFORT: for provider openai must be one of none, minimal, low, medium, high, xhigh, got "max"`},
		{"max tokens low", map[string]string{"SLASHOBSERVE_LLM_MAX_TOKENS": "1023"}, `SLASHOBSERVE_LLM_MAX_TOKENS: must be a number between 1024 and 64000, got "1023"`},
		{"max tokens text", map[string]string{"SLASHOBSERVE_LLM_MAX_TOKENS": "many"}, `SLASHOBSERVE_LLM_MAX_TOKENS: must be a number between 1024 and 64000, got "many"`},
		{"request timeout short", map[string]string{"SLASHOBSERVE_LLM_REQUEST_TIMEOUT": "9s"}, `SLASHOBSERVE_LLM_REQUEST_TIMEOUT: must be 0 or between 10s and 1h0m0s, got "9s"`},
		{"idle timeout long", map[string]string{"SLASHOBSERVE_LLM_IDLE_TIMEOUT": "61m"}, `SLASHOBSERVE_LLM_IDLE_TIMEOUT: must be 0 or between 10s and 1h0m0s, got "61m"`},
		{"idle timeout unparsable", map[string]string{"SLASHOBSERVE_LLM_IDLE_TIMEOUT": "3"}, `SLASHOBSERVE_LLM_IDLE_TIMEOUT: time: missing unit in duration "3"`},
		{"prices file missing", map[string]string{"SLASHOBSERVE_LLM_PRICES_FILE": missing}, "SLASHOBSERVE_LLM_PRICES_FILE: open " + missing + ": no such file or directory"},
		{"prices file broken", map[string]string{"SLASHOBSERVE_LLM_PRICES_FILE": badPrices}, "SLASHOBSERVE_LLM_PRICES_FILE: " + badPrices + ": multiple YAML documents are not supported"},
		{"models without provider", map[string]string{"SLASHOBSERVE_LLM_MODELS": "m"}, "SLASHOBSERVE_LLM_MODELS needs SLASHOBSERVE_LLM_PROVIDER"},
		{"models without model", map[string]string{"SLASHOBSERVE_LLM_PROVIDER": "replay", "SLASHOBSERVE_LLM_REPLAY_DIR": "/r", "SLASHOBSERVE_LLM_MODELS": "m"}, "SLASHOBSERVE_LLM_MODELS needs SLASHOBSERVE_LLM_MODEL, the default model"},
		{"models empty entry", with(openai, "SLASHOBSERVE_LLM_MODELS", "a,,b"), "SLASHOBSERVE_LLM_MODELS: a model name is empty"},
		{"models long entry", with(openai, "SLASHOBSERVE_LLM_MODELS", strings.Repeat("m", 201)), "SLASHOBSERVE_LLM_MODELS: a model name is longer than 200 bytes"},
		{"models space", with(openai, "SLASHOBSERVE_LLM_MODELS", "my model"), `SLASHOBSERVE_LLM_MODELS: model "my model" holds a space or a character outside printable ASCII`},
		{"models non-ascii", with(openai, "SLASHOBSERVE_LLM_MODELS", "modèle"), `SLASHOBSERVE_LLM_MODELS: model "modèle" holds a space or a character outside printable ASCII`},
		{"models too many", with(openai, "SLASHOBSERVE_LLM_MODELS", strings.Join(manyModels, ",")), "SLASHOBSERVE_LLM_MODELS: at most 19 models besides SLASHOBSERVE_LLM_MODEL, got 20"},
		{"provider errors", map[string]string{"SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS": "1"}, `SLASHOBSERVE_LLM_LOG_PROVIDER_ERRORS: must be true or false, got "1"`},
		{"run timeout", map[string]string{"SLASHOBSERVE_AGENT_RUN_TIMEOUT": "59s"}, `SLASHOBSERVE_AGENT_RUN_TIMEOUT: must be 0 or at least 1m0s, got "59s"`},
		{"session renew", map[string]string{"SLASHOBSERVE_AGENT_SESSION_RENEW_KIB": "4097"}, `SLASHOBSERVE_AGENT_SESSION_RENEW_KIB: must be a number of KiB between 32 and 4096, got "4097"`},
		{"workers zero", map[string]string{"SLASHOBSERVE_AGENT_WORKERS": "0"}, `SLASHOBSERVE_AGENT_WORKERS: must be a whole number from 1 to 64, got "0"`},
		{"workers text", map[string]string{"SLASHOBSERVE_AGENT_WORKERS": "eight"}, `SLASHOBSERVE_AGENT_WORKERS: must be a whole number from 1 to 64, got "eight"`},
		{"investigation calls", map[string]string{"SLASHOBSERVE_AGENT_INVESTIGATION_CALLS": "5"}, `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS: must be a whole number from 6 to 60, got "5"`},
		{"investigation max below calls", map[string]string{"SLASHOBSERVE_AGENT_INVESTIGATION_CALLS": "30", "SLASHOBSERVE_AGENT_INVESTIGATION_CALLS_MAX": "29"}, `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS_MAX: must be a whole number from 30, and not below SLASHOBSERVE_AGENT_INVESTIGATION_CALLS, to 60, got "29"`},
		{"investigation max high", map[string]string{"SLASHOBSERVE_AGENT_INVESTIGATION_CALLS_MAX": "61"}, `SLASHOBSERVE_AGENT_INVESTIGATION_CALLS_MAX: must be a whole number from 6, and not below SLASHOBSERVE_AGENT_INVESTIGATION_CALLS, to 60, got "61"`},
		{"investigation loop", map[string]string{"SLASHOBSERVE_AGENT_INVESTIGATION_LOOP": "on"}, `SLASHOBSERVE_AGENT_INVESTIGATION_LOOP: must be true or false, got "on"`},
		{"grounding report", map[string]string{"SLASHOBSERVE_AGENT_FINDING_GROUNDING": "report"}, "SLASHOBSERVE_AGENT_FINDING_GROUNDING: report is no longer a mode, because the agent sends an ungrounded finding back or stores it as it is; use enforce, the default, or off"},
		{"grounding unknown", map[string]string{"SLASHOBSERVE_AGENT_FINDING_GROUNDING": "strict"}, `SLASHOBSERVE_AGENT_FINDING_GROUNDING: must be off or enforce, got "strict"`},
		{"brief", map[string]string{"SLASHOBSERVE_AGENT_INVESTIGATION_BRIEF": "true"}, `SLASHOBSERVE_AGENT_INVESTIGATION_BRIEF: must be on or off, got "true"`},
		{"code mode", map[string]string{"SLASHOBSERVE_AGENT_CODE_MODE": "on"}, `SLASHOBSERVE_AGENT_CODE_MODE: must be true or false, got "on"`},
		{"run cost negative", map[string]string{"SLASHOBSERVE_AGENT_RUN_MAX_COST_USD": "-1"}, `SLASHOBSERVE_AGENT_RUN_MAX_COST_USD: must be a number of US dollars above 0 and at most 10000, or 0 for no limit, got "-1"`},
		{"run cost high", map[string]string{"SLASHOBSERVE_AGENT_RUN_MAX_COST_USD": "10000.01"}, `SLASHOBSERVE_AGENT_RUN_MAX_COST_USD: must be a number of US dollars above 0 and at most 10000, or 0 for no limit, got "10000.01"`},
		{"run cost nan", map[string]string{"SLASHOBSERVE_AGENT_RUN_MAX_COST_USD": "NaN"}, `SLASHOBSERVE_AGENT_RUN_MAX_COST_USD: must be a number of US dollars above 0 and at most 10000, or 0 for no limit, got "NaN"`},
		{"daily cost inf", map[string]string{"SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD": "+Inf"}, `SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD: must be a number of US dollars above 0 and at most 1000000, or 0 for no limit, got "+Inf"`},
		{"daily cost text", map[string]string{"SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD": "$5"}, `SLASHOBSERVE_AGENT_DAILY_MAX_COST_USD: must be a number of US dollars above 0 and at most 1000000, or 0 for no limit, got "$5"`},
		{"model calls low", map[string]string{"SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS": "19"}, `SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS: must be a whole number from 20 to 2000, got "19"`},
		{"model calls high", map[string]string{"SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS": "2001"}, `SLASHOBSERVE_AGENT_RUN_MAX_MODEL_CALLS: must be a whole number from 20 to 2000, got "2001"`},
		{"outbound pattern", map[string]string{"SLASHOBSERVE_OUTBOUND_DOMAINS": "ok.example.com, *.com"}, `SLASHOBSERVE_OUTBOUND_DOMAINS: "*.com": a wildcard must sit before a full domain, like *.example.com, not before a top-level name like *.com`},
		{"outbound too many", map[string]string{"SLASHOBSERVE_OUTBOUND_DOMAINS": strings.Join(manyDomains, ",")}, "SLASHOBSERVE_OUTBOUND_DOMAINS: at most 100 entries, got 101"},
		{"proxy text", map[string]string{"SLASHOBSERVE_TRUSTED_PROXIES": "10.0.0.1, proxy"}, `SLASHOBSERVE_TRUSTED_PROXIES: "proxy": not an IP address or a CIDR range`},
		{"proxy zone", map[string]string{"SLASHOBSERVE_TRUSTED_PROXIES": "fe80::1%eth0"}, `SLASHOBSERVE_TRUSTED_PROXIES: "fe80::1%eth0": not an IP address or a CIDR range`},
		{"proxy zone range", map[string]string{"SLASHOBSERVE_TRUSTED_PROXIES": "fe80::1%eth0/64"}, `SLASHOBSERVE_TRUSTED_PROXIES: "fe80::1%eth0/64": not an IP address or a CIDR range`},
		{"proxy bits", map[string]string{"SLASHOBSERVE_TRUSTED_PROXIES": "10.0.0.0/33"}, `SLASHOBSERVE_TRUSTED_PROXIES: "10.0.0.0/33": not an IP address or a CIDR range`},
		{"proxy everything", map[string]string{"SLASHOBSERVE_TRUSTED_PROXIES": "0.0.0.0/0"}, `SLASHOBSERVE_TRUSTED_PROXIES: "0.0.0.0/0": a range with no network bits would trust every address`},
		{"proxy everything mapped", map[string]string{"SLASHOBSERVE_TRUSTED_PROXIES": "::ffff:0.0.0.0/90"}, `SLASHOBSERVE_TRUSTED_PROXIES: "::ffff:0.0.0.0/90": a range with no network bits would trust every address`},
		{"secret key short", map[string]string{"SLASHOBSERVE_SECRET_KEY": strings.Repeat("ab", 31)}, "SLASHOBSERVE_SECRET_KEY: must be at least 32 bytes written as hex or base64"},
		{"secret key text", map[string]string{"SLASHOBSERVE_SECRET_KEY": strings.Repeat("not hex! ", 8)}, "SLASHOBSERVE_SECRET_KEY: must be at least 32 bytes written as hex or base64"},
		{"backfill check", map[string]string{"SLASHOBSERVE_BACKFILL_CHECK": "skip"}, `SLASHOBSERVE_BACKFILL_CHECK: must be stop or warn, got "skip"`},
		{"metrics", map[string]string{"SLASHOBSERVE_METRICS": "off"}, `SLASHOBSERVE_METRICS: must be true or false, got "off"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := load(t, tc.vars)
			switch {
			case err == nil:
				t.Fatalf("no error, want %q", tc.want)
			case err.Error() != tc.want:
				t.Errorf("err = %q\nwant  %q", err, tc.want)
			}
		})
	}
}

func TestEveryProblemIsReportedAtOnce(t *testing.T) {
	t.Parallel()
	_, err := config.Load(lookupOf(map[string]string{"SLASHOBSERVE_LOG_FORMAT": "xml", "SLASHOBSERVE_METRICS": "no"}))
	want := strings.Join([]string{
		"SLASHOBSERVE_DATABASE_URL is required",
		`SLASHOBSERVE_LOG_FORMAT: must be json or text, got "xml"`,
		"SLASHOBSERVE_PUBLIC_URL is required",
		`SLASHOBSERVE_METRICS: must be true or false, got "no"`,
	}, "\n")
	if err == nil || err.Error() != want {
		t.Errorf("err = %v\nwant %s", err, want)
	}
}

func TestHTTPAddrIsReadAlone(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		value, want, err string
	}{
		{"", ":8080", ""},
		{"[::1]:9000", "[::1]:9000", ""},
		{"localhost", "localhost", "SLASHOBSERVE_HTTP_ADDR: address localhost: missing port in address"},
	} {
		got, err := config.HTTPAddr(lookupOf(map[string]string{"SLASHOBSERVE_HTTP_ADDR": tc.value}))
		if got != tc.want || (err == nil) != (tc.err == "") || (err != nil && err.Error() != tc.err) {
			t.Errorf("HTTPAddr(%q) = %q, %v", tc.value, got, err)
		}
	}
}

func TestEachProviderListsItsOwnEffortsAndReplayTakesAnthropics(t *testing.T) {
	cases := map[string][]string{
		config.LLMProviderAnthropic: {"low", "medium", "high", "xhigh", "max"},
		config.LLMProviderOpenAI:    {"none", "minimal", "low", "medium", "high", "xhigh"},
		config.LLMProviderReplay:    {"low", "medium", "high", "xhigh", "max"},
		"unknown":                   nil,
	}
	for provider, want := range cases {
		if got := config.LLMEfforts(provider); !reflect.DeepEqual(got, want) {
			t.Errorf("LLMEfforts(%q) = %v, want %v", provider, got, want)
		}
	}
	efforts := config.LLMEfforts(config.LLMProviderAnthropic)
	efforts[0] = "changed"
	if got := config.LLMEfforts(config.LLMProviderAnthropic)[0]; got != "low" {
		t.Errorf("a caller changed the provider's list: first effort = %q", got)
	}
}

var allPrivateChatResponders = config.PrivateChatResponders{ConnectedAgents: true, ServiceAccounts: true, A2AAgents: true}
