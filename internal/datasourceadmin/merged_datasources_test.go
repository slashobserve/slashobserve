package datasourceadmin_test

import (
	"net/http"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func mergedRowsOf(t *testing.T, d *dbtest.Database) {
	t.Helper()
	for _, c := range []struct{ uid, kind, typ string }{{"graf", "import", "grafana"}, {"code", "tools", "mcp"}} {
		d.Exec(t, `INSERT INTO datasources (workspace_id, uid, kind, type, name, config) VALUES ('00000000-0000-0000-0000-000000000001', $1, $2, $3, $1, '{}')`, c.uid, c.kind, c.typ)
	}
}

func TestACreateWithTheUidOfAMergedSourceIsRefusedAsTaken(t *testing.T) {
	e := newEnv(t, options{})
	mergedRowsOf(t, e.db)
	for _, uid := range []string{"graf", "code"} {
		wantError(t, e.do(t, admin, http.MethodPost, "/datasources", promBody(uid, "http://10.0.0.1:9090")), http.StatusConflict, "uid_taken", "a datasource with this uid already exists")
	}
}

func TestDeletingTheUidOfAMergedSourceDeletesNothing(t *testing.T) {
	e := newEnv(t, options{})
	mergedRowsOf(t, e.db)
	for _, uid := range []string{"graf", "code"} {
		wantError(t, e.do(t, admin, http.MethodDelete, "/datasources/"+uid, nil), http.StatusNotFound, "not_found", "datasource not found")
	}
	if n := rawCount(t, e.db, `SELECT count(*) FROM datasources`); n != 2 {
		t.Errorf("%d datasources remain, want the 2 merged rows", n)
	}
	if err := e.svc.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	for _, uid := range []string{"graf", "code"} {
		if _, err := e.registry.For(t.Context(), uid); err == nil {
			t.Errorf("the registry loaded the merged source %s as a datasource", uid)
		}
	}
}

func rawCount(t *testing.T, d *dbtest.Database, query string) int {
	t.Helper()
	var n int
	if err := d.SQLDB(t).QueryRowContext(t.Context(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
