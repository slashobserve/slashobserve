package claims

import (
	"testing"

	"github.com/slashobserve/slashobserve/internal/revisions"
)

func TestTheBuiltInOfferRunsOnTheRunsModel(t *testing.T) {
	s := &Service{instanceID: "i", model: func(question bool) *ModelSettings {
		effort := "medium"
		if question {
			effort = "high"
		}
		return &ModelSettings{Provider: "anthropic", Model: "default-m", Effort: effort}
	}}
	if got := s.modelFor(s.BuiltIn(), revisions.Request{}); got.Model != "default-m" {
		t.Fatalf("a run with no model ran on %q, want the default", got.Model)
	}
	got := s.modelFor(s.BuiltIn(), revisions.Request{Model: "other-m", Intent: revisions.IntentAsk, Source: revisions.SourceInvestigate})
	if got.Model != "other-m" || got.Effort != "high" || got.Provider != "anthropic" {
		t.Fatalf("offer = %+v, want other-m with the question effort and the same provider", got)
	}
	if again := s.modelFor(s.BuiltIn(), revisions.Request{}); again.Model != "default-m" {
		t.Fatalf("a chosen model leaked into the next offer: %q", again.Model)
	}
	if got := s.modelFor(Claimer{Kind: revisions.AssignGrant, ID: "g"}, revisions.Request{Model: "other-m"}); got != nil {
		t.Fatalf("a connected agent's offer carried model settings: %+v", got)
	}
}
