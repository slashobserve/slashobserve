package transcript

import (
	"context"
	"errors"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/objects"
)

const referenceCardBudget = 600

func References(ctx context.Context, cards Cards, p auth.Principal, named []Ref, subject *Card, reader objects.Reader) ([]Card, int, error) {
	seen := map[[2]string]bool{}
	if subject != nil {
		seen[[2]string{subject.Kind, subject.ID}] = true
	}
	out := []Card{}
	leftOut := 0
	for _, r := range named {
		key := [2]string{r.Kind, r.ID}
		if r.ID == "" || seen[key] {
			continue
		}
		seen[key] = true
		card, ok, err := readCard(ctx, cards, p, objects.Ref{Kind: r.Kind, ID: r.ID, Parent: r.ParentID}, reader, referenceCardBudget)
		switch {
		case errors.Is(err, objects.ErrUnknownKind):
			continue
		case err != nil:
			return nil, 0, err
		case !ok:
			leftOut++
			continue
		}
		out = append(out, card)
	}
	return out, leftOut, nil
}
