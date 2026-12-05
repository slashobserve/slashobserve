package catalogue

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/llm/pricing"
)

var anthropicEfforts = []string{"low", "medium", "high", "xhigh", "max"}

func anthropic() Catalogue {
	return New(Input{
		Provider:       "anthropic",
		Models:         []string{"claude-sonnet-5-5", "claude-haiku-5-5", "claude-unpriced"},
		Efforts:        anthropicEfforts,
		Effort:         "medium",
		QuestionEffort: "high",
		Prices:         pricing.Default(),
	})
}

func text(s string) *string { return &s }

func TestTheViewListsEachModelWithItsProviderFormIdEffortsAndPrice(t *testing.T) {
	t.Parallel()
	view := anthropic().View()
	if view.DefaultModel == nil || *view.DefaultModel != "anthropic/claude-sonnet-5-5" || len(view.Models) != 3 {
		t.Fatalf("view = %+v", view)
	}
	first := view.Models[0]
	if first.ID != "anthropic/claude-sonnet-5-5" || first.Provider != "anthropic" || first.Model != "claude-sonnet-5-5" || first.Label != "claude-sonnet-5-5" || !first.Priced {
		t.Errorf("first = %+v", first)
	}
	if !slices.Equal(first.Efforts, anthropicEfforts) || first.DefaultEffort == nil || *first.DefaultEffort != "medium" {
		t.Errorf("efforts = %v default %v", first.Efforts, first.DefaultEffort)
	}
	if view.Models[2].Priced {
		t.Errorf("a model with no price is listed as priced: %+v", view.Models[2])
	}
	view.Models[0].Efforts[0] = "changed"
	if anthropic().View().Models[0].Efforts[0] != "low" {
		t.Error("the view shares its efforts with the catalogue")
	}
}

func TestTheViewsDefaultModelIsACopyNotTheCataloguesOwnEntry(t *testing.T) {
	t.Parallel()
	c := anthropic()
	*c.View().DefaultModel = "changed"
	if got := *c.View().DefaultModel; got != "anthropic/claude-sonnet-5-5" {
		t.Errorf("the view shares its default model with the catalogue: %q", got)
	}
	if c.entries[0].ID != "anthropic/claude-sonnet-5-5" {
		t.Errorf("the first entry became %q", c.entries[0].ID)
	}
}

func TestACatalogueWithNoProviderIsEmptyAndListsNothing(t *testing.T) {
	t.Parallel()
	c := New(Input{Models: []string{"x"}})
	view := c.View()
	if !c.Empty() || view.DefaultModel != nil || view.Models == nil || len(view.Models) != 0 || c.DefaultModel() != "" {
		t.Errorf("empty catalogue = %+v", view)
	}
	if _, err := c.Resolve(text("anything"), nil); !errors.Is(err, ErrModelNotAllowed) {
		t.Errorf("a model on an empty catalogue: %v", err)
	}
	if _, err := c.Resolve(nil, text("max")); !errors.Is(err, ErrModelNotAllowed) {
		t.Errorf("an effort on an empty catalogue: %v", err)
	}
}

func TestAProviderWithoutAModelListsItselfAsTheModel(t *testing.T) {
	t.Parallel()
	c := New(Input{Provider: "replay", Efforts: anthropicEfforts})
	if got := c.Models(); !slices.Equal(got, []string{"replay"}) || c.DefaultModel() != "replay" {
		t.Errorf("models = %v", got)
	}
	if entry := c.View().Models[0]; entry.ID != "replay/replay" || entry.DefaultEffort != nil {
		t.Errorf("entry = %+v", entry)
	}
}

func TestAModelIsPickedByItsNameOrItsProviderFormId(t *testing.T) {
	t.Parallel()
	for _, requested := range []string{"claude-haiku-5-5", "anthropic/claude-haiku-5-5"} {
		choice, err := anthropic().Resolve(text(requested), nil)
		if err != nil || choice != (Choice{Model: "claude-haiku-5-5"}) {
			t.Errorf("%s: %+v, %v", requested, choice, err)
		}
	}
}

func TestAModelNameThatHoldsASlashIsPickedWithOrWithoutTheProvider(t *testing.T) {
	t.Parallel()
	c := New(Input{Provider: "openai", Models: []string{"meta/llama-3", "other"}, Efforts: []string{"low"}})
	for _, requested := range []string{"meta/llama-3", "openai/meta/llama-3"} {
		if choice, err := c.Resolve(text(requested), nil); err != nil || choice.Model != "meta/llama-3" {
			t.Errorf("%s: %+v, %v", requested, choice, err)
		}
	}
}

func TestAModelOutsideTheCatalogueIsRefusedWithTheIdsToPickFrom(t *testing.T) {
	t.Parallel()
	for _, requested := range []string{"gpt-9", "openai/claude-haiku-5-5", "", "anthropic/"} {
		_, err := anthropic().Resolve(text(requested), nil)
		if !errors.Is(err, ErrModelNotAllowed) || !strings.Contains(err.Error(), "anthropic/claude-sonnet-5-5, anthropic/claude-haiku-5-5") {
			t.Errorf("%q: %v", requested, err)
		}
	}
}

func TestAnEffortTheModelDoesNotTakeIsRefusedNamingTheOnesItTakes(t *testing.T) {
	t.Parallel()
	_, err := anthropic().Resolve(nil, text("none"))
	if !errors.Is(err, ErrEffortNotAllowed) || !strings.Contains(err.Error(), "anthropic/claude-sonnet-5-5 takes low, medium, high, xhigh, max") {
		t.Errorf("err = %v", err)
	}
	if _, err := New(Input{Provider: "openai", Models: []string{"m"}}).Resolve(nil, text("low")); !errors.Is(err, ErrEffortNotAllowed) || !strings.Contains(err.Error(), "takes no effort") {
		t.Errorf("a model with no efforts: %v", err)
	}
	if _, err := anthropic().Resolve(nil, text("")); !errors.Is(err, ErrEffortNotAllowed) {
		t.Errorf("an empty effort: %v", err)
	}
}

func TestAnEffortIsCheckedAgainstTheModelChosenNotTheDefault(t *testing.T) {
	t.Parallel()
	c := New(Input{Provider: "openai", Models: []string{"default"}, Efforts: []string{"low", "high"}})
	choice, err := c.Resolve(text("openai/default"), text(" HIGH "))
	if err != nil || choice != (Choice{Model: "default", Effort: "high"}) {
		t.Errorf("choice = %+v, %v", choice, err)
	}
	if choice, err := c.Resolve(nil, nil); err != nil || choice != (Choice{}) {
		t.Errorf("nothing chosen = %+v, %v", choice, err)
	}
}

func TestARunTakesTheDefaultsWhenNothingWasChosenOrWhatWasChosenIsGone(t *testing.T) {
	t.Parallel()
	c := anthropic()
	cases := []struct {
		name         string
		model        string
		chosen       string
		investigates bool
		wantModel    string
		wantEffort   string
	}{
		{"nothing chosen", "", "", false, "claude-sonnet-5-5", "medium"},
		{"question default", "", "", true, "claude-sonnet-5-5", "high"},
		{"chosen", "claude-haiku-5-5", "max", true, "claude-haiku-5-5", "max"},
		{"model no longer listed", "retired", "max", false, "claude-sonnet-5-5", "max"},
		{"effort no longer taken", "claude-haiku-5-5", "none", false, "claude-haiku-5-5", "medium"},
	}
	for _, tc := range cases {
		model := c.RunModel(tc.model)
		if model != tc.wantModel {
			t.Errorf("%s: model %q, want %q", tc.name, model, tc.wantModel)
		}
		if got := c.RunEffort(model, tc.chosen, tc.investigates); got != tc.wantEffort {
			t.Errorf("%s: effort %q, want %q", tc.name, got, tc.wantEffort)
		}
	}
}

func TestAModelTakesOnlyTheEffortsOfItsEntry(t *testing.T) {
	t.Parallel()
	c := anthropic()
	if !c.Takes("claude-haiku-5-5", "max") || c.Takes("claude-haiku-5-5", "none") || c.Takes("gone", "max") || c.Takes("claude-haiku-5-5", "") {
		t.Error("Takes disagrees with the entry")
	}
}

func TestAProviderWithNoEffortDefaultLeavesTheRunsEffortEmpty(t *testing.T) {
	t.Parallel()
	c := New(Input{Provider: "openai", Models: []string{"m"}, Efforts: []string{"low"}})
	if got := c.RunEffort("m", "", true); got != "" {
		t.Errorf("effort = %q", got)
	}
}

func TestAModelIsPricedWhenItsEntryHasAFullPriceAndTheDefaultIsUsedWhenNoneIsGiven(t *testing.T) {
	t.Parallel()
	c := anthropic()
	for name, tc := range map[string]struct {
		model *string
		want  bool
	}{
		"the default":        {nil, true},
		"a priced model":     {text("claude-haiku-5-5"), true},
		"its provider form":  {text("anthropic/claude-haiku-5-5"), true},
		"an unpriced model":  {text("claude-unpriced"), false},
		"a model not listed": {text("other"), false},
	} {
		if got := c.Priced(tc.model); got != tc.want {
			t.Errorf("%s: priced = %v, want %v", name, got, tc.want)
		}
	}
	unpricedDefault := New(Input{Provider: "openai", Models: []string{"local"}, Efforts: []string{"low"}, Prices: pricing.Default()})
	if unpricedDefault.Priced(nil) {
		t.Error("an unpriced default model reads as priced")
	}
	if !New(Input{}).Priced(nil) {
		t.Error("a server with no model has nothing to price")
	}
}
