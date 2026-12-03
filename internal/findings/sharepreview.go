package findings

import (
	"github.com/slashobserve/slashobserve/internal/httpapi"
)

var NeverShared = []string{"chat", "steps", "ledger", "unverified", "usage"}

type ShareTargetJSON struct {
	Kind      string  `json:"kind"`
	ID        string  `json:"id"`
	ThreadID  *string `json:"thread_id"`
	NewThread bool    `json:"new_thread"`
	OnThePage bool    `json:"on_the_page"`
}

type SharedEvidenceJSON struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Datasources []string `json:"datasources"`
	From        string   `json:"from"`
	To          string   `json:"to"`
}

type SharedPartsJSON struct {
	Title              string                  `json:"title"`
	Lead               string                  `json:"lead"`
	Claims             []ClaimJSON             `json:"claims"`
	Evidence           []SharedEvidenceJSON    `json:"evidence"`
	Checked            []string                `json:"checked"`
	CheckedDatasources []CheckedDatasourceJSON `json:"checked_datasources"`
	NotChecked         []NotCheckedJSON        `json:"not_checked"`
}

type ShareRestrictedJSON struct {
	Code                 string   `json:"code"`
	RunRead              bool     `json:"run_read"`
	Datasources          []string `json:"datasources"`
	Evidence             []string `json:"evidence"`
	Refused              bool     `json:"refused"`
	ReadersWithoutAccess int      `json:"readers_without_access"`
}

type SharePreviewJSON struct {
	RunID      string               `json:"run_id"`
	FindingID  string               `json:"finding_id"`
	Question   string               `json:"question"`
	From       string               `json:"from"`
	To         string               `json:"to"`
	AsOf       *string              `json:"as_of"`
	Target     ShareTargetJSON      `json:"target"`
	Shared     SharedPartsJSON      `json:"shared"`
	NotShared  []string             `json:"not_shared"`
	Restricted *ShareRestrictedJSON `json:"restricted"`
}

type ShareRestriction struct {
	RunRead              bool
	Datasources          []string
	Evidence             []string
	Refused              bool
	ReadersWithoutAccess int
}

type SharePreview struct {
	RunID, Question string
	Target          ShareTargetJSON
	Datasources     map[string][]string
	Restricted      *ShareRestriction
}

func SharePreviewJSONOf(f Finding, p SharePreview) SharePreviewJSON {
	coverage := CoverageJSONOf(f.Coverage)
	out := SharePreviewJSON{
		RunID:     p.RunID,
		FindingID: f.ID,
		Question:  p.Question,
		From:      httpapi.FormatTime(f.From),
		To:        httpapi.FormatTime(f.To),
		AsOf:      httpapi.FormatOptionalTime(f.AsOf),
		Target:    p.Target,
		Shared: SharedPartsJSON{
			Title:              f.Title,
			Lead:               FirstLine(f.Markdown),
			Claims:             ClaimsJSON(f.Claims),
			Evidence:           []SharedEvidenceJSON{},
			Checked:            coverage.Checked,
			CheckedDatasources: coverage.CheckedDatasources,
			NotChecked:         coverage.NotChecked,
		},
		NotShared: append([]string{}, NeverShared...),
	}
	for _, panel := range f.Evidence {
		w := f.WindowOf(panel.ID)
		out.Shared.Evidence = append(out.Shared.Evidence, SharedEvidenceJSON{
			ID: panel.ID, Title: panel.Title, Datasources: append([]string{}, p.Datasources[panel.ID]...),
			From: httpapi.FormatTime(w.From), To: httpapi.FormatTime(w.To),
		})
	}
	if r := p.Restricted; r != nil {
		code := "restricted_answer"
		if len(r.Evidence) > 0 {
			code = "restricted_content"
		}
		out.Restricted = &ShareRestrictedJSON{
			Code: code, RunRead: r.RunRead, Datasources: append([]string{}, r.Datasources...), Evidence: append([]string{}, r.Evidence...),
			Refused: r.Refused, ReadersWithoutAccess: r.ReadersWithoutAccess,
		}
	}
	return out
}
