package provision

import (
	"context"
	"log/slog"
	"sync"

	"github.com/google/uuid"

	"github.com/slashobserve/slashobserve/internal/dashboards"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

type Target struct {
	Workspace workspace.Workspace
	Slug      string
	Dir       string
}

type Set struct {
	by    map[uuid.UUID]*Provisioner
	order []workspace.Workspace
}

func NewSet(logger *slog.Logger, dash *dashboards.Service, access *folders.Access, database *db.DB, targets []Target) *Set {
	set := &Set{by: make(map[uuid.UUID]*Provisioner, len(targets))}
	var others []string
	for _, t := range targets {
		if t.Workspace.ID != workspace.Default().ID {
			others = append(others, t.Slug)
		}
	}
	for _, t := range targets {
		p := New(logger, dash, access, database, t.Dir)
		if t.Workspace.ID == workspace.Default().ID {
			p.skip = others
		}
		set.by[t.Workspace.ID] = p
		set.order = append(set.order, t.Workspace)
	}
	return set
}

func (s *Set) of(ctx context.Context) (*Provisioner, bool) {
	w, ok := workspace.From(ctx)
	if !ok {
		return nil, false
	}
	p, ok := s.by[w.ID]
	return p, ok
}

func (s *Set) Run(ctx context.Context) error {
	p, ok := s.of(ctx)
	if !ok {
		return ErrOff
	}
	return p.Run(ctx)
}

func (s *Set) Report(ctx context.Context) (Report, error) {
	p, ok := s.of(ctx)
	if !ok {
		return Report{}, nil
	}
	return p.Report(ctx)
}

func (s *Set) Watch(ctx context.Context) {
	var wg sync.WaitGroup
	for _, w := range s.order {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.by[w.ID].Watch(workspace.With(ctx, w))
		}()
	}
	wg.Wait()
}
