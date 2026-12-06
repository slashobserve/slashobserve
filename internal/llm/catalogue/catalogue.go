package catalogue

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/slashobserve/slashobserve/internal/llm/pricing"
)

const (
	CodeModelNotAllowed  = "model_not_allowed"
	CodeEffortNotAllowed = "effort_not_allowed"
)

var (
	ErrModelNotAllowed  = errors.New("model is not one the agent may run on")
	ErrEffortNotAllowed = errors.New("effort is not one the model takes")
)

type Entry struct {
	ID            string   `json:"id"`
	Provider      string   `json:"provider"`
	Model         string   `json:"model"`
	Label         string   `json:"label"`
	Efforts       []string `json:"efforts"`
	DefaultEffort *string  `json:"default_effort"`
	Priced        bool     `json:"priced"`
}

type View struct {
	Models       []Entry `json:"models"`
	DefaultModel *string `json:"default_model"`
}

type Input struct {
	Provider       string
	Models         []string
	Efforts        []string
	Effort         string
	QuestionEffort string
	Prices         pricing.Table
}

type Choice struct {
	Model  string
	Effort string
}

type Catalogue struct {
	entries        []Entry
	effort         string
	questionEffort string
}

func New(in Input) Catalogue {
	c := Catalogue{effort: in.Effort, questionEffort: in.QuestionEffort}
	if in.Provider == "" {
		return c
	}
	models := in.Models
	if len(models) == 0 {
		models = []string{in.Provider}
	}
	for _, model := range models {
		price, found := in.Prices.Lookup(model)
		c.entries = append(c.entries, Entry{
			ID:            in.Provider + "/" + model,
			Provider:      in.Provider,
			Model:         model,
			Label:         model,
			Efforts:       slices.Clone(in.Efforts),
			DefaultEffort: textOrNil(in.Effort),
			Priced:        found && price.Complete(),
		})
	}
	return c
}

func textOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (c Catalogue) Empty() bool { return len(c.entries) == 0 }

func (c Catalogue) View() View {
	v := View{Models: make([]Entry, 0, len(c.entries))}
	for _, e := range c.entries {
		e.Efforts = slices.Clone(e.Efforts)
		v.Models = append(v.Models, e)
	}
	if len(c.entries) > 0 {
		id := c.entries[0].ID
		v.DefaultModel = &id
	}
	return v
}

func (c Catalogue) Models() []string {
	names := make([]string, 0, len(c.entries))
	for _, e := range c.entries {
		names = append(names, e.Model)
	}
	return names
}

func (c Catalogue) DefaultModel() string {
	if len(c.entries) == 0 {
		return ""
	}
	return c.entries[0].Model
}

func (c Catalogue) entry(requested string) (Entry, bool) {
	i := slices.IndexFunc(c.entries, func(e Entry) bool { return e.Model == requested || e.ID == requested })
	if i < 0 {
		return Entry{}, false
	}
	return c.entries[i], true
}

func (c Catalogue) Priced(model *string) bool {
	if c.Empty() {
		return true
	}
	chosen := c.entries[0]
	if model != nil {
		found, ok := c.entry(*model)
		if !ok {
			return false
		}
		chosen = found
	}
	return chosen.Priced
}

func (c Catalogue) Resolve(model, effort *string) (Choice, error) {
	if c.Empty() {
		return Choice{}, fmt.Errorf("%w; no model is configured", ErrModelNotAllowed)
	}
	chosen := c.entries[0]
	var choice Choice
	if model != nil {
		found, ok := c.entry(*model)
		if !ok {
			ids := make([]string, 0, len(c.entries))
			for _, e := range c.entries {
				ids = append(ids, e.ID)
			}
			return Choice{}, fmt.Errorf("%w; pick one of %s", ErrModelNotAllowed, strings.Join(ids, ", "))
		}
		chosen, choice.Model = found, found.Model
	}
	if effort != nil {
		level := strings.ToLower(strings.TrimSpace(*effort))
		if !slices.Contains(chosen.Efforts, level) {
			return Choice{}, fmt.Errorf("%w; %s takes %s", ErrEffortNotAllowed, chosen.ID, listOf(chosen.Efforts))
		}
		choice.Effort = level
	}
	return choice, nil
}

func listOf(efforts []string) string {
	if len(efforts) == 0 {
		return "no effort"
	}
	return strings.Join(efforts, ", ")
}

func (c Catalogue) RunModel(chosen string) string {
	if e, ok := c.entry(chosen); ok && e.Model == chosen {
		return chosen
	}
	return c.DefaultModel()
}

func (c Catalogue) Takes(model, effort string) bool {
	e, ok := c.entry(model)
	return ok && slices.Contains(e.Efforts, effort)
}

func (c Catalogue) RunEffort(model, chosen string, investigates bool) string {
	if c.Takes(model, chosen) {
		return chosen
	}
	if investigates {
		return c.questionEffort
	}
	return c.effort
}
