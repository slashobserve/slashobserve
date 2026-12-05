package app

import (
	"context"
	"log/slog"
	"os"

	"github.com/slashobserve/slashobserve/internal/config"
	"github.com/slashobserve/slashobserve/internal/scheduler"
	"github.com/slashobserve/slashobserve/pkg/extension"
)

func loadSettings(set extension.Set) (config.Config, error) {
	cfg, err := config.Load(os.LookupEnv)
	if err != nil {
		return config.Config{}, described("invalid_config", err)
	}
	if err := set.Validate(); err != nil {
		return config.Config{}, described("extension_invalid", err)
	}
	if set.Configure != nil {
		if err := set.Configure(os.LookupEnv); err != nil {
			return config.Config{}, described("invalid_config", err)
		}
	}
	return cfg, nil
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
	stops := make([]func(), len(loops))
	for i, loop := range loops {
		stops[i] = startBackground(ctx, extensionName+" "+loop.Name, loop.Run, logger)
	}
	return func() {
		for i := len(stops) - 1; i >= 0; i-- {
			stops[i]()
		}
	}
}

func registerJobs(jobs *scheduler.Scheduler, extra []extension.Job) {
	for _, job := range extra {
		jobs.Register(job.Name, job.Every, job.Run)
	}
}
