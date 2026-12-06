package provision

import (
	"context"
	"log/slog"
	"slices"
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
	open func(dir string) *Provisioner

	mu     sync.RWMutex
	by     map[uuid.UUID]*Provisioner
	others []string
}

func NewSet(logger *slog.Logger, dash *dashboards.Service, access *folders.Access, database *db.DB, targets []Target) *Set {
	set := &Set{
		open: func(dir string) *Provisioner { return New(logger, dash, access, database, dir) },
		by:   make(map[uuid.UUID]*Provisioner, len(targets)),
	}
	for _, t := range targets {
		set.Add(t)
	}
	return set
}

func (s *Set) Add(t Target) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.by[t.Workspace.ID]; ok {
		return
	}
	p := s.open(t.Dir)
	if t.Workspace.ID == workspace.Default().ID {
		p.skip = s.otherSlugs
	} else {
		s.others = append(s.others, t.Slug)
	}
	s.by[t.Workspace.ID] = p
}

func (s *Set) otherSlugs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return slices.Clone(s.others)
}

func (s *Set) of(ctx context.Context) (*Provisioner, bool) {
	w, ok := workspace.From(ctx)
	if !ok {
		return nil, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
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

func (s *Set) Watch(ctx context.Context, served *workspace.Served) {
	served.Each(ctx, func(ctx context.Context) {
		if p, ok := s.of(ctx); ok {
			p.Watch(ctx)
		}
	})
}
