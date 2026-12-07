package datasource_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/datasource"
)

func TestAStatusNamesNoAddressOrCredentialField(t *testing.T) {
	t.Parallel()
	typ := reflect.TypeFor[datasource.Status]()
	for i := range typ.NumField() {
		name := strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
		for _, word := range []string{"url", "address", "user", "login", "password", "secret", "token", "key", "credential", "header", "tenant"} {
			if strings.Contains(name, word) {
				t.Errorf("the status field %q names %q, but the datasource list never returns an address or a credential", name, word)
			}
		}
	}
}
