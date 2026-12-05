package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	_ "time/tzdata"

	"github.com/slashobserve/slashobserve/internal/app"
	"github.com/slashobserve/slashobserve/pkg/extension"
)

var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(app.Healthcheck(os.LookupEnv))
	}
	if len(os.Args) > 1 && os.Args[1] == "--version" {
		fmt.Println(version + " (" + commit + ")")
		return
	}
	app.Version, app.Commit = version, commit
	if err := app.Run(context.Background(), extension.Set{}); err != nil {
		slog.Error("server exiting", app.ExitAttrs(err)...)
		os.Exit(1)
	}
}
