package api_test

import (
	"testing"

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
