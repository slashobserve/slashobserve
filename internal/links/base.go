package links

import (
	"context"
	"net/url"

	"github.com/slashobserve/slashobserve/internal/workspace"
)

type Base struct {
	public *url.URL
	served *workspace.Served
	multi  bool
}

func NewBase(public *url.URL, served *workspace.Served, multi bool) Base {
	return Base{public: public, served: served, multi: multi}
}

func (b Base) For(ctx context.Context) *url.URL {
	return b.Under(ctx, b.public)
}

func (b Base) Under(ctx context.Context, root *url.URL) *url.URL {
	prefix := b.prefix(ctx)
	if root == nil || prefix == "" {
		return root
	}
	return root.JoinPath(prefix)
}

func (b Base) Path(ctx context.Context) *url.URL {
	prefix := b.prefix(ctx)
	if prefix == "" {
		return nil
	}
	return &url.URL{Path: prefix}
}

func (b Base) prefix(ctx context.Context) string {
	if !b.multi || b.served == nil {
		return ""
	}
	w, ok := workspace.From(ctx)
	if !ok {
		return ""
	}
	if slug := b.served.Slug(w); slug != "" {
		return workspace.Base(slug)
	}
	return ""
}
