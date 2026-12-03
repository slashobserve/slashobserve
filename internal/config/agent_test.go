package config

import (
	"strings"
	"testing"
)

func TestSessionRenewSetting(t *testing.T) {
	tests := []struct {
		name    string
		set     map[string]string
		want    int
		wantErr []string
	}{
		{name: "unset leaves the agent default", want: 0},
		{name: "default size", set: map[string]string{envAgentSessionRenewKiB: "256"}, want: 256 << 10},
		{name: "lowest", set: map[string]string{envAgentSessionRenewKiB: "32"}, want: 32 << 10},
		{name: "highest", set: map[string]string{envAgentSessionRenewKiB: "4096"}, want: 4096 << 10},
		{name: "below the lowest", set: map[string]string{envAgentSessionRenewKiB: "31"}, wantErr: []string{envAgentSessionRenewKiB + ": must be a number of KiB between 32 and 4096"}},
		{name: "above the highest", set: map[string]string{envAgentSessionRenewKiB: "4097"}, wantErr: []string{envAgentSessionRenewKiB + ": must be a number of KiB between 32 and 4096"}},
		{name: "negative", set: map[string]string{envAgentSessionRenewKiB: "-1"}, wantErr: []string{envAgentSessionRenewKiB}},
		{name: "not a number", set: map[string]string{envAgentSessionRenewKiB: "abc"}, wantErr: []string{envAgentSessionRenewKiB}},
		{name: "fraction", set: map[string]string{envAgentSessionRenewKiB: "1.5"}, wantErr: []string{envAgentSessionRenewKiB}},
		{
			name:    "reported next to an invalid run timeout",
			set:     map[string]string{envAgentSessionRenewKiB: "abc", envAgentRunTimeout: "soon"},
			wantErr: []string{envAgentSessionRenewKiB, envAgentRunTimeout},
		},
		{name: "valid next to a run timeout", set: map[string]string{envAgentSessionRenewKiB: "64", envAgentRunTimeout: "30m"}, want: 64 << 10},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(envOf(llmEnv(tt.set)))
			if len(tt.wantErr) > 0 {
				if err == nil {
					t.Fatal("Load succeeded, want an error")
				}
				for _, want := range tt.wantErr {
					if !strings.Contains(err.Error(), want) {
						t.Fatalf("Load error = %v, want it to contain %q", err, want)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.Agent.SessionRenewBytes != tt.want {
				t.Fatalf("SessionRenewBytes = %d, want %d", cfg.Agent.SessionRenewBytes, tt.want)
			}
		})
	}
}

func TestAgentWorkersSetting(t *testing.T) {
	const message = envAgentWorkers + ": must be a whole number from 1 to 64"
	tests := []struct {
		name    string
		set     map[string]string
		want    int
		wantErr string
	}{
		{name: "unset gives the default", want: 8},
		{name: "lowest", set: map[string]string{envAgentWorkers: "1"}, want: 1},
		{name: "highest", set: map[string]string{envAgentWorkers: "64"}, want: 64},
		{name: "zero", set: map[string]string{envAgentWorkers: "0"}, wantErr: message},
		{name: "above the highest", set: map[string]string{envAgentWorkers: "65"}, wantErr: message},
		{name: "negative", set: map[string]string{envAgentWorkers: "-1"}, wantErr: message},
		{name: "fraction", set: map[string]string{envAgentWorkers: "2.5"}, wantErr: message},
		{name: "not a number", set: map[string]string{envAgentWorkers: "abc"}, wantErr: message},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(envOf(llmEnv(tt.set)))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Load error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.Agent.Workers != tt.want {
				t.Fatalf("Workers = %d, want %d", cfg.Agent.Workers, tt.want)
			}
		})
	}
}

func TestAgentInvestigationCallsSetting(t *testing.T) {
	const message = envAgentInvestigationCalls + ": must be a whole number from 6 to 60"
	tests := []struct {
		name    string
		set     map[string]string
		want    int
		wantErr string
	}{
		{name: "unset leaves the limit to each task type", want: 0},
		{name: "raised", set: map[string]string{envAgentInvestigationCalls: "20"}, want: 20},
		{name: "lowest", set: map[string]string{envAgentInvestigationCalls: "6"}, want: 6},
		{name: "highest", set: map[string]string{envAgentInvestigationCalls: "60"}, want: 60},
		{name: "below the lowest", set: map[string]string{envAgentInvestigationCalls: "5"}, wantErr: message},
		{name: "above the highest", set: map[string]string{envAgentInvestigationCalls: "61"}, wantErr: message},
		{name: "fraction", set: map[string]string{envAgentInvestigationCalls: "12.5"}, wantErr: message},
		{name: "not a number", set: map[string]string{envAgentInvestigationCalls: "abc"}, wantErr: message},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(envOf(llmEnv(tt.set)))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Load error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.Agent.InvestigationCalls != tt.want {
				t.Fatalf("InvestigationCalls = %d, want %d", cfg.Agent.InvestigationCalls, tt.want)
			}
		})
	}
}

func TestAgentInvestigationLoopIsOnUnlessSetOff(t *testing.T) {
	for _, tt := range []struct {
		name    string
		set     map[string]string
		want    bool
		wantErr bool
	}{
		{name: "unset", want: true},
		{name: "on", set: map[string]string{envAgentInvestigationLoop: "true"}, want: true},
		{name: "off", set: map[string]string{envAgentInvestigationLoop: "false"}, want: false},
		{name: "not a boolean", set: map[string]string{envAgentInvestigationLoop: "yes"}, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(envOf(llmEnv(tt.set)))
			if tt.wantErr {
				if err == nil || !strings.Contains(err.Error(), envAgentInvestigationLoop+": must be true or false") {
					t.Fatalf("Load error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.Agent.InvestigationLoop != tt.want {
				t.Fatalf("InvestigationLoop = %v, want %v", cfg.Agent.InvestigationLoop, tt.want)
			}
		})
	}
}

func TestAgentCodeModeIsOffUnlessSetOn(t *testing.T) {
	for _, tt := range []struct {
		name    string
		set     map[string]string
		want    bool
		wantErr bool
	}{
		{name: "unset", want: false},
		{name: "on", set: map[string]string{envAgentCodeMode: "true"}, want: true},
		{name: "off", set: map[string]string{envAgentCodeMode: "false"}, want: false},
		{name: "not a boolean", set: map[string]string{envAgentCodeMode: "on"}, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(envOf(llmEnv(tt.set)))
			if tt.wantErr {
				if err == nil || !strings.Contains(err.Error(), envAgentCodeMode+": must be true or false") {
					t.Fatalf("Load error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.Agent.CodeMode != tt.want {
				t.Fatalf("CodeMode = %v, want %v", cfg.Agent.CodeMode, tt.want)
			}
		})
	}
}

func TestFindingGroundingIsEnforcedUnlessSet(t *testing.T) {
	for _, tt := range []struct {
		name    string
		set     map[string]string
		want    string
		wantErr string
	}{
		{name: "unset", want: "enforce"},
		{name: "off", set: map[string]string{envAgentFindingGrounding: "off"}, want: "off"},
		{name: "enforce", set: map[string]string{envAgentFindingGrounding: "enforce"}, want: "enforce"},
		{name: "report", set: map[string]string{envAgentFindingGrounding: "report"}, wantErr: envAgentFindingGrounding + ": report is no longer a mode"},
		{name: "a boolean", set: map[string]string{envAgentFindingGrounding: "true"}, wantErr: envAgentFindingGrounding + ": must be off or enforce"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(envOf(llmEnv(tt.set)))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Load error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.Agent.FindingGrounding != tt.want {
				t.Fatalf("FindingGrounding = %q, want %q", cfg.Agent.FindingGrounding, tt.want)
			}
		})
	}
}

func TestInvestigationBriefIsOnUnlessSetOff(t *testing.T) {
	for _, tt := range []struct {
		name    string
		set     map[string]string
		want    bool
		wantErr bool
	}{
		{name: "unset", want: true},
		{name: "on", set: map[string]string{envAgentInvestigationBrief: "on"}, want: true},
		{name: "off", set: map[string]string{envAgentInvestigationBrief: "off"}, want: false},
		{name: "a boolean", set: map[string]string{envAgentInvestigationBrief: "false"}, wantErr: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(envOf(llmEnv(tt.set)))
			if tt.wantErr {
				if err == nil || !strings.Contains(err.Error(), envAgentInvestigationBrief+": must be on or off") {
					t.Fatalf("Load error = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.Agent.InvestigationBrief != tt.want {
				t.Fatalf("InvestigationBrief = %v, want %v", cfg.Agent.InvestigationBrief, tt.want)
			}
		})
	}
}

func TestAgentInvestigationCallsMaxSetting(t *testing.T) {
	const message = envAgentInvestigationMax + ": must be a whole number from "
	tests := []struct {
		name    string
		set     map[string]string
		want    int
		wantErr string
	}{
		{name: "unset is the default ceiling", want: 40},
		{name: "unset stays at the default ceiling over lower calls", set: map[string]string{envAgentInvestigationCalls: "20"}, want: 40},
		{name: "unset follows calls above the default ceiling", set: map[string]string{envAgentInvestigationCalls: "50"}, want: 50},
		{name: "low without calls", set: map[string]string{envAgentInvestigationMax: "6"}, want: 6},
		{name: "raised", set: map[string]string{envAgentInvestigationMax: "30"}, want: 30},
		{name: "equal to the calls", set: map[string]string{envAgentInvestigationCalls: "20", envAgentInvestigationMax: "20"}, want: 20},
		{name: "highest", set: map[string]string{envAgentInvestigationMax: "60"}, want: 60},
		{name: "below the calls", set: map[string]string{envAgentInvestigationCalls: "20", envAgentInvestigationMax: "19"}, wantErr: message + "20, and not below " + envAgentInvestigationCalls + ", to 60"},
		{name: "above the highest", set: map[string]string{envAgentInvestigationMax: "61"}, wantErr: message},
		{name: "not a number", set: map[string]string{envAgentInvestigationMax: "abc"}, wantErr: message},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(envOf(llmEnv(tt.set)))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Load error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.Agent.InvestigationCallsMax != tt.want {
				t.Fatalf("InvestigationCallsMax = %d, want %d", cfg.Agent.InvestigationCallsMax, tt.want)
			}
		})
	}
}

func TestAQuestionRunsAtHighEffortOnAnthropicUnlessTheEffortIsSet(t *testing.T) {
	for _, tt := range []struct {
		name string
		set  map[string]string
		want string
	}{
		{name: "anthropic unset", set: map[string]string{envLLMProvider: LLMProviderAnthropic}, want: "high"},
		{name: "anthropic set", set: map[string]string{envLLMProvider: LLMProviderAnthropic, envLLMEffort: "low"}, want: "low"},
		{name: "openai unset", set: map[string]string{envLLMProvider: LLMProviderOpenAI}, want: ""},
		{name: "openai set", set: map[string]string{envLLMProvider: LLMProviderOpenAI, envLLMEffort: "minimal"}, want: "minimal"},
		{name: "no provider", want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if tt.set != nil {
				tt.set[envLLMModel], tt.set[envLLMAPIKey] = "m", "k"
			}
			cfg, err := Load(envOf(llmEnv(tt.set)))
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.LLM.QuestionEffort != tt.want {
				t.Fatalf("QuestionEffort = %q, want %q", cfg.LLM.QuestionEffort, tt.want)
			}
		})
	}
}

func TestRunMaxModelCallsSetting(t *testing.T) {
	const message = envAgentRunMaxModelCalls + ": must be a whole number from 20 to 2000"
	tests := []struct {
		name    string
		set     string
		want    int
		wantErr string
	}{
		{name: "unset is no limit", want: 0},
		{name: "lowest", set: "20", want: 20},
		{name: "highest", set: "2000", want: 2000},
		{name: "below the lowest", set: "19", wantErr: message},
		{name: "above the highest", set: "2001", wantErr: message},
		{name: "zero is not no limit", set: "0", wantErr: message},
		{name: "not a number", set: "many", wantErr: message},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			set := map[string]string{}
			if tt.set != "" {
				set[envAgentRunMaxModelCalls] = tt.set
			}
			cfg, err := Load(envOf(llmEnv(set)))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Load error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if cfg.Agent.MaxRunModelCalls != tt.want {
				t.Fatalf("MaxRunModelCalls = %d, want %d", cfg.Agent.MaxRunModelCalls, tt.want)
			}
		})
	}
}
