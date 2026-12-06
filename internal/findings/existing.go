package findings

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/logattrs"
	"github.com/slashobserve/slashobserve/internal/search"
)

const MaxExisting = 5

type ExistingResolver interface {
	Resolve(ctx context.Context, by auth.Principal, refs []search.Ref) ([]search.Match, error)
}

type ExistingItem struct {
	Kind  search.Kind  `json:"kind"`
	ID    string       `json:"id"`
	Grade search.Grade `json:"grade"`
	Why   []search.Why `json:"why,omitempty"`

	Live *search.Match `json:"-"`
}

func (s *Service) ResolveExistingWith(r ExistingResolver) {
	s.existing = r
}

func encodeExisting(items []ExistingItem) ([]byte, error) {
	if len(items) == 0 {
		return nil, nil
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("encode existing matches: %w", err)
	}
	return raw, nil
}

func existingOf(raw []byte) []ExistingItem {
	var items []ExistingItem
	if len(raw) == 0 || json.Unmarshal(raw, &items) != nil {
		return nil
	}
	return items
}

func (s *Service) existingIfViewable(ctx context.Context, by auth.Principal, f Finding) Finding {
	if len(f.Existing) == 0 || s.existing == nil {
		f.Existing = nil
		return f
	}
	refs := make([]search.Ref, len(f.Existing))
	for i, item := range f.Existing {
		refs[i] = search.Ref{Kind: item.Kind, ID: item.ID}
	}
	live, err := s.existing.Resolve(ctx, by, refs)
	if err != nil {
		s.logger.WarnContext(ctx, "the answer's existing matches left out", logattrs.Failure("existing_resolve_failed", err, slog.String("finding_id", f.ID))...)
		f.Existing = nil
		return f
	}
	kept := make([]ExistingItem, 0, len(f.Existing))
	for _, item := range f.Existing {
		at := slices.IndexFunc(live, func(m search.Match) bool { return m.Kind == item.Kind && m.ID == item.ID })
		if at < 0 {
			continue
		}
		item.Live = &live[at]
		kept = append(kept, item)
	}
	f.Existing = kept
	return f
}

type ExistingFolderJSON struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type ExistingJSON struct {
	Kind      search.Kind        `json:"kind"`
	ID        string             `json:"id"`
	Title     string             `json:"title"`
	URL       string             `json:"url"`
	Folder    ExistingFolderJSON `json:"folder"`
	Owner     string             `json:"owner"`
	ChangedAt string             `json:"changed_at"`
	ChangedBy string             `json:"changed_by"`
	Grade     search.Grade       `json:"grade"`
	Why       []search.Why       `json:"why"`
}

func ExistingJSONOf(items []ExistingItem) []ExistingJSON {
	out := make([]ExistingJSON, 0, len(items))
	for _, item := range items {
		if item.Live == nil {
			continue
		}
		why := item.Why
		if why == nil {
			why = []search.Why{}
		}
		out = append(out, ExistingJSON{
			Kind: item.Kind, ID: item.ID, Title: item.Live.Title, URL: item.Live.URL,
			Folder: ExistingFolderJSON{ID: item.Live.Folder.ID, Title: item.Live.Folder.Title},
			Owner:  item.Live.Owner, ChangedAt: httpapi.FormatTime(item.Live.ChangedAt), ChangedBy: item.Live.ChangedBy,
			Grade: item.Grade, Why: why,
		})
	}
	return out
}
