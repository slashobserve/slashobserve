package signals

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/dashboards"
	"github.com/slashobserve/slashobserve/internal/folders"
)

func kolkata(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func texts(list []Suggestion) []string {
	out := make([]string, len(list))
	for i, s := range list {
		out[i] = string(s.Kind) + ": " + s.Text
	}
	return out
}

func TestSuggestBuildsQuestionsFromTheMovesFirst(t *testing.T) {
	since := time.Date(2026, 12, 3, 15, 11, 0, 0, time.UTC)
	moves := []Move{
		{Service: "payments", Measure: MeasureErrors, Direction: DirectionUp, Factor: 6, Since: &since},
		{Service: "checkout", Measure: MeasureLatency, Direction: DirectionUp, Factor: 1.8},
		{Service: "frontend", Measure: MeasureRequests, Direction: DirectionDown, Factor: 0.7},
	}
	got := Suggest(SuggestInput{
		Window:     time.Hour,
		Now:        since.Add(38 * time.Minute),
		Location:   kolkata(t),
		Moves:      moves,
		Services:   []string{"checkout", "payments", "frontend"},
		Dashboards: map[string]DashboardRef{"checkout": {ID: "d1", Title: "Checkout overview"}},
		Readable:   true,
		Limit:      8,
	})
	want := []string{
		"investigate: Why did payments errors rise at 20:41?",
		"ask: Which checkout routes are slowest right now?",
		"revise: Add a p95 latency panel to Checkout overview",
		"ask: Why are frontend requests per second down 30% against the hour before?",
		"ask: What is going on with checkout in the last hour?",
		"ask: Which services had the most errors in the last hour?",
		"ask: Which services are reporting right now?",
	}
	if got := texts(got); !reflect.DeepEqual(got, want) {
		t.Fatalf("suggestions =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got[0].At == nil || !got[0].At.Equal(since) || got[0].Basis != BasisChanged || got[0].Service != "payments" {
		t.Errorf("investigate = %+v", got[0])
	}
	if got[2].Dashboard == nil || got[2].Dashboard.ID != "d1" || got[2].Service != "checkout" {
		t.Errorf("revise = %+v", got[2])
	}
	if four := Suggest(SuggestInput{Window: time.Hour, Now: readTo, Moves: moves, Readable: true}); len(four) != DefaultSuggestions {
		t.Errorf("default limit gave %d", len(four))
	}
}

func TestSuggestFallsBackToTheServicesAndThenToAStarter(t *testing.T) {
	got := Suggest(SuggestInput{Window: 6 * time.Hour, Now: readTo, Services: []string{"cart"}, Readable: true, Limit: 8})
	want := []string{
		"ask: What is going on with cart in the last 6 hours?",
		"ask: Which services had the most errors in the last 6 hours?",
		"ask: Which cart routes are slowest right now?",
		"ask: Which services are reporting right now?",
	}
	if got := texts(got); !reflect.DeepEqual(got, want) {
		t.Fatalf("suggestions = %q", got)
	}
	if got := Suggest(SuggestInput{Window: time.Hour, Now: readTo}); len(got) != 0 {
		t.Errorf("no readable datasource still suggested %q", texts(got))
	}
}

func TestSuggestSaysTheRiseWithoutATimeAndTheDayWhenItIsNotToday(t *testing.T) {
	rise := Move{Service: "cart", Measure: MeasureErrors, Direction: DirectionUp, New: true}
	if got := Suggest(SuggestInput{Window: 15 * time.Minute, Now: readTo, Moves: []Move{rise}, Limit: 1}); texts(got)[0] != "investigate: Why did cart errors rise in the last 15 minutes?" {
		t.Errorf("no onset = %q", texts(got))
	}
	yesterday := readTo.Add(-22 * time.Hour)
	rise.Since = &yesterday
	if got := Suggest(SuggestInput{Window: 24 * time.Hour, Now: readTo, Moves: []Move{rise}, Limit: 1}); texts(got)[0] != "investigate: Why did cart errors rise at 2 Dec 23:19?" {
		t.Errorf("another day = %q", texts(got))
	}
}

func TestSuggestReviseFollowsTheMoveMeasureAndClipsLongNames(t *testing.T) {
	long := strings.Repeat("x", 70)
	got := Suggest(SuggestInput{
		Window:     time.Hour,
		Now:        readTo,
		Moves:      []Move{{Service: "cart", Measure: MeasureErrors, Direction: DirectionDown, Factor: 0.2}},
		Dashboards: map[string]DashboardRef{"cart": {ID: "d2", Title: long}},
		Limit:      1,
	})
	if want := "revise: Add an errors per minute panel to " + strings.Repeat("x", 60) + "..."; len(got) != 1 || texts(got)[0] != want {
		t.Errorf("revise = %q", texts(got))
	}
}

func TestWindowText(t *testing.T) {
	for d, want := range map[time.Duration]string{time.Hour: "the last hour", 6 * time.Hour: "the last 6 hours", 24 * time.Hour: "the last 24 hours", 15 * time.Minute: "the last 15 minutes", 90 * time.Minute: "the last 90 minutes"} {
		if got := windowText(d); got != want {
			t.Errorf("windowText(%s) = %q, want %q", d, got, want)
		}
	}
}

type fakeLister struct {
	items []dashboards.ListItem
	asked []string
}

func (f *fakeLister) List(_ context.Context, _ auth.Principal, p dashboards.ListParams) (dashboards.ListPage, error) {
	f.asked = append(f.asked, p.Query)
	return dashboards.ListPage{Items: f.items}, nil
}

func item(id, title string, comment, edit bool) dashboards.ListItem {
	return dashboards.ListItem{Dashboard: dashboards.Dashboard{ID: id, Title: title, Abilities: folders.Abilities{Comment: comment, Edit: edit}}}
}

func TestListedDashboardsPrefersOneTheCallerCanEditAndNeedsComment(t *testing.T) {
	lister := &fakeLister{items: []dashboards.ListItem{
		item("a", "Checkout overview", false, false),
		item("b", "Checkout SLOs", true, false),
		item("c", "Checkout deep dive", true, true),
		item("d", "Payments", true, true),
	}}
	got, ok, err := ListedDashboards{Lister: lister}.Covering(t.Context(), auth.Principal{}, "checkout")
	if err != nil || !ok || got.ID != "c" {
		t.Errorf("covering = %+v %v %v", got, ok, err)
	}
	lister.items = lister.items[:2]
	if got, ok, _ := (ListedDashboards{Lister: lister}).Covering(t.Context(), auth.Principal{}, "checkout"); !ok || got.ID != "b" {
		t.Errorf("comment only = %+v %v", got, ok)
	}
	lister.items = []dashboards.ListItem{item("d", "Payments", true, true)}
	if _, ok, _ := (ListedDashboards{Lister: lister}).Covering(t.Context(), auth.Principal{}, "checkout"); ok {
		t.Error("a dashboard matched only by description covers the service")
	}
}

type fakeDashboards map[string]DashboardRef

func (f fakeDashboards) Covering(_ context.Context, _ auth.Principal, service string) (DashboardRef, bool, error) {
	d, ok := f[service]
	return d, ok, nil
}

func TestSuggestionsReadTheScopeAndAnswerTemplateText(t *testing.T) {
	runner := &fakeRunner{services: map[string][]string{"prom/metrics": {"checkout", "payment"}}}
	s := New(Deps{
		Datasources: fakeSources{{UID: "prom", Datasource: shopPrometheus()}},
		Runner:      runner,
		Dashboards:  fakeDashboards{"checkout": {ID: "d1", Title: "Checkout overview"}},
		Now:         func() time.Time { return readTo },
	})
	rec := serve(t, s, "/api/v1/signals/suggestions?window=1h&tz=Asia/Kolkata&limit=3")
	if rec.Code != 200 {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	want := `{"window_seconds":3600,"suggestions":[` +
		`{"kind":"investigate","text":"Why did payment errors rise at 01:53?","basis":"changed","service":"payment","at":"2026-12-03T20:23:00Z"},` +
		`{"kind":"ask","text":"Which checkout routes are slowest right now?","basis":"changed","service":"checkout"},` +
		`{"kind":"revise","text":"Add a p95 latency panel to Checkout overview","basis":"changed","service":"checkout","dashboard":{"id":"d1","title":"Checkout overview"}}]}`
	if got := rec.Body.String(); got != want {
		t.Errorf("body =\n%s\nwant\n%s", got, want)
	}
	for _, target := range []string{"/api/v1/signals/suggestions?tz=../../etc/passwd", "/api/v1/signals/suggestions?tz=Mars/Base", "/api/v1/signals/suggestions?limit=9", "/api/v1/signals/suggestions?window=25h"} {
		if rec := serve(t, s, target); rec.Code != 400 {
			t.Errorf("%s: status %d", target, rec.Code)
		}
	}
	if _, err := s.Suggestions(t.Context(), auth.Principal{}, SuggestRequest{Limit: 9}); !errors.Is(err, ErrInvalid) {
		t.Errorf("limit 9: %v", err)
	}
}
