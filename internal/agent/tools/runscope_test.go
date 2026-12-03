package tools

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/queryproxy"
)

func scopedTools(t *testing.T) (*Registry, *atomic.Int32) {
	t.Helper()
	logger := slog.New(slog.DiscardHandler)
	var touched atomic.Int32
	other := &fakeDS{
		instantFn: func(context.Context, datasource.Query, datasource.TimeRange) ([]datasource.Frame, error) {
			touched.Add(1)
			return nil, nil
		},
		discoverFn: func(context.Context, datasource.DiscoverRequest) (*datasource.Catalog, error) {
			touched.Add(1)
			return &datasource.Catalog{}, nil
		},
		lintFn: func(context.Context, string) ([]datasource.Diagnostic, error) {
			touched.Add(1)
			return nil, nil
		},
	}
	reg, err := datasource.NewRegistry(logger,
		datasource.Instance{UID: fakeUID, Name: "Fake", Datasource: &fakeDS{}},
		datasource.Instance{UID: "other", Name: "Other", Datasource: other})
	if err != nil {
		t.Fatal(err)
	}
	return New(Deps{Datasources: reg, Runner: queryproxy.NewRunner(reg, logger), Logger: logger}), &touched
}

func TestARunWithADatasourceScopeRefusesEveryOtherDatasource(t *testing.T) {
	r, touched := scopedTools(t)
	editor := auth.Principal{Kind: auth.KindUser, ID: "e", Role: auth.RoleEditor}
	scoped := Run{Mode: ModeInvestigate, Access: datasource.Access{By: editor}, Datasources: []string{fakeUID}}
	ctx := WithRun(auth.WithPrincipal(t.Context(), editor), scoped)
	for _, c := range adminsOnlyCalls {
		res, err := r.Call(ctx, c.tool, []byte(fmt.Sprintf(c.input, "other")))
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError || !strings.Contains(content(t, res), `"code":"`+CodeOutOfScopeDatasource+`"`) || !strings.Contains(content(t, res), fakeUID) {
			t.Fatalf("%s = %s", c.tool, content(t, res))
		}
	}
	if touched.Load() != 0 {
		t.Fatalf("a scoped run reached a datasource outside its scope %d times", touched.Load())
	}
	listed, err := r.Call(ctx, nameListDatasources, []byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := content(t, listed); !strings.Contains(got, `"uid":"`+fakeUID+`"`) || strings.Contains(got, `"uid":"other"`) {
		t.Fatalf("list_datasources = %s", got)
	}
	whole := WithRun(auth.WithPrincipal(t.Context(), editor), Run{Mode: ModeInvestigate, Access: datasource.Access{By: editor}})
	res, err := r.Call(whole, nameQueryInstant, []byte(`{"datasource":"other","query":"up"}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || touched.Load() == 0 {
		t.Fatalf("a run with no datasource scope = %s", content(t, res))
	}
}
