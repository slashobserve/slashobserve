package tools

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/accessrequests"
	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/annotations"
	"github.com/slashobserve/slashobserve/internal/audit/trail"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/conversations"
	"github.com/slashobserve/slashobserve/internal/dashboards"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/findings"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/health"
	"github.com/slashobserve/slashobserve/internal/homedash"
	"github.com/slashobserve/slashobserve/internal/imports"
	"github.com/slashobserve/slashobserve/internal/links"
	"github.com/slashobserve/slashobserve/internal/observations"
	"github.com/slashobserve/slashobserve/internal/proposals"
	"github.com/slashobserve/slashobserve/internal/queryproxy"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/savedsearches"
	"github.com/slashobserve/slashobserve/internal/search"
	"github.com/slashobserve/slashobserve/internal/stars"
	"github.com/slashobserve/slashobserve/internal/viewers"
)

const sweepID = "00000000-0000-0000-0000-000000000001"

func sweepInputs(t *testing.T, schema json.RawMessage) []json.RawMessage {
	t.Helper()
	var s struct {
		Properties map[string]struct {
			Type    any   `json:"type"`
			Enum    []any `json:"enum"`
			Minimum *int  `json:"minimum"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(schema, &s); err != nil {
		t.Fatal(err)
	}
	times := map[string]string{"from": "now-1h", "to": "now", "as_of": "now-5m"}
	wrong, plausible, chosen := map[string]any{}, map[string]any{}, map[string]any{}
	for name, p := range s.Properties {
		kind, _ := p.Type.(string)
		if kinds, ok := p.Type.([]any); ok && len(kinds) > 0 {
			kind, _ = kinds[0].(string)
		}
		switch kind {
		case "integer", "number":
			wrong[name], plausible[name], chosen[name] = -1, 1, 1
			if p.Minimum != nil {
				chosen[name] = *p.Minimum
			}
		case "boolean":
			wrong[name], plausible[name], chosen[name] = "yes", true, false
		case "array":
			wrong[name], plausible[name], chosen[name] = "x", []any{sweepID}, []any{map[string]any{}}
		case "object":
			wrong[name], plausible[name], chosen[name] = "x", map[string]any{}, map[string]any{"x": "y"}
		default:
			wrong[name], plausible[name], chosen[name] = strings.Repeat("x", 3), sweepID, "x"
			if at, ok := times[name]; ok {
				chosen[name] = at
			}
		}
		if len(p.Enum) > 0 {
			chosen[name] = p.Enum[len(p.Enum)-1]
		}
	}
	out := []json.RawMessage{json.RawMessage(`{}`), json.RawMessage(`[`)}
	for _, in := range []map[string]any{wrong, plausible, chosen} {
		raw, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, raw)
	}
	return out
}

func brokenDeps() Deps {
	return Deps{
		Datasources: &datasource.Registry{}, Runner: &queryproxy.Runner{}, Dashboards: &dashboards.Service{}, Threads: &conversations.Service{},
		Asks: &conversations.Asks{}, Proposals: &proposals.Service{}, Imports: &imports.Service{}, Folders: &folders.Access{},
		Findings: &findings.Service{}, Observations: &observations.Service{}, SavedSearches: &savedsearches.Service{},
		Health: &health.Service{}, Annotations: &annotations.Service{},
		Activity: &activity.Store{}, Audit: &trail.Reader{},
		Search: &search.Service{}, Stars: &stars.Service{}, AccessRequests: &accessrequests.Service{}, Viewers: &viewers.Service{},
		Home: &homedash.Service{}, Links: links.NewBase(&url.URL{Scheme: "https", Host: "so.example"}, nil, false),
	}
}

func TestEveryToolFailsClosedWithoutItsServicesOrWithBrokenOnes(t *testing.T) {
	t.Parallel()
	broken := brokenDeps()
	broken.Logger, broken.LedgerTool = slog.New(slog.DiscardHandler), true
	registries := []*Registry{New(Deps{Logger: slog.New(slog.DiscardHandler), LedgerTool: true}), New(broken)}
	for _, err := range []error{errors.New("down"), revisions.ErrNotFound, folders.ErrForbidden} {
		d := failingDeps(err)
		d.Logger, d.LedgerTool = slog.New(slog.DiscardHandler), true
		registries = append(registries, New(d))
	}
	for _, r := range registries {
		sweep(t, r)
	}
}

func sweep(t *testing.T, r *Registry) {
	t.Helper()
	at := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	admin := auth.Principal{Kind: auth.KindUser, ID: "u1", Name: "Ada", Role: auth.RoleAdmin}
	runs := []*Run{nil,
		{Mode: ModeInvestigate, RequestID: runID, DashboardID: sweepID, From: at.Add(-time.Hour), To: at, BuiltIn: true, ChatID: sweepID},
		{Mode: ModeCreate, RequestID: runID, Build: true, From: at.Add(-time.Hour), To: at},
		{Mode: ModeRevise, RequestID: runID, DashboardID: sweepID, ParentVersion: 1, Build: true},
	}
	succeeded := map[string]bool{}
	for _, tool := range r.List() {
		for _, run := range runs {
			schema := tool.InputSchema
			ctx := auth.WithPrincipal(context.Background(), admin)
			if run != nil {
				ctx, schema = WithRun(ctx, *run), tool.AgentInputSchema
			}
			for _, input := range sweepInputs(t, schema) {
				callCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				res, err := r.Call(callCtx, tool.Name, input)
				cancel()
				switch {
				case err != nil && !errors.Is(err, ErrInvariant) && !errors.Is(err, context.DeadlineExceeded):
					t.Errorf("%s %s: %v", tool.Name, input, err)
				case err == nil && !res.IsError:
					succeeded[tool.Name] = true
				}
			}
		}
	}
	for name := range succeeded {
		if tool := r.entries[name].tool; !tool.ReadOnly && !slices.Contains([]string{nameListMoreTools, nameRunDashboardHealth}, name) {
			t.Errorf("%s wrote without its services", name)
		}
	}
}
