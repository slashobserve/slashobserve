package workspace

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

const PathPrefix = "/w/"

var nowhere = Workspace{ID: uuid.Max}

func Nowhere() Workspace {
	return nowhere
}

type Name struct {
	Slug      string
	Workspace Workspace
}

func (n Name) Base() string {
	return Base(n.Slug)
}

func Base(slug string) string {
	return PathPrefix + slug
}

type namedKey struct{}

func WithNamed(ctx context.Context, n Name) context.Context {
	return With(context.WithValue(ctx, namedKey{}, n), n.Workspace)
}

func Named(ctx context.Context) (Name, bool) {
	n, ok := ctx.Value(namedKey{}).(Name)
	return n, ok
}

func ParsePath(escaped string) (slug, rest string, ok bool) {
	after, found := strings.CutPrefix(escaped, PathPrefix)
	if !found {
		return "", "", false
	}
	slug, tail, more := strings.Cut(after, "/")
	if !ValidSlug(slug) {
		return "", "", false
	}
	if !more {
		return slug, "/", true
	}
	return slug, "/" + tail, true
}

func (s *Served) ToSearch(ctx context.Context) []Workspace {
	named, ok := Named(ctx)
	if !ok {
		return s.All()
	}
	if !s.Serves(named.Workspace) {
		return nil
	}
	return []Workspace{named.Workspace}
}
