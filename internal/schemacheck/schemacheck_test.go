package schemacheck

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/logtest"
	"github.com/slashobserve/slashobserve/internal/sealed"
	"github.com/slashobserve/slashobserve/internal/secretkeys"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Main(m))
}

func TestACleanInstallHasNoProblems(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	logger, _ := logtest.New()
	checker := New(d.DB, secretkeys.New(d.DB, sealed.Key("0123456789abcdef0123456789abcdef"), logger))
	report, err := checker.Check(workspace.With(t.Context(), workspace.Default()))
	if err != nil || !report.OK || len(report.Problems) != 0 || report.Notes == nil || len(report.Notes) != 0 {
		t.Fatalf("a clean install reads %+v, %v", report, err)
	}
}

func TestTheReportNamesWhatTheBackfillLeftBehindAndWhatTheKeyCannotOpen(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	logger, _ := logtest.New()
	ctx := workspace.With(t.Context(), workspace.Default())
	ring := secretkeys.New(d.DB, sealed.Key("0123456789abcdef0123456789abcdef"), logger)
	if err := ring.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	checker := New(d.DB, ring)

	d.Exec(t, `INSERT INTO audit_export_cursor (xid, seq, occurred_at) VALUES ('5'::xid8, 3, now())`)
	d.Exec(t, `INSERT INTO jobs (name, every_seconds, next_run_at) VALUES ('audit_export', 600, now())`)
	id := uuid.New()
	stray, err := sealed.Key("fedcba9876543210fedcba9876543210").Seal(t.Context(), sealed.PurposeDatasourceSecrets, pgtype.UUID{Bytes: id, Valid: true}, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	d.Exec(t, `INSERT INTO datasources (id, workspace_id, uid, type, name, config, secrets, secret_names) VALUES ($1, $2, 'lost', 'prometheus', 'lost', '{}'::jsonb, $3, ARRAY['password'])`, id, workspace.DefaultID, stray)

	report, err := checker.Check(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if report.OK || len(report.Problems) != 2 || !strings.Contains(report.Problems[0], "audit export job state") || !strings.Contains(report.Problems[1], "datasource lost (query)") {
		t.Fatalf("the report reads %+v", report)
	}

	d.Exec(t, `UPDATE jobs SET state = '{"xid": "5", "seq": 3}' WHERE name = 'audit_export'`)
	d.Exec(t, `DELETE FROM datasources`)
	if report, err := checker.Check(ctx); err != nil || !report.OK {
		t.Errorf("after the repairs the report reads %+v, %v", report, err)
	}
	d.Exec(t, `UPDATE jobs SET state = '{"xid": "5", "seq": 2}' WHERE name = 'audit_export'`)
	if report, _ := checker.Check(ctx); report.OK {
		t.Error("a job state behind the cursor reads as fine")
	}
	d.Exec(t, `UPDATE jobs SET state = '{"xid": "9", "seq": 1}' WHERE name = 'audit_export'`)
	if report, err := checker.Check(ctx); err != nil || !report.OK {
		t.Errorf("a job state ahead of the cursor reads %+v, %v", report, err)
	}
}

func TestAWorkspaceReadsOnlyItsOwnObserverAmongSeveral(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	logger, _ := logtest.New()
	checker := New(d.DB, secretkeys.New(d.DB, sealed.Key("0123456789abcdef0123456789abcdef"), logger))
	other := uuid.New()
	d.Exec(t, `INSERT INTO workspaces (id, slug, name) VALUES ($1, 'second', 'Second')`, other)
	d.Exec(t, `INSERT INTO agents (workspace_id, name, owner_kind, cost_cap_usd, builtin) VALUES ($1, 'Observer', 'user', 1, true)`, other)

	for _, id := range []uuid.UUID{uuid.MustParse(workspace.DefaultID), other} {
		report, err := checker.Check(workspace.With(t.Context(), workspace.Workspace{ID: id}))
		if err != nil || !report.OK || len(report.Problems) != 0 {
			t.Errorf("workspace %s reads %+v, %v", id, report, err)
		}
	}
}

func TestSkippedRowsAreNotesAndNeverMakeTheReportFail(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	logger, _ := logtest.New()
	ctx := workspace.With(t.Context(), workspace.Default())
	checker := New(d.DB, secretkeys.New(d.DB, sealed.Key("0123456789abcdef0123456789abcdef"), logger))
	d.Exec(t, `INSERT INTO runs (workspace_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin, state, failure_code, finished_at)
		VALUES ($1, 'ask', 'ask', 'user', gen_random_uuid(), 'Ada', 'person', 'failed', 'interrupted_by_upgrade', now())`, workspace.DefaultID)

	report, err := checker.Check(ctx)
	if err != nil || !report.OK || len(report.Problems) != 0 || len(report.Notes) != 1 || !strings.HasPrefix(report.Notes[0], "1 runs were copied as failed with interrupted_by_upgrade") {
		t.Fatalf("an interrupted run reads %+v, %v", report, err)
	}
}

func TestACheckThatCannotReadSaysWhichReadFailed(t *testing.T) {
	t.Parallel()
	logger, _ := logtest.New()
	key := sealed.Key("0123456789abcdef0123456789abcdef")
	ctx := workspace.With(t.Context(), workspace.Default())

	cancelled := dbtest.New(t)
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := New(cancelled.DB, secretkeys.New(cancelled.DB, key, logger)).Check(stopped); err == nil || !strings.Contains(err.Error(), "list the schema problems") {
		t.Errorf("a cancelled context gives %v, want the problems read named", err)
	}

	lost := dbtest.New(t)
	ring := secretkeys.New(lost.DB, key, logger)
	if err := ring.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	value, err := ring.Seal(ctx, sealed.DatasourcePurpose("query"), pgtype.UUID{Bytes: id, Valid: true}, []byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	lost.Exec(t, `INSERT INTO datasources (id, workspace_id, uid, kind, type, name, config, secrets, secret_names) VALUES ($1, $2, 'lost', 'query', 'prometheus', 'lost', '{}'::jsonb, $3, ARRAY['password'])`, id, workspace.DefaultID, value)
	lost.Exec(t, `DROP TABLE workspace_secret_keys CASCADE`)
	if _, err := New(lost.DB, secretkeys.New(lost.DB, key, logger)).Check(ctx); !errors.Is(err, sealed.ErrKeyLookup) {
		t.Errorf("an unreadable key table gives %v, want ErrKeyLookup", err)
	}

	noNotes := dbtest.New(t)
	noNotes.Exec(t, `DROP FUNCTION schema_notes()`)
	checker := New(noNotes.DB, secretkeys.New(noNotes.DB, key, logger))
	if _, err := checker.Check(ctx); err == nil || !strings.Contains(err.Error(), "list the schema notes") {
		t.Errorf("a missing notes function gives %v, want the notes read named", err)
	}

	router := gin.New()
	router.Use(func(c *gin.Context) {
		c.Request = c.Request.WithContext(auth.WithPrincipal(workspace.With(c.Request.Context(), workspace.Default()), auth.Principal{Kind: auth.KindUser, ID: uuid.NewString(), Name: "Ada", Role: auth.RoleAdmin}))
	})
	NewHandler(checker, logger).Register(auth.NewRoutes(router.Group("/api/v1")))
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/workspace/schema-check", nil))
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "notes") {
		t.Errorf("a failed check answers %d %s, want a bare 500", w.Code, w.Body.String())
	}
}

func TestOnlyAnAdminReadsTheReport(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	logger, _ := logtest.New()
	checker := New(d.DB, secretkeys.New(d.DB, sealed.Key("0123456789abcdef0123456789abcdef"), logger))
	serve := func(role auth.Role) *httptest.ResponseRecorder {
		var id string
		if err := d.SQLDB(t).QueryRowContext(t.Context(), `WITH u AS (INSERT INTO users (oidc_issuer, oidc_subject, email, name, role) VALUES ('https://idp', $1, md5($1) || '@example.com', $1, $2) RETURNING id, role), m AS (INSERT INTO workspace_members (workspace_id, user_id, role) SELECT '00000000-0000-0000-0000-000000000001', id, role FROM u) SELECT id FROM u`, string(role), string(role)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		router := gin.New()
		router.Use(func(c *gin.Context) {
			c.Request = c.Request.WithContext(auth.WithPrincipal(c.Request.Context(), auth.Principal{Kind: auth.KindUser, ID: id, Name: string(role), Role: role}))
		})
		NewHandler(checker, logger).Register(auth.NewRoutes(router.Group("/api/v1")))
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/workspace/schema-check", nil))
		return w
	}
	if w := serve(auth.RoleEditor); w.Code != http.StatusForbidden {
		t.Errorf("an editor gets %d, want 403", w.Code)
	}
	w := serve(auth.RoleAdmin)
	var body Report
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &body) != nil || !body.OK || body.Problems == nil {
		t.Errorf("an Admin gets %d %s, want an ok report with an empty list", w.Code, w.Body.String())
	}
}
