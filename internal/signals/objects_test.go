package signals

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/datasource"
	"github.com/slashobserve/slashobserve/internal/objects"
)

type audiences []datasource.Instance

func (a audiences) Visible(ctx context.Context) []datasource.Instance {
	access, _ := datasource.AccessFrom(ctx)
	return slices.DeleteFunc(slices.Clone(a), func(in datasource.Instance) bool { return !access.Reads(in.Audience) })
}

func TestAServiceIsDescribedWhenItsNameIsSoundAndItsDatasourceReadable(t *testing.T) {
	t.Parallel()
	svc := New(Deps{Datasources: audiences{{UID: "prom"}, {UID: "audit", Audience: datasource.AudienceAdmins}}})
	r := objects.New(svc.Objects()...)
	vic := auth.Principal{Kind: auth.KindUser, ID: "vic", Role: auth.RoleViewer}
	ada := auth.Principal{Kind: auth.KindUser, ID: "ada", Role: auth.RoleAdmin}

	card, err := r.Card(t.Context(), vic, objects.Ref{Kind: "service", ID: " cart ", Parent: "prom"}, 0)
	if err != nil || card.Ref != (objects.Ref{Kind: "service", ID: "cart", Parent: "prom"}) || card.Title != "cart" || card.Text != "Service cart, seen through datasource prom." || len(card.Links) != 1 {
		t.Errorf("card = %+v, %v", card, err)
	}
	if card, err := r.Card(t.Context(), vic, objects.Ref{Kind: "service", ID: "cart"}, 0); err != nil || card.Text != "Service cart." || len(card.Links) != 0 {
		t.Errorf("a service with no datasource = %+v, %v", card, err)
	}
	if view, err := r.State(t.Context(), vic, objects.Ref{Kind: "service", ID: "cart"}); err != nil || view.State != "observed" {
		t.Errorf("state = %+v, %v", view, err)
	}
	for name, ref := range map[string]objects.Ref{
		"hidden datasource":  {Kind: "service", ID: "cart", Parent: "audit"},
		"unknown datasource": {Kind: "service", ID: "cart", Parent: "nothing"},
		"empty name":         {Kind: "service", ID: "  "},
		"long name":          {Kind: "service", ID: strings.Repeat("x", 201)},
	} {
		if _, err := r.Card(t.Context(), vic, ref, 0); !errors.Is(err, objects.ErrNotFound) {
			t.Errorf("%s card = %v", name, err)
		}
		if _, err := r.State(t.Context(), vic, ref); !errors.Is(err, objects.ErrNotFound) {
			t.Errorf("%s state = %v", name, err)
		}
	}
	restricted := objects.Ref{Kind: "service", ID: "cart", Parent: "audit"}
	if card, err := r.Card(t.Context(), ada, restricted, 0); err != nil || card.Title != "cart" {
		t.Errorf("an admin reads a service of an admins-only datasource: %+v, %v", card, err)
	}
	leaveOut := objects.WithTitles(t.Context(), objects.Titles{Rule: objects.LeaveOutRestrictedTitles})
	if card, err := r.Card(leaveOut, ada, restricted, 0); err != nil || card.Title != "cart" {
		t.Errorf("a service name is never a restricted title: %+v, %v", card, err)
	}
	long := strings.Repeat("x", 200)
	if card, err := r.Card(t.Context(), vic, objects.Ref{Kind: "service", ID: long, Parent: "prom"}, objects.MinBudget); err != nil || card.Size() > objects.MinBudget {
		t.Errorf("a card within its budget = %d bytes, %v", card.Size(), err)
	}
}
