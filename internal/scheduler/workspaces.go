package scheduler

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/slashobserve/slashobserve/internal/workspace"
)

// A slow workspace gets only its share of what is left of the lease deadline, so the ones after it still run, and the start rotates so no workspace is always last.
func PerWorkspace(served *workspace.Served, fn func(context.Context) error) func(context.Context) error {
	var runs atomic.Uint64
	return func(ctx context.Context) error {
		all := served.All()
		if len(all) == 0 {
			return nil
		}
		start := int((runs.Add(1) - 1) % uint64(len(all)))
		deadline, bounded := ctx.Deadline()
		var errs []error
		for i := range all {
			if err := ctx.Err(); err != nil {
				errs = append(errs, err)
				break
			}
			w := all[(start+i)%len(all)]
			wctx, cancel := ctx, context.CancelFunc(func() {})
			if bounded && len(all) > 1 {
				wctx, cancel = context.WithTimeout(ctx, time.Until(deadline)/time.Duration(len(all)-i))
			}
			if err := fn(workspace.With(wctx, w)); err != nil {
				errs = append(errs, err)
			}
			cancel()
		}
		return errors.Join(errs...)
	}
}
