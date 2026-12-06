package revisions

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func contextRefs(t *testing.T, view map[string]any) []map[string]any {
	t.Helper()
	raw, ok := view["context"].([]any)
	if !ok {
		t.Fatalf("a run view always has context, got %v", view["context"])
	}
	out := make([]map[string]any, len(raw))
	for i, ref := range raw {
		out[i] = ref.(map[string]any)
	}
	return out
}

func readableExcept(hidden string) Option {
	return WithDatasourceCheck(func(_ context.Context, _ auth.Principal, uid string) bool { return uid != hidden })
}

type namedMentionables struct{ seen map[string]string }

func (m namedMentionables) Person(_ context.Context, _ auth.Principal, user pgtype.UUID, on ContextSubject) (string, bool, error) {
	name, ok := m.seen[user.String()]
	return name, ok && on.Kind == "dashboard", nil
}

func (m namedMentionables) Agent(_ context.Context, _ auth.Principal, id string) (string, bool, error) {
	name, ok := m.seen[id]
	return name, ok, nil
}

func TestARunRecordsItsContextAndTheClaimCarriesIt(t *testing.T) {
	t.Parallel()
	w := newWorld(t, readableExcept("secret"), WithSpecs(specReader{}))
	ada := w.user("Ada", auth.RoleEditor)
	dashboard := w.dashboard("Checkout", pgtype.UUID{})

	view := w.start(ada, map[string]any{"prompt": "Why is checkout slow?", "context": []map[string]any{
		{"kind": "dashboard", "id": dashboard.String()},
		{"kind": "panel", "id": "p1", "parent_id": dashboard.String()},
		{"kind": "service", "id": "cart", "parent_id": "prom"},
		{"kind": "datasource", "id": "prom"},
		{"kind": "time_range", "from": "now-6h", "to": "now"},
		{"kind": "dashboard", "id": dashboard.String()},
	}})
	refs := contextRefs(t, view)
	if len(refs) != 5 {
		t.Fatalf("a repeated reference is merged, got %v", refs)
	}
	if refs[0]["name"] != "Checkout" || refs[1]["name"] != "Log rows" || refs[1]["parent_id"] != dashboard.String() {
		t.Errorf("the dashboard and panel are named from what the server read: %v", refs[:2])
	}
	if refs[2]["id"] != "cart" || refs[2]["parent_id"] != "prom" || refs[4]["from"] != "now-6h" || refs[4]["to"] != "now" {
		t.Errorf("service and time range = %v", refs[2:])
	}

	held := w.claim(builtin)
	if got := held.Request.Context; len(got) != 5 || got[0].Kind != ContextDashboard || got[0].ID != dashboard.String() {
		t.Errorf("the claim carries %v", got)
	}
	if fmt.Sprint(held.Request.DatasourceUIDs) != "[prom]" || fmt.Sprint(held.Request.Services) != "[cart]" {
		t.Errorf("the run reads %v and focuses on %v", held.Request.DatasourceUIDs, held.Request.Services)
	}
	if held.Request.From == nil || held.Request.To == nil {
		t.Errorf("a time range reference sets the window of a run with none: %v %v", held.Request.From, held.Request.To)
	}
}

func TestAReferenceTheRequesterCannotReadIsRefusedWithAPlainReason(t *testing.T) {
	t.Parallel()
	w := newWorld(t, readableExcept("secret"))
	ada, root := w.user("Ada", auth.RoleEditor), w.user("Root", auth.RoleAdmin)
	hidden := w.dashboard("Payroll", w.restrictedFolder(root))
	nothing := "00000000-0000-0000-0000-000000000000"

	for name, ref := range map[string]map[string]any{
		"datasource":     {"kind": "datasource", "id": "secret"},
		"service":        {"kind": "service", "id": "cart", "parent_id": "secret"},
		"hidden board":   {"kind": "dashboard", "id": hidden.String()},
		"missing board":  {"kind": "dashboard", "id": nothing},
		"hidden panel":   {"kind": "panel", "id": "p1", "parent_id": hidden.String()},
		"observation":    {"kind": "observation", "id": nothing},
		"saved search":   {"kind": "saved_search", "id": nothing},
		"unknown kind":   {"kind": "person", "id": "x"},
		"panel no board": {"kind": "panel", "id": "p1"},
		"bad window":     {"kind": "time_range", "from": "now", "to": "now-1h"},
	} {
		got := w.want(ada, http.MethodPost, "/observe", map[string]any{"prompt": "x", "context": []map[string]any{ref}}, http.StatusBadRequest)
		if got["code"] != "invalid_request" {
			t.Errorf("%s = %v", name, got)
		}
		if message, _ := got["error"].(string); !strings.HasPrefix(message, "context") {
			t.Errorf("%s refusal text = %q", name, message)
		}
	}
	w.noClaim(builtin)

	hiddenBody := map[string]any{"prompt": "x", "context": []map[string]any{{"kind": "dashboard", "id": hidden.String()}}}
	if got := w.want(ada, http.MethodPost, "/observe", hiddenBody, http.StatusBadRequest); got["error"] != fmt.Sprintf("context: the dashboard %q is not something you can read", hidden.String()) {
		t.Errorf("a hidden dashboard is refused with the plain reason: %v", got)
	}
}

func TestContextTakesOneTimeRangeAndAtMostTwentyReferences(t *testing.T) {
	t.Parallel()
	w := newWorld(t)
	ada := w.user("Ada", auth.RoleEditor)

	two := []map[string]any{{"kind": "time_range", "from": "now-1h", "to": "now"}, {"kind": "time_range", "from": "now-6h", "to": "now"}}
	if got := w.want(ada, http.MethodPost, "/observe", map[string]any{"prompt": "x", "context": two}, http.StatusBadRequest); got["error"] != "context takes one time_range" {
		t.Errorf("two windows = %v", got)
	}
	var many []map[string]any
	for i := range MaxContextRefs + 1 {
		many = append(many, map[string]any{"kind": "service", "id": fmt.Sprintf("svc-%d", i)})
	}
	if got := w.want(ada, http.MethodPost, "/observe", map[string]any{"prompt": "x", "context": many}, http.StatusBadRequest); got["code"] != "invalid_request" {
		t.Errorf("too many = %v", got)
	}
	if view := w.start(ada, map[string]any{"prompt": "x"}); len(contextRefs(t, view)) != 0 {
		t.Errorf("a run with no context shows %v", view["context"])
	}
}

func TestARetryAndARerunKeepTheContext(t *testing.T) {
	t.Parallel()
	w := newWorld(t, readableExcept("secret"))
	ada := w.user("Ada", auth.RoleEditor)
	id := w.start(ada, map[string]any{"prompt": "Why is checkout slow?", "context": []map[string]any{
		{"kind": "service", "id": "cart"}, {"kind": "datasource", "id": "prom"},
	}})["id"].(string)
	w.failWith(id, FailureProviderError)

	retried := w.want(ada, http.MethodPost, "/observe/"+id+"/retry", nil, http.StatusAccepted)["request"].(map[string]any)
	if got := contextRefs(t, retried); len(got) != 2 || got[0]["id"] != "cart" || got[1]["id"] != "prom" {
		t.Errorf("a retry records %v", got)
	}
	w.failWith(retried["id"].(string), FailureProviderError)

	rerun := w.want(ada, http.MethodPost, "/observe/"+retried["id"].(string)+"/rerun", map[string]any{"time_zone": "UTC"}, http.StatusAccepted)["request"].(map[string]any)
	if got := contextRefs(t, rerun); len(got) != 2 {
		t.Errorf("a rerun records %v", got)
	}
}

func TestAReviseTakesNoWindowFromAContextTimeRange(t *testing.T) {
	t.Parallel()
	w := newWorld(t, WithPanels(panelChecker{"p1": true}))
	ada := w.user("Ada", auth.RoleEditor)
	dashboard := w.dashboard("Checkout", pgtype.UUID{})

	w.start(ada, map[string]any{"prompt": "Add a latency panel", "kind": "revise", "dashboard_id": dashboard.String(), "context": []map[string]any{{"kind": "time_range", "from": "now-6h", "to": "now"}}})
	held := w.claim(builtin)
	if held.Request.From != nil || held.Request.To != nil || len(held.Request.Context) != 1 {
		t.Errorf("a revise claims window %v %v and context %v", held.Request.From, held.Request.To, held.Request.Context)
	}
}

func TestAQueuedTurnKeepsItsContextAndRefusesAnUnreadableOne(t *testing.T) {
	t.Parallel()
	w := newWorld(t, readableExcept("secret"))
	ada := w.user("Ada", auth.RoleEditor)
	chat := w.start(ada, map[string]any{"prompt": "Why is checkout slow?"})["chat_id"].(string)
	path := "/chats/" + chat + "/queued-turn"

	refused := map[string]any{"prompt": "Then compare", "context": []map[string]any{{"kind": "datasource", "id": "secret"}}}
	if got := w.want(ada, http.MethodPut, path, refused, http.StatusBadRequest); got["code"] != "invalid_request" {
		t.Errorf("an unreadable reference on a queued turn = %v", got)
	}
	kept := map[string]any{"prompt": "Then compare", "context": []map[string]any{{"kind": "service", "id": "cart"}}}
	queued := w.want(ada, http.MethodPut, path, kept, http.StatusOK)["queued_turn"].(map[string]any)
	if got := contextRefs(t, queued); len(got) != 1 || got[0]["id"] != "cart" {
		t.Errorf("the queued turn shows %v", got)
	}
	held := w.claim(builtin)
	if _, err := w.svc.End(t.Context(), held.Row, Ending{Failure: FailureProviderError}); err != nil {
		t.Fatal(err)
	}

	ws := workspace.Workspace{ID: uuid.MustParse(workspace.DefaultID)}
	if n, err := w.svc.StartDueQueuedTurns(workspace.With(t.Context(), ws)); err != nil || n != 1 {
		t.Fatalf("started = %d, %v", n, err)
	}
	next := w.claim(builtin)
	if got := next.Request.Context; len(got) != 1 || got[0].Kind != ContextService || got[0].ID != "cart" {
		t.Errorf("the started turn carries %v", got)
	}
}

func TestAPersonOrAnAgentIsReferencedOnlyWhenTheRequesterMaySeeThem(t *testing.T) {
	t.Parallel()
	seen, unseen := uuid.NewString(), uuid.NewString()
	w := newWorld(t, WithMentionables(namedMentionables{seen: map[string]string{seen: "Ann", "observe": "Observe Agent"}}))
	ada := w.user("Ada", auth.RoleEditor)
	dashboard := w.dashboard("Checkout", pgtype.UUID{})

	view := w.start(ada, map[string]any{"prompt": "Ask Ann", "dashboard_id": dashboard.String(), "context": []map[string]any{
		{"kind": "person", "id": seen}, {"kind": "agent", "id": "observe"},
	}})
	refs := contextRefs(t, view)
	if len(refs) != 2 || refs[0]["kind"] != "person" || refs[0]["name"] != "Ann" || refs[1]["name"] != "Observe Agent" {
		t.Errorf("the run records %v", refs)
	}

	for name, body := range map[string]map[string]any{
		"unseen person":    {"prompt": "x", "dashboard_id": dashboard.String(), "context": []map[string]any{{"kind": "person", "id": unseen}}},
		"person no target": {"prompt": "x", "context": []map[string]any{{"kind": "person", "id": seen}}},
		"unknown agent":    {"prompt": "x", "dashboard_id": dashboard.String(), "context": []map[string]any{{"kind": "agent", "id": unseen}}},
		"person not uuid":  {"prompt": "x", "dashboard_id": dashboard.String(), "context": []map[string]any{{"kind": "person", "id": "ann"}}},
	} {
		got := w.want(ada, http.MethodPost, "/observe", body, http.StatusBadRequest)
		if message, _ := got["error"].(string); got["code"] != "invalid_request" || !strings.HasPrefix(message, "context") {
			t.Errorf("%s = %v", name, got)
		}
	}
}
