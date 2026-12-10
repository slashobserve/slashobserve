package serve

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	wire "github.com/a2aproject/a2a-go/v2/a2a"
	"github.com/a2aproject/a2a-go/v2/a2asrv"
)

func after(t *testing.T, ctx context.Context, err error) (string, error) {
	t.Helper()
	var buf bytes.Buffer
	f := failures{logger: slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	ctx, callCtx := a2asrv.NewCallContext(ctx, nil)
	resp := &a2asrv.Response{Err: err}
	if got := f.After(ctx, callCtx, resp); got != nil {
		t.Fatal(got)
	}
	return buf.String(), resp.Err
}

func TestFailuresKeepsOnlyWhatTheCallerMaySee(t *testing.T) {
	t.Parallel()
	public := wire.NewError(wire.ErrInvalidParams, "subject is not a service")
	logged, got := after(t, t.Context(), fmt.Errorf("internal context: %w", public))
	if got != error(public) || logged != "" {
		t.Fatalf("got %v, logged %q", got, logged)
	}
	_, got = after(t, t.Context(), fmt.Errorf("pg: secret: %w", wire.ErrTaskNotFound))
	if got != wire.ErrTaskNotFound {
		t.Fatalf("got %v", got)
	}
	logged, got = after(t, t.Context(), errors.New("token sot_abc"))
	if got != wire.ErrInternalError || strings.Contains(logged, "sot_") || !strings.Contains(logged, "error_type") {
		t.Fatalf("got %v, logged %q", got, logged)
	}
}

func TestFailuresLogsAGoneClientAtDebugOnly(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	logged, got := after(t, ctx, context.Canceled)
	if !errors.Is(got, context.Canceled) || !strings.Contains(logged, "client went away") {
		t.Fatalf("got %v, logged %q", got, logged)
	}
	logged, got = after(t, t.Context(), context.DeadlineExceeded)
	if !errors.Is(got, context.DeadlineExceeded) || logged != "" {
		t.Fatalf("got %v, logged %q", got, logged)
	}
	if _, got := after(t, t.Context(), nil); got != nil {
		t.Fatal(got)
	}
}

func TestScrubbedReplacesErrorsAtEveryDepth(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := slog.New(scrubbed{slog.NewJSONHandler(&buf, nil)}).With("cause", errors.New("sot_one")).WithGroup("g")
	logger.Info("m", "error", errors.New("sot_two"), //nolint:sloglint // a2a-go logs errors under this key
		slog.Group("inner", "err", errors.New("sot_three"), "n", 1), "plain", "kept")
	out := buf.String()
	if strings.Contains(out, "sot_") || !strings.Contains(out, `"plain":"kept"`) || !strings.Contains(out, `"n":1`) || strings.Count(out, "error_type") != 3 {
		t.Fatalf("log %s", out)
	}
}
