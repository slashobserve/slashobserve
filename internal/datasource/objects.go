package datasource

import (
	"context"
	"errors"
	"fmt"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
	"github.com/slashobserve/slashobserve/internal/objects"
)

func (r *Registry) Objects() []objects.Kind {
	return []objects.Kind{datasourceObjects{r}}
}

func AccessFor(ctx context.Context, p auth.Principal) context.Context {
	if a, ok := AccessFrom(ctx); ok && a.By.Kind == p.Kind && a.By.ID == p.ID {
		return ctx
	}
	return WithAccess(ctx, Access{By: p})
}

func (r *Registry) Readable(ctx context.Context, p auth.Principal, uid string) (Instance, error) {
	in, err := r.Describe(AccessFor(ctx, p), uid)
	if errors.Is(err, ErrNotVisible) {
		return Instance{}, objects.ErrNotFound
	}
	return in, err
}

type datasourceObjects struct{ r *Registry }

func (datasourceObjects) Name() string { return "datasource" }

func (k datasourceObjects) Card(ctx context.Context, p auth.Principal, ref objects.Ref, _ int) (objects.Card, error) {
	in, err := k.r.Readable(ctx, p, ref.ID)
	if err != nil {
		return objects.Card{}, err
	}
	title := in.Name
	if title == "" {
		title = in.UID
	}
	text := fmt.Sprintf("Datasource %s of type %s.", in.UID, in.Datasource.Type())
	if in.Audience == AudienceAdmins {
		text += " Only Admins can query it."
	}
	return objects.Card{Ref: objects.Ref{Kind: "datasource", ID: in.UID}, Title: title, Text: text, AdminsOnly: in.Audience == AudienceAdmins}, nil
}

func (k datasourceObjects) State(ctx context.Context, p auth.Principal, ref objects.Ref) (lifecycle.View, error) {
	if _, err := k.r.Readable(ctx, p, ref.ID); err != nil {
		return lifecycle.View{}, err
	}
	return lifecycle.ViewOf[string, string]("configured", nil), nil
}
