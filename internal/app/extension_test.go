package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/opaquetoken"
	"github.com/slashobserve/slashobserve/pkg/extension"
)

const (
	testEditionGreeting = "SLASHOBSERVE_EE_TEST_GREETING"
	testEditionLicense  = "licence-key-that-must-not-be-logged"
)

type testEdition struct {
	greeting    string
	env         extension.Env
	jobRuns     atomic.Int32
	loopRunning atomic.Bool
	loopStopped atomic.Bool
	unready     atomic.Bool
}

func (e *testEdition) set() extension.Set {
	return extension.Set{Name: "test-edition", Configure: e.configure, Start: e.start}
}

func (e *testEdition) configure(lookup func(string) (string, bool)) error {
	greeting, ok := lookup(testEditionGreeting)
	if !ok || greeting == "" {
		return errors.New(testEditionGreeting + " is required")
	}
	e.greeting = greeting
	return nil
}

func (e *testEdition) start(_ context.Context, env extension.Env) (extension.Parts, error) {
	e.env = env
	return extension.Parts{
		API: []extension.Registrar{testEditionRoutes{e}},
		Mounts: []extension.Mount{{Path: "/test-edition/mount", Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("mounted"))
		})}},
		Jobs: []extension.Job{{Name: "test_edition_job", Every: time.Second, Run: func(context.Context) error {
			e.jobRuns.Add(1)
			return nil
		}}},
		Loops: []extension.Loop{{Name: "loop", Run: func(ctx context.Context) {
			e.loopRunning.Store(true)
			<-ctx.Done()
			e.loopStopped.Store(true)
		}}},
		Readiness: []extension.Check{{Name: "test-edition", Run: func(context.Context) error {
			if e.unready.Load() {
				return errors.New("not ready")
			}
			return nil
		}}},
	}, nil
}

type testEditionRoutes struct{ edition *testEdition }

func (r testEditionRoutes) Register(api extension.Routes) {
	api.GET("/test-edition/greeting", extension.RoleAdmin, func(c *gin.Context) {
		who, _ := extension.PrincipalFrom(c.Request.Context())
		c.JSON(http.StatusOK, gin.H{"greeting": r.edition.greeting, "name": who.Name})
	})
}

func editionSettings(t *testing.T, d *dbtest.Database, extra map[string]string) string {
	t.Helper()
	addr := freeAddr(t)
	env := map[string]string{
		"SLASHOBSERVE_DATABASE_URL": d.URL(),
		"SLASHOBSERVE_PUBLIC_URL":   "http://" + addr,
		"SLASHOBSERVE_HTTP_ADDR":    addr,
		"SLASHOBSERVE_SECRET_KEY":   strings.Repeat("ab", 32),
	}
	for k, v := range extra {
		env[k] = v
	}
	setSettings(t, env)
	return addr
}

func TestAnEditionAddsARouteAJobALoopAndAReadinessCheckThroughRun(t *testing.T) {
	d := dbtest.NewUnmigrated(t)
	dir := t.TempDir()
	adminKey, _, err := opaquetoken.New("sok_")
	if err != nil {
		t.Fatal(err)
	}
	editorKey, _, err := opaquetoken.New("sok_")
	if err != nil {
		t.Fatal(err)
	}
	adminFile := writeFile(t, dir, "admin.key", adminKey, 0o600)
	editorFile := writeFile(t, dir, "editor.key", editorKey, 0o600)
	accounts := writeFile(t, dir, "accounts.yaml", "serviceAccounts:\n  - name: admin-bot\n    role: admin\n    keyFile: "+adminFile+"\n  - name: editor-bot\n    role: editor\n    keyFile: "+editorFile+"\n", 0o600)
	addr := editionSettings(t, d, map[string]string{"SLASHOBSERVE_SERVICE_ACCOUNTS_FILE": accounts})
	t.Setenv(testEditionGreeting, "hello from the edition")

	edition := &testEdition{}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, edition.set()) }()
	b := booted{t: t, base: "http://" + addr}
	eventually(t, "readiness", done, func() bool {
		resp, err := http.Get(b.base + "/readyz") //nolint:noctx // a probe loop
		if err != nil {
			return false
		}
		_ = resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	})

	if edition.env.Logger == nil || edition.env.DB == nil || edition.env.ServerID == "" || edition.env.PublicURL == nil || edition.env.PublicURL.Host != addr {
		t.Errorf("the edition got an incomplete environment: %+v", edition.env)
	}

	const greeting = "/api/v1/test-edition/greeting"
	if status, body := b.do(http.MethodGet, greeting, "", ""); status != http.StatusUnauthorized || body["code"] != "unauthenticated" {
		t.Errorf("anonymous = %d %v", status, body)
	}
	if status, body := b.do(http.MethodGet, greeting, editorKey, ""); status != http.StatusForbidden || body["code"] != "forbidden_role" {
		t.Errorf("an editor on an admin route = %d %v", status, body)
	}
	if status, body := b.do(http.MethodGet, greeting, adminKey, ""); status != http.StatusOK || body["greeting"] != "hello from the edition" || body["name"] != "admin-bot" {
		t.Errorf("an admin = %d %v", status, body)
	}
	if status, me := b.do(http.MethodGet, "/api/v1/me", adminKey, ""); status != http.StatusOK || me["name"] != "admin-bot" {
		t.Errorf("a core route next to the edition's = %d %v", status, me)
	}
	if status, body := b.do(http.MethodGet, "/test-edition/mount", "", ""); status != http.StatusOK || body["raw"] != "mounted" {
		t.Errorf("mount = %d %v", status, body)
	}

	status, ready := b.do(http.MethodGet, "/readyz", "", "")
	checks, _ := ready["checks"].(map[string]any)
	if status != http.StatusOK || checks["test-edition"] != "ok" || checks["database"] != "ok" {
		t.Errorf("readyz = %d %v", status, ready)
	}
	edition.unready.Store(true)
	status, ready = b.do(http.MethodGet, "/readyz", "", "")
	checks, _ = ready["checks"].(map[string]any)
	if status != http.StatusServiceUnavailable || checks["test-edition"] != "error" || checks["database"] != "ok" {
		t.Errorf("readyz with the edition not ready = %d %v", status, ready)
	}

	eventually(t, "the edition's job", done, func() bool { return edition.jobRuns.Load() > 0 })
	if !edition.loopRunning.Load() {
		t.Error("the edition's loop never started")
	}

	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run = %v", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("the server did not stop")
	}
	if !edition.loopStopped.Load() {
		t.Error("the edition's loop was still running after the server stopped")
	}
}

func TestAnEditionThatCannotConfigureOrStartStopsTheServerWithoutEchoingItsFailure(t *testing.T) {
	d := dbtest.New(t)
	for _, tc := range []struct {
		name   string
		set    func() extension.Set
		code   string
		detail string
	}{
		{"a setting that is not valid", func() extension.Set { return (&testEdition{}).set() }, "invalid_config", testEditionGreeting + " is required"},
		{"a set with parts and no name", func() extension.Set {
			return extension.Set{Start: func(context.Context, extension.Env) (extension.Parts, error) { return extension.Parts{}, nil }}
		}, "extension_invalid", "needs a name"},
		{"a start that fails", func() extension.Set {
			return extension.Set{Name: "ee", Start: func(context.Context, extension.Env) (extension.Parts, error) {
				return extension.Parts{}, errors.New("rejected " + testEditionLicense)
			}}
		}, "extension_start_failed", ""},
		{"parts the server refuses", func() extension.Set {
			return extension.Set{Name: "ee", Start: func(context.Context, extension.Env) (extension.Parts, error) {
				return extension.Parts{Jobs: []extension.Job{{Name: "fast", Every: time.Millisecond, Run: func(context.Context) error { return nil }}}}, nil
			}}
		}, "extension_invalid", `job "fast" must run every whole number of seconds`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			editionSettings(t, d, nil)
			t.Setenv(testEditionGreeting, "")
			err := Run(t.Context(), tc.set())
			record, logs := exitRecord(t, err)
			if record["error_code"] != tc.code || (tc.detail != "" && !strings.Contains(record["detail"].(string), tc.detail)) {
				t.Errorf("run = %v", record)
			}
			if tc.code == "extension_start_failed" && record["detail"] != nil {
				t.Errorf("a start failure kept its text: %v", record)
			}
			logs.AssertAbsent(t, testEditionLicense)
		})
	}
}

func TestTheZeroSetAddsNothing(t *testing.T) {
	t.Parallel()
	parts, stop, err := startExtension(t.Context(), extension.Set{}, extension.Env{})
	if err != nil || len(parts.API)+len(parts.Mounts)+len(parts.Jobs)+len(parts.Loops)+len(parts.Readiness) != 0 {
		t.Errorf("the zero set started %+v, %v", parts, err)
	}
	stop()
}
