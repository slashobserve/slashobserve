package scheduler

import (
	"context"
	"errors"

	"github.com/slashobserve/slashobserve/internal/workspace"
)

func PerWorkspace(served *workspace.Served, fn func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		var errs []error
		for _, w := range served.All() {
			if err := ctx.Err(); err != nil {
				errs = append(errs, err)
				break
			}
			if err := fn(workspace.With(ctx, w)); err != nil {
				errs = append(errs, err)
			}
		}
		return errors.Join(errs...)
	}
}
