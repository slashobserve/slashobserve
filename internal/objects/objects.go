package objects

import (
	"context"
	"errors"
	"slices"
	"unicode/utf8"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
)

const (
	DefaultBudget = 2000
	MinBudget     = 200
	MaxBudget     = 16000
)

var (
	ErrNotFound    = errors.New("object not found")
	ErrUnknownKind = errors.New("unknown object kind")
)

type Kind interface {
	Name() string
	Card(ctx context.Context, p auth.Principal, ref Ref, budget int) (Card, error)
	State(ctx context.Context, p auth.Principal, ref Ref) (lifecycle.View, error)
}

type Ref struct{ Kind, ID, Parent string }

func (r Ref) size() int { return len(r.Kind) + len(r.ID) + len(r.Parent) }

type Card struct {
	Ref        Ref
	Title      string
	Text       string
	Links      []Ref
	Folder     string
	AdminsOnly bool
}

func (c Card) Size() int {
	n := len(c.Title) + len(c.Text)
	for _, l := range c.Links {
		n += l.size()
	}
	return n
}

type Registry struct {
	kinds map[string]Kind
}

func New(kinds ...Kind) *Registry {
	r := &Registry{kinds: map[string]Kind{}}
	for _, k := range kinds {
		if _, dup := r.kinds[k.Name()]; dup {
			panic("objects: kind " + k.Name() + " registered twice")
		}
		r.kinds[k.Name()] = k
	}
	return r
}

func (r *Registry) Kinds() []string {
	names := make([]string, 0, len(r.kinds))
	for name := range r.kinds {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func (r *Registry) kind(name string) (Kind, error) {
	if k, ok := r.kinds[name]; ok {
		return k, nil
	}
	return nil, ErrUnknownKind
}

func (r *Registry) Card(ctx context.Context, p auth.Principal, ref Ref, budget int) (Card, error) {
	k, err := r.kind(ref.Kind)
	if err != nil {
		return Card{}, err
	}
	budget = clampBudget(budget)
	card, err := k.Card(ctx, p, ref, budget)
	if err != nil {
		return Card{}, err
	}
	if !shown(ctx, card) {
		card = withheld(card)
	}
	return fit(card, budget), nil
}

func (r *Registry) State(ctx context.Context, p auth.Principal, ref Ref) (lifecycle.View, error) {
	k, err := r.kind(ref.Kind)
	if err != nil {
		return lifecycle.View{}, err
	}
	return k.State(ctx, p, ref)
}

func clampBudget(budget int) int {
	if budget <= 0 {
		return DefaultBudget
	}
	return min(max(budget, MinBudget), MaxBudget)
}

const cutMark = "…"

func fit(c Card, budget int) Card {
	if over := c.Size() - budget; over > 0 {
		c.Text = Cut(c.Text, len(c.Text)-over)
	}
	for c.Size() > budget && len(c.Links) > 0 {
		c.Links = c.Links[:len(c.Links)-1]
	}
	if over := c.Size() - budget; over > 0 {
		c.Title = Cut(c.Title, len(c.Title)-over)
	}
	return c
}

func Cut(s string, most int) string {
	if len(s) <= most {
		return s
	}
	if most < len(cutMark) {
		return ""
	}
	end := most - len(cutMark)
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	return s[:end] + cutMark
}
