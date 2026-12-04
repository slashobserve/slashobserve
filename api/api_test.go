package api_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/slashobserve/slashobserve/api"
)

func TestTheEmbeddedContractLoadsAndValidatesWithEveryPathResolved(t *testing.T) {
	t.Parallel()
	doc, err := api.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if doc.Paths.Len() == 0 {
		t.Fatal("the contract has no paths")
	}
	for path, item := range doc.Paths.Map() {
		if len(item.Operations()) == 0 {
			t.Errorf("%s has no operations; its $ref did not resolve", path)
		}
	}
}

func TestLoadValidatesWithTheOptionsOnTheCallersContext(t *testing.T) {
	t.Parallel()
	refuse := openapi3.SetRegexCompiler(func(string) (openapi3.RegexMatcher, error) {
		return nil, errors.New("no regular expressions here")
	})
	_, err := api.Load(openapi3.WithValidationOptions(t.Context(), refuse))
	if err == nil || !strings.HasPrefix(err.Error(), "validate openapi.yaml: ") || !strings.Contains(err.Error(), "no regular expressions here") {
		t.Fatalf("Load err = %v", err)
	}
}
