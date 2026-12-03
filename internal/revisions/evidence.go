package revisions

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/httpapi"
	"github.com/slashobserve/slashobserve/internal/logattrs"
)

// LinkEvidence names, on each successful query step, the first evidence panel that runs the same query on the same datasource; a step already linked keeps its link.
func LinkEvidence(steps []Step, evidence []EvidenceQuery) bool {
	changed := false
	for i := range steps {
		q := steps[i].Query
		if q == nil || q.EvidenceID != "" || steps[i].Status != "ok" {
			continue
		}
		for _, e := range evidence {
			if e.PanelID != "" && e.DatasourceUID == q.DatasourceUID && sameQueryText(e.Text, q.Text) {
				q.EvidenceID = e.PanelID
				changed = true
				break
			}
		}
	}
	return changed
}

func sameQueryText(a, b string) bool {
	a, b = queryKey(a), queryKey(b)
	return a != "" && a == b
}

func queryKey(text string) string {
	return strings.Join(strings.Fields(cleanStepText(text, MaxStepQueryRunes)), " ")
}

func cleanStepQuery(q *StepQuery) *StepQuery {
	if q == nil {
		return nil
	}
	out := *q
	out.DatasourceUID = cleanStepText(out.DatasourceUID, maxStepToolRunes)
	out.DatasourceName = cleanStepText(out.DatasourceName, maxStepToolRunes)
	out.Text = cleanStepText(out.Text, MaxStepQueryRunes)
	out.Rows, out.Series, out.Points = max(out.Rows, 0), max(out.Series, 0), max(out.Points, 0)
	out.EvidenceID = cleanStepText(out.EvidenceID, maxStepToolRunes)
	return &out
}

func (s *Steps) LinkEvidence(ctx context.Context, req Request, evidence []EvidenceQuery) {
	if len(evidence) == 0 {
		return
	}
	id, err := db.ParseUUID(req.ID)
	if err != nil {
		return
	}
	writeCtx, cancel := context.WithTimeout(ctx, stepWriteTimeout)
	defer cancel()
	epoch := httpapi.Int32(req.ClaimEpoch)
	err = s.db.InTx(writeCtx, func(q *dbsqlc.Queries) error {
		raw, err := q.GetAgentRequestStepsForUpdate(writeCtx, dbsqlc.GetAgentRequestStepsForUpdateParams{ID: id, ClaimEpoch: epoch})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var steps []Step
		if err := json.Unmarshal(raw, &steps); err != nil {
			return err
		}
		if !LinkEvidence(steps, evidence) {
			return nil
		}
		payload, err := json.Marshal(steps)
		if err != nil {
			return err
		}
		_, err = q.SetAgentRequestSteps(writeCtx, dbsqlc.SetAgentRequestStepsParams{ID: id, ClaimEpoch: epoch, Steps: payload})
		return err
	})
	if err != nil {
		s.logger.WarnContext(ctx, "link agent request steps to evidence", logattrs.Failure("agent_step_link_failed", err, slog.String("agent_request_id", req.ID))...)
	}
}
