package workspace

import (
	"context"
	"log/slog"
)

const logKey = "workspace_id"

type logHandler struct {
	slog.Handler
}

func LogHandler(next slog.Handler) slog.Handler {
	return logHandler{Handler: next}
}

func (h logHandler) Handle(ctx context.Context, r slog.Record) error {
	if w, ok := From(ctx); ok {
		r = r.Clone()
		r.AddAttrs(slog.String(logKey, w.ID.String()))
	}
	return h.Handler.Handle(ctx, r)
}

func (h logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return logHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h logHandler) WithGroup(name string) slog.Handler {
	return logHandler{Handler: h.Handler.WithGroup(name)}
}
