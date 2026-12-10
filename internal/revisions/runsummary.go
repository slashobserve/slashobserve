package revisions

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
)

const (
	maxSummaryTools = 50
	reportRunTool   = "report_run"
	agentStepTool   = "agent"
)

type RunSummary struct {
	Calls        int
	AssignedKind AssigneeKind
	Tools        []RunTool
}

type RunTool struct {
	Name   string
	Source string
}

func (s *Service) RunSummary(ctx context.Context, id pgtype.UUID, by auth.Principal) (RunSummary, bool, error) {
	row, _, err := s.resolveObserve(ctx, id, by)
	switch {
	case errors.Is(err, ErrRequestNotFound):
		return RunSummary{}, false, nil
	case err != nil:
		return RunSummary{}, false, err
	}
	view := s.viewOf(ctx, row, by)
	if view == viewNone {
		return RunSummary{}, false, nil
	}
	steps, err := row.Steps(ctx, s.db.Queries())
	if err != nil {
		return RunSummary{}, false, err
	}
	summary := summaryOf(steps, view == viewFull)
	summary.AssignedKind = AssigneeKind(row.AssignedKind)
	if usage := s.decodeUsage(ctx, row.ID.String(), row.RunUsage); usage != nil {
		summary.Calls = usage.ToolCalls
	}
	return summary, true, nil
}

func summaryOf(steps []Step, withSources bool) RunSummary {
	out := RunSummary{Tools: []RunTool{}}
	seen := map[RunTool]bool{}
	for _, step := range steps {
		if step.Tool == "" || step.Tool == agentStepTool || step.Tool == reportRunTool {
			continue
		}
		tool := RunTool{Name: step.Tool}
		if withSources {
			tool.Source = step.Source
		}
		if seen[tool] || len(out.Tools) == maxSummaryTools {
			continue
		}
		seen[tool] = true
		out.Tools = append(out.Tools, tool)
	}
	return out
}
