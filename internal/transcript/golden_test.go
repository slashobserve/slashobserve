package transcript

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

var goldenDir = os.DirFS("../../spec/examples/run_input")

func goldens(t *testing.T) []string {
	t.Helper()
	files, err := fs.Glob(goldenDir, "*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("no goldens: %v", err)
	}
	return files
}

func canonical(t *testing.T, raw []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestEveryGoldenRoundTripsThroughRunInput(t *testing.T) {
	t.Parallel()
	for _, file := range goldens(t) {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			raw, err := fs.ReadFile(goldenDir, file)
			if err != nil {
				t.Fatal(err)
			}
			var in RunInput
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&in); err != nil {
				t.Fatal(err)
			}
			if in.Version != Version {
				t.Errorf("version = %q", in.Version)
			}
			again, err := json.Marshal(in)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(canonical(t, raw), canonical(t, again)) {
				t.Errorf("the golden changed on a round trip:\n%s", again)
			}
			if fitted, err := json.Marshal(Fit(in, DefaultTotal)); err != nil || !reflect.DeepEqual(canonical(t, raw), canonical(t, fitted)) {
				t.Errorf("the golden is not a fixed point of Fit: %v\n%s", err, fitted)
			}
		})
	}
}

func TestTheOverBudgetThreadMatchesItsGolden(t *testing.T) {
	t.Parallel()
	raw, err := fs.ReadFile(goldenDir, "thread-over-budget.json")
	if err != nil {
		t.Fatal(err)
	}
	var want RunInput
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	in := want
	in.LeftOut.Thread = 3
	first := Message{
		ID: "4e6a8c0e-2d3f-4a5b-97c9-0a2c4e6a8c2b", Author: "Dana Rao", Kind: "message",
		CreatedAt: time.Date(2026, 12, 1, 11, 50, 0, 0, time.UTC),
		Body:      strings.Repeat("x", 6100), Digest: "the first message, shortened to its digest",
	}
	in.Layers.Thread = []Message{first, want.Layers.Thread[1]}
	got, err := json.Marshal(Fit(in, DefaultTotal))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(canonical(t, raw), canonical(t, got)) {
		t.Errorf("Fit = %s", got)
	}
}
