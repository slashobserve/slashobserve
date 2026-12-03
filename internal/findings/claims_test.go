package findings

import (
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/pkg/spec"
)

func TestAClaimKeepsItsFiguresAndEvidence(t *testing.T) {
	claims, err := CheckClaims([]ClaimInput{
		{Text: " Checkout 5xx rose from 11/min to 37/min at 20:41. ", Evidence: []string{"evidence-1", "evidence-1", " evidence-2"}, Figures: []FigureInput{
			{Text: "11/min", Unit: "/min", Quantity: "checkout 5xx per minute"},
			{Text: "37/min", Value: new(37.0), Unit: "/min"},
		}},
		{Text: "Frontend errors repeat the checkout failures."},
	})
	if err != nil {
		t.Fatal(err)
	}
	first := claims[0]
	if first.Text != "Checkout 5xx rose from 11/min to 37/min at 20:41." || len(first.Evidence) != 2 || first.Evidence[1] != "evidence-2" || first.Inferred() {
		t.Errorf("first claim = %+v", first)
	}
	if first.Figures[0].Value != 11 || first.Figures[0].Quantity != "checkout 5xx per minute" || first.Figures[1].Value != 37 {
		t.Errorf("figures = %+v", first.Figures)
	}
	if !claims[1].Inferred() {
		t.Errorf("a claim citing no evidence is Inferred: %+v", claims[1])
	}
}

func TestAFigureParsesItsValueFromTheText(t *testing.T) {
	for text, want := range map[string]float64{"1,243 errors": 1243, "2.41 s": 2.41, "-3%": -3, "1e3 rows": 1000} {
		got, ok := figureValue(nil, text)
		if !ok || got != want {
			t.Errorf("%q = %v %v, want %v", text, got, ok, want)
		}
	}
	if _, ok := figureValue(nil, "none"); ok {
		t.Error("a figure with no number needs a value")
	}
}

func TestClaimsRefuseWhatAReaderCannotShow(t *testing.T) {
	long := strings.Repeat("a", MaxClaimRunes+1)
	for name, c := range map[string]struct {
		in   []ClaimInput
		want string
	}{
		"empty text":          {[]ClaimInput{{Text: "  "}}, "claims[0].text"},
		"a line break":        {[]ClaimInput{{Text: "one\ntwo"}}, "claims[0].text"},
		"too long":            {[]ClaimInput{{Text: long}}, "claims[0].text"},
		"a figure not in it":  {[]ClaimInput{{Text: "37/min now", Figures: []FigureInput{{Text: "38/min"}}}}, "is not in the claim's text"},
		"a figure no number":  {[]ClaimInput{{Text: "many errors", Figures: []FigureInput{{Text: "many"}}}}, "claims[0].figures[0].value is required"},
		"an evidence name":    {[]ClaimInput{{Text: "x", Evidence: []string{"E1"}}}, "evidence ids such as evidence-1"},
		"too many claims":     {make([]ClaimInput, MaxClaims+1), "at most 8 claims"},
		"too many references": {[]ClaimInput{{Text: "x", Evidence: make([]string, MaxEvidence+1)}}, "evidence ids"},
	} {
		if _, err := CheckClaims(c.in); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", name, err, c.want)
		}
	}
}

func TestAClaimCitesOnlyTheFindingsOwnPanels(t *testing.T) {
	in := SaveInput{Claims: []Claim{{Text: "x", Evidence: []string{"evidence-2"}}}, Evidence: make([]spec.Panel, 1)}
	if err := in.CheckEvidenceRefs(); err == nil || !strings.Contains(err.Error(), "claims[0].evidence names evidence-2") {
		t.Errorf("err = %v", err)
	}
	in.Evidence = make([]spec.Panel, 2)
	if err := in.CheckEvidenceRefs(); err != nil {
		t.Errorf("err = %v", err)
	}
}
