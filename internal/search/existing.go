package search

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/links"
	"github.com/slashobserve/slashobserve/internal/queryterms"
)

const (
	MaxExistingMatches = 5
	existingCandidates = 50
)

type ExistingRequest struct {
	AskInput
	Kinds []Kind
}

type Match struct {
	Kind      Kind
	ID        string
	Title     string
	URL       string
	Folder    ResultFolder
	Owner     string
	ChangedBy string
	ChangedAt time.Time
	Grade     Grade
	Score     float64
	Why       []Why
}

type Checked struct {
	Dashboards   int
	Observations int
	NotIndexed   int
}

type Existing struct {
	Verdict Grade
	Matches []Match
	Checked Checked
}

func existingKinds(kinds []Kind) []string {
	if len(kinds) == 0 {
		kinds = []Kind{KindDashboard, KindObservation}
	}
	names := make([]string, 0, len(kinds))
	for _, k := range kinds {
		if (k == KindDashboard || k == KindObservation) && !slices.Contains(names, string(k)) {
			names = append(names, string(k))
		}
	}
	return names
}

func (s *Service) Existing(ctx context.Context, by auth.Principal, r ExistingRequest) (Existing, error) {
	levels, err := s.access.Levels(ctx, by)
	if err != nil {
		return Existing{}, err
	}
	audience, err := folders.AudienceOf(by, levels)
	if err != nil {
		return Existing{}, err
	}
	checked, err := s.db.Queries().ExistingChecked(ctx, dbsqlc.ExistingCheckedParams{Folders: audience.Folders, Extractor: queryterms.Version})
	if err != nil {
		return Existing{}, fmt.Errorf("count what an existing check covers: %w", err)
	}
	out := Existing{Verdict: GradeNone, Matches: []Match{}, Checked: Checked{Dashboards: int(checked.Dashboards), Observations: int(checked.Observations), NotIndexed: int(checked.NotIndexed)}}
	ask := NewAsk(r.AskInput)
	kinds := existingKinds(r.Kinds)
	if ask.Empty() || len(kinds) == 0 {
		return out, nil
	}
	rows, err := s.db.Queries().ExistingCandidates(ctx, dbsqlc.ExistingCandidatesParams{
		Words:     ask.Words,
		Metrics:   ask.Metrics,
		Selectors: ask.Selectors,
		Services:  ask.Services,
		Kinds:     kinds,
		Folders:   audience.Folders,
		RowLimit:  existingCandidates,
	})
	if err != nil {
		return Existing{}, fmt.Errorf("find existing candidates: %w", err)
	}
	for _, row := range rows {
		verdict := ask.Grade(candidateOf(row))
		if verdict.Grade == GradeNone {
			continue
		}
		out.Matches = append(out.Matches, s.matchOf(row, verdict))
	}
	slices.SortFunc(out.Matches, compareMatches)
	if len(out.Matches) > MaxExistingMatches {
		out.Matches = out.Matches[:MaxExistingMatches]
	}
	if len(out.Matches) > 0 {
		out.Verdict = out.Matches[0].Grade
	}
	return out, nil
}

func candidateOf(row dbsqlc.ExistingCandidatesRow) Candidate {
	counts := make([]int, len(row.PrefixCounts))
	for i, n := range row.PrefixCounts {
		counts[i] = int(n)
	}
	return Candidate{
		Kind:             Kind(row.Kind),
		DataPanels:       int(row.DataPanels),
		TitleWords:       row.TitleWords,
		BodyWords:        row.BodyWords,
		MatchedMetrics:   row.MatchedMetrics,
		MatchedServices:  row.MatchedServices,
		MatchedSelectors: row.MatchedSelectors,
		MetricTotal:      int(row.MetricTotal),
		MetricPrefixes:   row.MetricPrefixes,
		PrefixCounts:     counts,
		Types:            row.DatasourceTypes,
		DatasourceUIDs:   row.DatasourceUids,
	}
}

func (s *Service) matchOf(row dbsqlc.ExistingCandidatesRow, v Verdict) Match {
	m := Match{
		Kind:      Kind(row.Kind),
		ID:        row.ID.String(),
		Title:     row.Title,
		Folder:    ResultFolder{ID: row.FolderID.String(), Title: row.FolderTitle},
		Owner:     row.Owner,
		ChangedBy: row.ChangedBy,
		ChangedAt: row.ChangedAt.Time.UTC(),
		Grade:     v.Grade,
		Score:     v.Score,
		Why:       v.Why,
	}
	if m.Kind == KindDashboard {
		m.URL = links.Dashboard(s.publicURL, m.ID, m.Title)
	} else {
		m.URL = links.Observation(s.publicURL, m.ID)
	}
	return m
}

func compareMatches(a, b Match) int {
	if c := cmp.Compare(rankOf(b.Grade), rankOf(a.Grade)); c != 0 {
		return c
	}
	if c := cmp.Compare(b.Score, a.Score); c != 0 {
		return c
	}
	if c := b.ChangedAt.Compare(a.ChangedAt); c != 0 {
		return c
	}
	return strings.Compare(a.ID, b.ID)
}

func rankOf(g Grade) int {
	if g == GradeSame {
		return 1
	}
	return 0
}
