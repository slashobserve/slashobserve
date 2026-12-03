package findings

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/pkg/spec"
)

func TestHypothesesFillRuledOutWhenTheAgentLeftItOut(t *testing.T) {
	s, err := StructuredInput{Hypotheses: []HypothesisInput{
		{Text: "a bad deploy", Status: HypothesisRuledOut, Evidence: []string{"evidence-2", "evidence-2"}},
		{Text: "the payment flag", Status: HypothesisConfirmed, Evidence: []string{"evidence-1"}, Detail: " errors start with the flag "},
	}}.Check()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(s.RuledOut, "|") != "a bad deploy" {
		t.Errorf("ruled out = %v, want the ruled-out hypothesis", s.RuledOut)
	}
	if len(s.Hypotheses) != 2 || len(s.Hypotheses[0].Evidence) != 1 || s.Hypotheses[1].Detail != "errors start with the flag" {
		t.Errorf("hypotheses = %+v", s.Hypotheses)
	}
	s, err = StructuredInput{RuledOut: []string{"cpu"}, Hypotheses: []HypothesisInput{{Text: "a bad deploy", Status: HypothesisRuledOut}}}.Check()
	if err != nil || strings.Join(s.RuledOut, "|") != "cpu" {
		t.Errorf("ruled out = %v, %v, want the agent's own list kept", s.RuledOut, err)
	}
}

func TestHypothesisRefusals(t *testing.T) {
	cases := []struct {
		name string
		in   []HypothesisInput
		want string
	}{
		{"open", []HypothesisInput{{Text: "x", Status: "open"}}, "hypotheses[0].status must be confirmed or ruled_out"},
		{"no text", []HypothesisInput{{Status: HypothesisConfirmed}}, "hypotheses[0].text is required"},
		{"a fact id", []HypothesisInput{{Text: "x", Status: HypothesisConfirmed, Evidence: []string{"f3"}}}, "hypotheses[0].evidence takes evidence ids"},
		{"too many", make([]HypothesisInput, MaxHypotheses+1), "hypotheses takes at most 6"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := (StructuredInput{Hypotheses: c.in}).Check(); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestEvidenceRefsCoverCausesAndHypotheses(t *testing.T) {
	in := SaveInput{Evidence: []spec.Panel{{ID: "evidence-1"}}}
	in.Structured.Causes = []Cause{{Evidence: CauseEvidence{Panels: []string{"evidence-2"}}}}
	if err := in.CheckEvidenceRefs(); err == nil || !strings.Contains(err.Error(), "causes[0].evidence.panels names evidence-2") {
		t.Errorf("err = %v", err)
	}
	in.Structured.Causes = nil
	in.Structured.Hypotheses = []Hypothesis{{Text: "x", Status: HypothesisConfirmed, Evidence: []string{"evidence-3"}}}
	if err := in.CheckEvidenceRefs(); err == nil || !strings.Contains(err.Error(), "hypotheses[0].evidence names evidence-3") {
		t.Errorf("err = %v", err)
	}
}

func TestStrengthCountsTheDistinctReadsBehindTheRootCause(t *testing.T) {
	knock := 0
	in := SaveInput{Evidence: []spec.Panel{
		{ID: "evidence-1", Queries: []spec.Query{{Query: "rate(errors[5m])"}, {Query: "rate(requests[5m])"}}},
		{ID: "evidence-2", Queries: []spec.Query{{Query: "rate(errors[5m])"}}},
	}}
	in.Structured.Causes = []Cause{
		{Stated: true, Evidence: CauseEvidence{Panels: []string{"evidence-1", "evidence-2"}, Facts: []string{"f1", "f2"}, Queries: []string{"rate(errors[5m])", "up"}, TraceIDs: []string{"4bf92f3577b34da6a3ce929d0e0e4736"}}},
		{Stated: true, KnockOnOf: &knock, Evidence: CauseEvidence{Facts: []string{"f1", "f2"}}},
	}
	if got := in.Structured.Strength(); got != nil {
		t.Fatalf("strength before reads are settled = %d, want none", *got)
	}
	in.SettleReads()
	if got := in.Structured.Strength(); got == nil || *got != 4 {
		t.Errorf("strength = %v, want 4: two queries, one more panel query and one trace", got)
	}
	if got := *in.Structured.Causes[1].Reads; got != 2 {
		t.Errorf("reads of a cause without queries = %d, want one per fact", got)
	}
	in.Structured.Causes[0].Stated = false
	if got := in.Structured.Strength(); got != nil {
		t.Errorf("strength with no stated independent cause = %d, want none", *got)
	}
}
