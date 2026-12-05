package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/scheduler"
	"github.com/slashobserve/slashobserve/internal/server"
	"github.com/slashobserve/slashobserve/pkg/extension"
)

var reservedMountPaths = []string{"/", "/healthz", "/readyz", "/metrics"}

func loadSettings(set extension.Set) (config.Config, error) {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return config.Config{}, described("invalid_config", err)
	}
	if err := set.Validate(); err != nil {
		return config.Config{}, described("extension_invalid", err)
	}
	if set.Configure != nil {
		if err := set.Configure(config.EditionLookup(os.LookupEnv)); err != nil {
			return config.Config{}, withheld("extension_configure_failed", err)
		}
	}
	return cfg, nil
}

func editionEnv(logger *slog.Logger, database *db.DB, serverID string, publicURL *url.URL) extension.Env {
	var own *url.URL
	if publicURL != nil {
		copied := *publicURL
		own = &copied
	}
	return extension.Env{Logger: logger, DB: database, ServerID: serverID, PublicURL: own}
}

func startExtension(ctx context.Context, set extension.Set, env extension.Env) (extension.Parts, func(), error) {
	if set.Start == nil {
		return extension.Parts{}, func() {}, nil
	}
	parts, err := set.Start(ctx, env)
	if err != nil {
		return extension.Parts{}, nil, withheld("extension_start_failed", err)
	}
	if err := parts.Validate(); err != nil {
		return extension.Parts{}, nil, described("extension_invalid", err)
	}
	env.Logger.Info("extension started", slog.String("extension", set.Name))
	return parts, startLoops(ctx, set.Name, parts.Loops, env.Logger), nil
}

func startLoops(ctx context.Context, extensionName string, loops []extension.Loop, logger *slog.Logger) func() {
	loopCtx, cancel := context.WithCancel(ctx)
	var running sync.WaitGroup
	for _, loop := range loops {
		running.Go(func() { loop.Run(loopCtx) })
	}
	return func() {
		cancel()
		stopped := make(chan struct{})
		go func() {
			running.Wait()
			close(stopped)
		}()
		select {
		case <-stopped:
		case <-time.After(shutdownTimeout):
			logger.Warn("extension loops did not stop in time", slog.String("extension", extensionName))
		}
	}
}

func registerJobs(jobs *scheduler.Scheduler, extra []extension.Job) error {
	for _, job := range extra {
		if jobs.Registered(job.Name) {
			return described("extension_invalid", fmt.Errorf("job %q is already a job of the server", job.Name))
		}
		jobs.Register(job.Name, job.Every, job.Run)
	}
	return nil
}

func newHandler(opts server.Options, parts extension.Parts) (http.Handler, error) {
	if err := checkNamesAreFree(opts, parts); err != nil {
		return nil, described("extension_invalid", err)
	}
	var routeFailed bool
	registrars := make([]server.Registrar, len(parts.API))
	for i, r := range parts.API {
		registrars[i] = guardedRegistrar{inner: r, failed: &routeFailed}
	}
	opts.API = slices.Concat(opts.API, registrars)
	opts.Mounts = slices.Concat(opts.Mounts, parts.Mounts)
	opts.Readiness = slices.Concat(opts.Readiness, parts.Readiness)
	handler, err := server.New(opts)
	switch {
	case routeFailed:
		return nil, described("extension_invalid", errors.New("an extension route could not be registered, usually because the server already serves its path"))
	case err != nil:
		return nil, described("http_setup_failed", err)
	}
	return handler, nil
}

func checkNamesAreFree(opts server.Options, parts extension.Parts) error {
	paths := make(map[string]bool, len(reservedMountPaths)+len(opts.Mounts))
	for _, path := range reservedMountPaths {
		paths[path] = true
	}
	for _, m := range opts.Mounts {
		paths[m.Path] = true
	}
	checks := make(map[string]bool, len(opts.Readiness))
	for _, c := range opts.Readiness {
		checks[c.Name] = true
	}
	var errs []error
	for _, m := range parts.Mounts {
		if paths[m.Path] {
			errs = append(errs, fmt.Errorf("mount path %q is already served by the server", m.Path))
		}
	}
	for _, c := range parts.Readiness {
		if checks[c.Name] {
			errs = append(errs, fmt.Errorf("readiness check %q is already a check of the server", c.Name))
		}
	}
	return errors.Join(errs...)
}

type guardedRegistrar struct {
	inner  extension.Registrar
	failed *bool
}

func (g guardedRegistrar) Register(api auth.Routes) {
	defer func() {
		if recover() != nil {
			*g.failed = true
		}
	}()
	g.inner.Register(api)
}
