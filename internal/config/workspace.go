package config

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	KeyActivityRetention     = "activity_retention"
	KeyAgentRunTimeout       = "agent_run_timeout"
	KeyAgentRunMaxCostUSD    = "agent_run_max_cost_usd"
	KeyAgentDailyMaxCostUSD  = "agent_daily_max_cost_usd"
	KeyAgentRunMaxModelCalls = "agent_run_max_model_calls"
)

var ErrUnknownWorkspaceSetting = errors.New("unknown workspace setting")

type WorkspaceSettings struct {
	ActivityRetention     time.Duration
	AgentRunTimeout       time.Duration
	AgentRunMaxCostUSD    float64
	AgentDailyMaxCostUSD  float64
	AgentRunMaxModelCalls int
}

type workspaceSetting struct {
	key   string
	env   string
	apply func(name, raw string, into *WorkspaceSettings) error
}

var workspaceSettingTable = []workspaceSetting{
	{KeyActivityRetention, envActivityRetention, func(name, raw string, into *WorkspaceSettings) error {
		v, err := parseRetention(name, raw, minActivityRetention, maxActivityRetention)
		if err == nil {
			into.ActivityRetention = v
		}
		return err
	}},
	{KeyAgentRunTimeout, envAgentRunTimeout, func(name, raw string, into *WorkspaceSettings) error {
		v, err := parseTimeout(name, raw, defaultAgentRunTimeout, minAgentRunTimeout, 0)
		if err == nil {
			into.AgentRunTimeout = v
		}
		return err
	}},
	{KeyAgentRunMaxCostUSD, envAgentRunMaxCostUSD, func(name, raw string, into *WorkspaceSettings) error {
		v, err := parseCostLimit(name, raw, maxAgentRunCostUSD)
		if err == nil {
			into.AgentRunMaxCostUSD = v
		}
		return err
	}},
	{KeyAgentDailyMaxCostUSD, envAgentDailyMaxCostUSD, func(name, raw string, into *WorkspaceSettings) error {
		v, err := parseCostLimit(name, raw, maxAgentDailyCostUSD)
		if err == nil {
			into.AgentDailyMaxCostUSD = v
		}
		return err
	}},
	{KeyAgentRunMaxModelCalls, envAgentRunMaxModelCalls, func(name, raw string, into *WorkspaceSettings) error {
		n, err := strconv.Atoi(raw)
		if err != nil || n < minAgentRunModelCalls || n > maxAgentRunModelCalls {
			return fmt.Errorf("%s: must be a whole number from %d to %d, got %q", name, minAgentRunModelCalls, maxAgentRunModelCalls, raw)
		}
		into.AgentRunMaxModelCalls = n
		return nil
	}},
}

func DefaultWorkspaceSettings() WorkspaceSettings {
	return WorkspaceSettings{ActivityRetention: defaultActivityRetention, AgentRunTimeout: defaultAgentRunTimeout}
}

func WorkspaceSettingKeys() []string {
	keys := make([]string, len(workspaceSettingTable))
	for i, s := range workspaceSettingTable {
		keys[i] = s.key
	}
	return keys
}

func WorkspaceSettingEnv(key string) (string, bool) {
	i := slices.IndexFunc(workspaceSettingTable, func(s workspaceSetting) bool { return s.key == key })
	if i < 0 {
		return "", false
	}
	return workspaceSettingTable[i].env, true
}

func (w WorkspaceSettings) With(key, raw string) (WorkspaceSettings, error) {
	i := slices.IndexFunc(workspaceSettingTable, func(s workspaceSetting) bool { return s.key == key })
	if i < 0 {
		return w, fmt.Errorf("%w: %q", ErrUnknownWorkspaceSetting, key)
	}
	err := workspaceSettingTable[i].apply(key, strings.TrimSpace(raw), &w)
	return w, err
}

func loadWorkspaceSettings(lookup func(string) (string, bool), cfg *Config) []error {
	var errs []error
	for _, s := range workspaceSettingTable {
		raw := get(lookup, s.env)
		if raw == "" {
			continue
		}
		if err := s.apply(s.env, raw, &cfg.Workspace); err != nil {
			errs = append(errs, err)
			continue
		}
		if cfg.WorkspaceFromEnv == nil {
			cfg.WorkspaceFromEnv = map[string]string{}
		}
		cfg.WorkspaceFromEnv[s.key] = raw
	}
	return errs
}
