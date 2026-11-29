package tools

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

const claimSchemasDir = "../../../spec/examples/agent/claims"

type claimContract struct {
	name   string
	schema string
	input  reflect.Type
}

var claimContracts = []claimContract{
	{nameClaimRun, schemaClaimRun, reflect.TypeFor[claimRunInput]()},
	{nameReportRun, schemaReportRun, reflect.TypeFor[reportRunInput]()},
	{nameFinishRun, schemaFinishRun, reflect.TypeFor[finishRunInput]()},
	{nameReleaseRun, schemaReleaseRun, reflect.TypeFor[runRefInput]()},
	{nameGetRunBrief, schemaGetRunBrief, reflect.TypeFor[getRunBriefInput]()},
	{nameClaimDraft, schemaClaimDraft, reflect.TypeFor[claimRunInput]()},
	{nameFinishDraft, schemaFinishDraft, reflect.TypeFor[finishDraftInput]()},
}

func TestClaimToolSchemasRefuseEveryFieldTheirDecoderRefuses(t *testing.T) {
	for _, c := range claimContracts {
		t.Run(c.name, func(t *testing.T) {
			var schema map[string]any
			if err := json.Unmarshal([]byte(c.schema), &schema); err != nil {
				t.Fatal(err)
			}
			checkAsStrictAsDecoder(t, c.name, schema, c.input)
		})
	}
}

func TestClaimToolSchemasMatchTheSharedFixtures(t *testing.T) {
	root, err := os.OpenRoot(claimSchemasDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	for _, c := range claimContracts {
		t.Run(c.name, func(t *testing.T) {
			var want bytes.Buffer
			if err := json.Indent(&want, []byte(c.schema), "", "  "); err != nil {
				t.Fatal(err)
			}
			want.WriteByte('\n')
			name := c.name + ".json"
			path := filepath.Join(claimSchemasDir, name)
			if *updateFixtures {
				if err := root.WriteFile(name, want.Bytes(), 0o600); err != nil {
					t.Fatal(err)
				}
				return
			}
			got, err := root.ReadFile(name)
			if err != nil {
				t.Fatalf("%v; run go test ./internal/agent/tools -run TestClaimToolSchemasMatchTheSharedFixtures -update", err)
			}
			if !bytes.Equal(got, want.Bytes()) {
				t.Fatalf("%s is stale; run go test ./internal/agent/tools -run TestClaimToolSchemasMatchTheSharedFixtures -update", path)
			}
		})
	}
}

var rawMessageType = reflect.TypeFor[json.RawMessage]()

func checkAsStrictAsDecoder(t *testing.T, path string, schema map[string]any, typ reflect.Type) {
	t.Helper()
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	switch {
	case typ == rawMessageType, typ.Kind() == reflect.Map, typ.Kind() == reflect.Interface:
	case typ.Kind() == reflect.Slice:
		items, ok := schema["items"].(map[string]any)
		if !ok {
			t.Errorf("%s: an array needs an items schema", path)
			return
		}
		checkAsStrictAsDecoder(t, path+"[]", items, typ.Elem())
	case typ.Kind() == reflect.Struct:
		if schema["additionalProperties"] != false {
			t.Errorf("%s: decodeInput refuses unknown fields here, so the schema needs additionalProperties false", path)
		}
		props, _ := schema["properties"].(map[string]any)
		fields := jsonFields(typ)
		for name, sub := range props {
			field, ok := fields[name]
			if !ok {
				t.Errorf("%s.%s: the schema offers a field the decoder refuses", path, name)
				continue
			}
			subSchema, _ := sub.(map[string]any)
			checkAsStrictAsDecoder(t, path+"."+name, subSchema, field)
		}
	}
}
