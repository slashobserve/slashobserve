package revisions

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/usertext"
)

func ptr[T any](v T) *T { return &v }

func TestStartRefusesABadRequestBeforeTouchingAnything(t *testing.T) {
	cases := map[string]struct {
		req  StartRequest
		want string
	}{
		"no prompt":                   {StartRequest{}, "prompt is required"},
		"blank prompt":                {StartRequest{Prompt: ptr("   ")}, "prompt must not be empty"},
		"unknown kind":                {StartRequest{Prompt: ptr("x"), Kind: ptr("rca")}, "kind must be ask, revise or investigate"},
		"the old build kind":          {StartRequest{Prompt: ptr("x"), Kind: ptr("build")}, "kind must be ask, revise or investigate"},
		"a panel about nothing":       {StartRequest{Prompt: ptr("x"), PanelID: ptr("p")}, "panel_id needs dashboard_id"},
		"a backwards Home window":     {StartRequest{Prompt: ptr("x"), From: ptr("now"), To: ptr("now-1h")}, "from must be before to"},
		"a Home window too long":      {StartRequest{Prompt: ptr("x"), From: ptr("now-500d"), To: ptr("now")}, "too long"},
		"an empty service":            {StartRequest{Prompt: ptr("x"), Services: ptr([]string{"checkout", " "})}, "must not be empty"},
		"too many services":           {StartRequest{Prompt: ptr("x"), Services: ptr(make([]string, 21))}, "at most 20"},
		"too many datasources":        {StartRequest{Prompt: ptr("x"), DatasourceUIDs: ptr(make([]string, 21))}, "at most 20"},
		"a revise needs a board":      {StartRequest{Prompt: ptr("x"), Kind: ptr("revise")}, "kind revise needs dashboard_id"},
		"a revise of an observation":  {StartRequest{Prompt: ptr("x"), Kind: ptr("revise"), DashboardID: ptr("11111111-2222-3333-4444-555555555555"), ObservationID: ptr("o")}, "observation_id is not allowed for kind revise"},
		"a revise with a window":      {StartRequest{Prompt: ptr("x"), Kind: ptr("revise"), DashboardID: ptr("11111111-2222-3333-4444-555555555555"), From: ptr("now-1h")}, "not allowed for kind revise"},
		"base version needs a revise": {StartRequest{Prompt: ptr("x"), BaseVersion: ptr(2)}, "base_version needs kind revise"},
		"bad dashboard id":            {StartRequest{Prompt: ptr("x"), DashboardID: ptr("nope")}, "dashboard_id must be a UUID"},
		"base version range":          {StartRequest{Prompt: ptr("x"), Kind: ptr("revise"), DashboardID: ptr("11111111-2222-3333-4444-555555555555"), BaseVersion: ptr(0)}, "positive 32-bit"},
		"a bad chat id":               {StartRequest{Prompt: ptr("x"), ChatID: ptr("nope")}, "chat_id must be a UUID"},
		"investigate with a version":  {StartRequest{Prompt: ptr("x"), Kind: ptr("investigate"), BaseVersion: ptr(1)}, "base_version needs kind revise"},
		"panel without dashboard":     {StartRequest{Prompt: ptr("x"), Kind: ptr("investigate"), PanelID: ptr("p")}, "panel_id needs dashboard_id"},
		"half a window":               {StartRequest{Prompt: ptr("x"), Kind: ptr("investigate"), From: ptr("now-1h")}, "go together"},
		"an ask about two things":     {StartRequest{Prompt: ptr("x"), Kind: ptr("ask"), DashboardID: ptr("11111111-2222-3333-4444-555555555555"), ObservationID: ptr("11111111-2222-3333-4444-555555555555")}, "not both"},
		"an ask with a version":       {StartRequest{Prompt: ptr("x"), Kind: ptr("ask"), BaseVersion: ptr(1)}, "base_version needs kind revise"},
		"a board ask with a version":  {StartRequest{Prompt: ptr("x"), DashboardID: ptr("11111111-2222-3333-4444-555555555555"), BaseVersion: ptr(1)}, "base_version needs kind revise"},
		"a bad observation of an ask": {StartRequest{Prompt: ptr("x"), ObservationID: ptr("o")}, "observation_id must be a UUID"},
		"a new chat in a named chat":  {StartRequest{Prompt: ptr("x"), NewChat: ptr(true), ChatID: ptr("11111111-2222-3333-4444-555555555555")}, "new_chat and chat_id exclude each other"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := (&Service{}).Start(reading(t.Context()), auth.Principal{}, tc.req)
			var invalid *StartError
			if !errors.As(err, &invalid) || !strings.Contains(invalid.Message, tc.want) {
				t.Fatalf("err = %v, want a StartError containing %q", err, tc.want)
			}
		})
	}
}

func TestStartKeepsTheReasonATextRuleGave(t *testing.T) {
	_, err := (&Service{}).Start(reading(t.Context()), auth.Principal{}, StartRequest{Prompt: ptr("\u200b \u200b")})
	reason, ok := usertext.ReasonOf(err)
	if !ok || reason != usertext.ReasonInvisibleOnly {
		t.Fatalf("reason = %q, %v for %v", reason, ok, err)
	}
}

func TestARequestTakesWhatItDoesNotSendFromTheChatScope(t *testing.T) {
	at := time.Date(2026, 11, 14, 9, 0, 0, 0, time.UTC)
	scope := Scope{From: "now-1h", To: "now", TimeZone: "Asia/Kolkata", AsOf: &at, DatasourceUIDs: []string{"prom"}, Services: []string{"checkout"}}

	ask := StartRequest{Prompt: ptr("x"), Services: ptr([]string{"payments"})}
	ask.inherit(scope)
	if *ask.From != "now-1h" || *ask.To != "now" || *ask.TimeZone != "Asia/Kolkata" || *ask.AsOf != strconv.FormatInt(at.UnixMilli(), 10) {
		t.Fatalf("ask = %+v, want the chat's window, zone and as_of", ask)
	}
	if (*ask.DatasourceUIDs)[0] != "prom" || (*ask.Services)[0] != "payments" {
		t.Fatalf("datasources %v services %v, want the chat's datasources and the request's own services", *ask.DatasourceUIDs, *ask.Services)
	}

	own := StartRequest{Prompt: ptr("x"), From: ptr("now-6h"), To: ptr("now")}
	own.inherit(scope)
	if *own.From != "now-6h" {
		t.Fatalf("from = %q, want the request's own window", *own.From)
	}

	revise := StartRequest{Prompt: ptr("x"), Kind: ptr(KindRevise)}
	revise.inherit(scope)
	if revise.From != nil || revise.AsOf != nil || revise.TimeZone == nil || revise.DatasourceUIDs == nil {
		t.Fatalf("revise = %+v, want no window or as_of but the zone and datasources", revise)
	}
}

func TestAnEmptyScopeIsStoredAsNothing(t *testing.T) {
	if raw := encodeScope(Scope{}); raw != nil {
		t.Fatalf("encodeScope(empty) = %s, want nil", raw)
	}
	scope := Scope{From: "now-1h", To: "now", Services: []string{"checkout"}}
	if got := decodeScope(encodeScope(scope)); got.From != scope.From || got.Services[0] != "checkout" {
		t.Fatalf("round trip = %+v", got)
	}
}
