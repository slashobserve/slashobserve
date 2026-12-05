package extension_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/slashobserve/slashobserve/pkg/extension"
)

type noRoutes struct{}

func (noRoutes) Register(extension.Routes) {}

func okJob(name string, every time.Duration) extension.Job {
	return extension.Job{Name: name, Every: every, Run: func(context.Context) error { return nil }}
}

func okCheck(name string) extension.Check {
	return extension.Check{Name: name, Run: func(context.Context) error { return nil }}
}

func TestAnEmptyOrWellFormedSetOfPartsIsValid(t *testing.T) {
	t.Parallel()
	if err := (extension.Parts{}).Validate(); err != nil {
		t.Errorf("empty parts: %v", err)
	}
	parts := extension.Parts{
		API:       []extension.Registrar{noRoutes{}},
		Mounts:    []extension.Mount{{Path: "/ee", Handler: http.NotFoundHandler()}, {Path: "/apifoo", Handler: http.NotFoundHandler()}},
		Jobs:      []extension.Job{okJob("a", time.Second), okJob("b", time.Hour)},
		Loops:     []extension.Loop{{Name: "loop", Run: func(context.Context) {}}},
		Readiness: []extension.Check{okCheck("a"), okCheck("b")},
	}
	if err := parts.Validate(); err != nil {
		t.Errorf("valid parts: %v", err)
	}
}

func TestPartsThatCouldBreakTheServerAreRefusedByName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		parts extension.Parts
		want  []string
	}{
		{"a nil registrar", extension.Parts{API: []extension.Registrar{nil}}, []string{"API registrar 0 is nil"}},
		{"a mount without a slash", extension.Parts{Mounts: []extension.Mount{{Path: "ee", Handler: http.NotFoundHandler()}}}, []string{`mount path "ee" must start with /`}},
		{"a mount at the API root", extension.Parts{Mounts: []extension.Mount{{Path: "/api", Handler: http.NotFoundHandler()}}}, []string{`"/api" is under /api`}},
		{"a mount under the API", extension.Parts{Mounts: []extension.Mount{{Path: "/api/v1/public/x", Handler: http.NotFoundHandler()}}}, []string{`"/api/v1/public/x" is under /api`}},
		{"a mount with a parameter", extension.Parts{Mounts: []extension.Mount{{Path: "/ee/:id", Handler: http.NotFoundHandler()}}}, []string{`"/ee/:id" has a wildcard segment`}},
		{"a mount with a catch-all", extension.Parts{Mounts: []extension.Mount{{Path: "/ee/*rest", Handler: http.NotFoundHandler()}}}, []string{`"/ee/*rest" has a wildcard segment`}},
		{"a repeated mount", extension.Parts{Mounts: []extension.Mount{{Path: "/ee", Handler: http.NotFoundHandler()}, {Path: "/ee", Handler: http.NotFoundHandler()}}}, []string{`mount path "/ee" is listed twice`}},
		{"a mount without a handler", extension.Parts{Mounts: []extension.Mount{{Path: "/ee"}}}, []string{`mount "/ee" has no handler`}},
		{"a nameless job", extension.Parts{Jobs: []extension.Job{okJob("", time.Hour)}}, []string{"a job has no name"}},
		{"a repeated job", extension.Parts{Jobs: []extension.Job{okJob("a", time.Hour), okJob("a", time.Hour)}}, []string{`job "a" is listed twice`}},
		{"a job under a second", extension.Parts{Jobs: []extension.Job{okJob("a", time.Millisecond)}}, []string{`job "a" must run every whole number of seconds`}},
		{"a job on a fractional second", extension.Parts{Jobs: []extension.Job{okJob("a", 1500*time.Millisecond)}}, []string{`job "a" must run every whole number of seconds`}},
		{"a job without a function", extension.Parts{Jobs: []extension.Job{{Name: "a", Every: time.Hour}}}, []string{`job "a" has no function`}},
		{"a nameless loop", extension.Parts{Loops: []extension.Loop{{Run: func(context.Context) {}}}}, []string{"a background loop has no name"}},
		{"a loop without a function", extension.Parts{Loops: []extension.Loop{{Name: "l"}}}, []string{`background loop "l" has no function`}},
		{"a nameless check", extension.Parts{Readiness: []extension.Check{okCheck("")}}, []string{"a readiness check has no name"}},
		{"a repeated check", extension.Parts{Readiness: []extension.Check{okCheck("a"), okCheck("a")}}, []string{`readiness check "a" is listed twice`}},
		{"a check without a function", extension.Parts{Readiness: []extension.Check{{Name: "a"}}}, []string{`readiness check "a" has no function`}},
		{"several at once", extension.Parts{API: []extension.Registrar{nil}, Jobs: []extension.Job{okJob("", time.Hour)}}, []string{"API registrar 0 is nil", "a job has no name"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.parts.Validate()
			if err == nil {
				t.Fatal("accepted")
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("%q does not mention %q", err, want)
				}
			}
		})
	}
}

func oneMigration() fstest.MapFS {
	return fstest.MapFS{"00001_create_things.sql": {Data: []byte("-- +goose Up\nCREATE TABLE ee_things (id int);\n")}}
}

func TestAnExtensionThatDoesSomethingNeedsAName(t *testing.T) {
	t.Parallel()
	configure := func(func(string) (string, bool)) error { return nil }
	start := func(context.Context, extension.Env) (extension.Parts, error) { return extension.Parts{}, nil }
	for _, tc := range []struct {
		name string
		set  extension.Set
		ok   bool
	}{
		{"the zero set", extension.Set{}, true},
		{"a name alone", extension.Set{Name: "ee"}, true},
		{"a named set", extension.Set{Name: "ee", Configure: configure, Start: start}, true},
		{"settings without a name", extension.Set{Configure: configure}, false},
		{"parts without a name", extension.Set{Start: start}, false},
		{"migrations without a name", extension.Set{Migrations: []extension.MigrationSet{{Prefix: "ee_", Files: oneMigration()}}}, false},
		{"a named set with migrations", extension.Set{Name: "ee", Migrations: []extension.MigrationSet{{Prefix: "ee_", Files: oneMigration()}}}, true},
		{"migrations with no files", extension.Set{Name: "ee", Migrations: []extension.MigrationSet{{Prefix: "ee_", Files: fstest.MapFS{}}}}, false},
		{"migrations with no prefix", extension.Set{Name: "ee", Migrations: []extension.MigrationSet{{Files: oneMigration()}}}, false},
	} {
		if err := tc.set.Validate(); (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
}

func TestThePrincipalIsNotInAContextThatNoAuthWrapperTouched(t *testing.T) {
	t.Parallel()
	if _, ok := extension.PrincipalFrom(t.Context()); ok {
		t.Error("a bare context carries a principal")
	}
}
