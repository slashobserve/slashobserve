package workspace

import (
	"bytes"
	"context"
	"log/slog"
	"slices"

	"github.com/google/uuid"
)

type Served struct {
	ids map[uuid.UUID]struct{}
}

func NewServed(ws ...Workspace) *Served {
	s := &Served{ids: make(map[uuid.UUID]struct{}, len(ws))}
	for _, w := range ws {
		s.ids[w.ID] = struct{}{}
	}
	return s
}

func (s *Served) All() []Workspace {
	out := make([]Workspace, 0, len(s.ids))
	for id := range s.ids {
		out = append(out, Workspace{ID: id})
	}
	slices.SortFunc(out, func(a, b Workspace) int { return bytes.Compare(a.ID[:], b.ID[:]) })
	return out
}

// A payload from a server that predates workspaces has no workspace field and belongs to the default one.
func (s *Served) Admit(ctx context.Context, logger *slog.Logger, channel, field string) (context.Context, bool) {
	w := Default()
	if field != "" {
		id, err := uuid.Parse(field)
		if err != nil {
			logger.DebugContext(ctx, "notification with a malformed workspace dropped", slog.String("channel", channel))
			return ctx, false
		}
		w = Workspace{ID: id}
	}
	if _, ok := s.ids[w.ID]; !ok {
		logger.DebugContext(ctx, "notification for a workspace this server does not serve dropped", slog.String("channel", channel), slog.String("workspace_id", w.ID.String()))
		return ctx, false
	}
	return With(ctx, w), true
}

func Field(ctx context.Context) string {
	if w, ok := From(ctx); ok {
		return w.ID.String()
	}
	return ""
}
