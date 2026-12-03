package apitest_test

import (
	"testing"

	"github.com/slashobserve/slashobserve/api/apitest"
)

func TestTheDocumentIsLoadedOnceAndShared(t *testing.T) {
	t.Parallel()
	first := apitest.Load(t)
	second, err := apitest.Document(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("Document loaded the contract twice")
	}
}
