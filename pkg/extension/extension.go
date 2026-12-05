package extension

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/server"
)

type (
	Routes    = auth.Routes
	Registrar = server.Registrar
	Mount     = server.Mount
	Check     = server.Check
	Role      = auth.Role
	Principal = auth.Principal
	DB        = db.DB

	MigrationSet = db.MigrationSet
)

const (
	RoleViewer    = auth.RoleViewer
	RoleCommenter = auth.RoleCommenter
	RoleEditor    = auth.RoleEditor
	RoleAdmin     = auth.RoleAdmin
)

func PrincipalFrom(ctx context.Context) (Principal, bool) {
	return auth.FromContext(ctx)
}

type Set struct {
	Name       string
	Configure  func(lookup func(string) (string, bool)) error
	Migrations []MigrationSet
	Start      func(ctx context.Context, env Env) (Parts, error)
}

func (s Set) Validate() error {
	var errs []error
	if s.Name == "" && (s.Configure != nil || s.Start != nil || len(s.Migrations) > 0) {
		errs = append(errs, errors.New("an extension with settings, migrations or parts needs a name"))
	}
	errs = append(errs, db.ValidateMigrationSets(s.Migrations))
	return errors.Join(errs...)
}

type Env struct {
	Logger    *slog.Logger
	DB        *DB
	ServerID  string
	PublicURL *url.URL
}

type Job struct {
	Name  string
	Every time.Duration
	Run   func(context.Context) error
}

type Loop struct {
	Name string
	Run  func(context.Context)
}

type Parts struct {
	API       []Registrar
	Mounts    []Mount
	Jobs      []Job
	Loops     []Loop
	Readiness []Check
}

func (p Parts) Validate() error {
	var errs []error
	for i, r := range p.API {
		if r == nil {
			errs = append(errs, fmt.Errorf("API registrar %d is nil", i))
		}
	}
	errs = append(errs, validateMounts(p.Mounts)...)
	errs = append(errs, validateJobs(p.Jobs)...)
	errs = append(errs, validateLoops(p.Loops)...)
	errs = append(errs, validateChecks(p.Readiness)...)
	return errors.Join(errs...)
}

func validateMounts(mounts []Mount) []error {
	var errs []error
	seen := map[string]bool{}
	for _, m := range mounts {
		switch {
		case !strings.HasPrefix(m.Path, "/"):
			errs = append(errs, fmt.Errorf("mount path %q must start with /", m.Path))
		case m.Path == "/api" || strings.HasPrefix(m.Path, "/api/"):
			errs = append(errs, fmt.Errorf("mount path %q is under /api, where every route goes through the auth wrappers", m.Path))
		case strings.ContainsAny(m.Path, ":*"):
			errs = append(errs, fmt.Errorf("mount path %q has a wildcard segment", m.Path))
		case seen[m.Path]:
			errs = append(errs, fmt.Errorf("mount path %q is listed twice", m.Path))
		}
		if m.Handler == nil {
			errs = append(errs, fmt.Errorf("mount %q has no handler", m.Path))
		}
		seen[m.Path] = true
	}
	return errs
}

func validateJobs(jobs []Job) []error {
	var errs []error
	seen := map[string]bool{}
	for _, j := range jobs {
		switch {
		case j.Name == "":
			errs = append(errs, errors.New("a job has no name"))
		case seen[j.Name]:
			errs = append(errs, fmt.Errorf("job %q is listed twice", j.Name))
		}
		if j.Every < time.Second || j.Every%time.Second != 0 {
			errs = append(errs, fmt.Errorf("job %q must run every whole number of seconds", j.Name))
		}
		if j.Run == nil {
			errs = append(errs, fmt.Errorf("job %q has no function", j.Name))
		}
		seen[j.Name] = true
	}
	return errs
}

func validateLoops(loops []Loop) []error {
	var errs []error
	for _, l := range loops {
		if l.Name == "" {
			errs = append(errs, errors.New("a background loop has no name"))
		}
		if l.Run == nil {
			errs = append(errs, fmt.Errorf("background loop %q has no function", l.Name))
		}
	}
	return errs
}

func validateChecks(checks []Check) []error {
	var errs []error
	seen := map[string]bool{}
	for _, c := range checks {
		switch {
		case c.Name == "":
			errs = append(errs, errors.New("a readiness check has no name"))
		case seen[c.Name]:
			errs = append(errs, fmt.Errorf("readiness check %q is listed twice", c.Name))
		}
		if c.Run == nil {
			errs = append(errs, fmt.Errorf("readiness check %q has no function", c.Name))
		}
		seen[c.Name] = true
	}
	return errs
}
