package grafanaconn

import (
	"net/http"
	"testing"
)

func connectionNames(r reply) []string {
	var names []string
	for _, c := range r.body["connections"].([]any) {
		names = append(names, c.(map[string]any)["name"].(string))
	}
	return names
}

func TestConnectionsPageByOffsetAndByCursorWithTheTotalOfAllConnections(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, name := range []string{"A", "B", "C"} {
		e.connect(e.svc, name)
	}
	first := e.do(e.svc, http.MethodGet, "?limit=2", "")
	cursor, _ := first.body["next_cursor"].(string)
	if got := connectionNames(first); first.status != http.StatusOK || len(got) != 2 || got[0] != "A" || cursor == "" || first.body["total_count"] != 3.0 {
		t.Fatalf("first page = %d %s", first.status, first.raw)
	}
	followed := e.do(e.svc, http.MethodGet, "?limit=2&cursor="+cursor, "")
	jumped := e.do(e.svc, http.MethodGet, "?limit=2&offset=2", "")
	if got := connectionNames(followed); len(got) != 1 || got[0] != "C" || followed.raw != jumped.raw || followed.body["next_cursor"] != nil {
		t.Errorf("followed %s, jumped %s", followed.raw, jumped.raw)
	}
	if past := e.do(e.svc, http.MethodGet, "?limit=2&offset=50", ""); len(connectionNames(past)) != 0 || past.body["total_count"] != 3.0 {
		t.Errorf("past the end = %s", past.raw)
	}
	for _, query := range []string{"limit=0", "limit=251", "offset=-1", "cursor=%25%25", "offset=1&cursor=" + cursor} {
		e.problem(e.do(e.svc, http.MethodGet, "?"+query, ""), http.StatusBadRequest, "invalid_request", "")
	}
}
