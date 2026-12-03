package queryproxy

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/datasource"
)

func refA(frames []datasource.Frame) []QueryResult {
	return []QueryResult{{Ref: "A", Frames: frames}}
}

func TestMarshalFramesConvertsTimesToEpochMilliseconds(t *testing.T) {
	ts := time.Date(2026, 10, 18, 10, 0, 0, 123_000_000, time.UTC)
	frames := []datasource.Frame{{
		Name:   "up",
		Labels: map[string]string{"pod": "a"},
		Fields: []datasource.Field{
			{Name: "Time", Type: datasource.FieldTime, Values: []any{ts, ts.Add(time.Second)}},
			{Name: "Value", Type: datasource.FieldNumber, Values: []any{1.5, 2.0}},
		},
	}}
	body, err := MarshalFrames(refA(frames))
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"ref":"A","name":"up","labels":{"pod":"a"},"fields":[{"name":"Time","type":"time","values":[1792317600123,1792317601123]},{"name":"Value","type":"number","values":[1.5,2]}]}]`
	if string(body) != want {
		t.Fatalf("body = %s\nwant   %s", body, want)
	}
}

func TestMarshalFramesListsNaNAndInfAsEntitiesBesideNulls(t *testing.T) {
	frames := []datasource.Frame{{Fields: []datasource.Field{{
		Name: "Value", Type: datasource.FieldNumber,
		Values: []any{math.NaN(), math.Inf(1), math.Inf(-1), float32(math.NaN()), nil, 3.0, datasource.Number(math.Inf(1)), datasource.Number(math.NaN())},
	}}}}
	body, err := MarshalFrames(refA(frames))
	if err != nil {
		t.Fatal(err)
	}
	if want := `"values":[null,null,null,null,null,3,null,null],"entities":{"nan":[0,3,7],"inf":[1,6],"neg_inf":[2]}`; !strings.Contains(string(body), want) {
		t.Fatalf("body = %s, want it to contain %s", body, want)
	}
}

func TestMarshalFramesWritesNoEntitiesForFiniteValues(t *testing.T) {
	frames := []datasource.Frame{{Fields: []datasource.Field{{Name: "Value", Type: datasource.FieldNumber, Values: []any{1.0, nil}}}}}
	body, err := MarshalFrames(refA(frames))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "entities") {
		t.Fatalf("body = %s, want no entities", body)
	}
}

func TestMarshalFramesOmitsEmptyNameAndLabels(t *testing.T) {
	body, err := MarshalFrames(refA([]datasource.Frame{{Fields: []datasource.Field{{Name: "n", Type: datasource.FieldString, Values: []any{"x"}}}}}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), `"labels"`) || strings.Contains(string(body), `"name":""`) {
		t.Fatalf("empty name or labels were written: %s", body)
	}
}

func TestMarshalFramesEmptyResultIsAnEmptyArray(t *testing.T) {
	body, err := MarshalFrames(nil)
	if err != nil || string(body) != "[]" {
		t.Fatalf("body = %s, err = %v", body, err)
	}
}

func TestMarshalFramesKeepsOtherValuesAsProduced(t *testing.T) {
	frames := []datasource.Frame{{Fields: []datasource.Field{{Name: "o", Type: datasource.FieldOther, Values: []any{map[string]any{"a": 1}, "s", true}}}}}
	body, err := MarshalFrames(refA(frames))
	if err != nil {
		t.Fatal(err)
	}
	var decoded []wireFrame
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if got := len(decoded[0].Fields[0].Values); got != 3 {
		t.Fatalf("%d values, want 3", got)
	}
}

func TestMarshalFramesRejectsWronglyTypedTimeField(t *testing.T) {
	for name, values := range map[string][]any{
		"string": {"2026-10-18T10:00:00Z"},
		"number": {1.0},
		"int":    {int64(1)},
	} {
		frames := []datasource.Frame{{Fields: []datasource.Field{{Name: "Time", Type: datasource.FieldTime, Values: values}}}}
		if _, err := MarshalFrames(refA(frames)); err == nil {
			t.Errorf("%s value in a time field was accepted", name)
		}
	}
}

func TestMarshalFramesRejectsTimeValueInNonTimeField(t *testing.T) {
	frames := []datasource.Frame{{Fields: []datasource.Field{{Name: "Value", Type: datasource.FieldNumber, Values: []any{time.Now()}}}}}
	if _, err := MarshalFrames(refA(frames)); err == nil {
		t.Fatal("a time value in a number field was accepted")
	}
}

func TestMarshalFramesTagsEachFrameWithItsQueryRefInPanelOrder(t *testing.T) {
	frame := func(name string) datasource.Frame {
		return datasource.Frame{Name: name, Fields: []datasource.Field{{Name: "v", Type: datasource.FieldNumber, Values: []any{1.0}}}}
	}
	body, err := MarshalFrames([]QueryResult{
		{Ref: "A", Frames: []datasource.Frame{frame("a1"), frame("a2")}},
		{Ref: "errors", Frames: nil},
		{Ref: "D", Frames: []datasource.Frame{frame("d1")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var decoded []wireFrame
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range decoded {
		got = append(got, f.Ref+":"+f.Name)
	}
	if want := "A:a1 A:a2 D:d1"; strings.Join(got, " ") != want {
		t.Fatalf("frames = %v, want %s", got, want)
	}
}

func TestUnmarshalFramesRestoresNaNAndInfFromEntities(t *testing.T) {
	ts := time.UnixMilli(1_700_000_000_000).UTC()
	body, err := MarshalFrames(refA([]datasource.Frame{{
		Name:   "ratio",
		Labels: map[string]string{"job": "api"},
		Fields: []datasource.Field{
			{Name: "Time", Type: datasource.FieldTime, Values: []any{ts, ts, ts, ts, ts}},
			{Name: "Value", Type: datasource.FieldNumber, Values: []any{1.5, datasource.Number(math.NaN()), nil, datasource.Number(math.Inf(1)), datasource.Number(math.Inf(-1))}},
		},
	}}))
	if err != nil {
		t.Fatal(err)
	}
	frames, err := UnmarshalFrames(body)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 || frames[0].Name != "ratio" || frames[0].Labels["job"] != "api" || frames[0].Fields[0].Values[0] != float64(ts.UnixMilli()) {
		t.Fatalf("frames = %+v", frames)
	}
	got := frames[0].Fields[1].Values
	if got[0] != 1.5 || got[2] != nil {
		t.Fatalf("finite and null values = %v", got)
	}
	if n, ok := got[1].(datasource.NonFinite); !ok || !math.IsNaN(float64(n)) {
		t.Errorf("value 1 = %#v, want NaN", got[1])
	}
	if got[3] != datasource.NonFinite(math.Inf(1)) || got[4] != datasource.NonFinite(math.Inf(-1)) {
		t.Errorf("values 3 and 4 = %#v and %#v, want +Inf and -Inf", got[3], got[4])
	}
}

func TestUnmarshalFramesIgnoresEntitiesOutsideTheValues(t *testing.T) {
	frames, err := UnmarshalFrames([]byte(`[{"ref":"A","fields":[{"name":"Value","type":"number","values":[null],"entities":{"nan":[0,5],"inf":[-1]}}]}]`))
	if err != nil {
		t.Fatal(err)
	}
	if got := frames[0].Fields[0].Values; len(got) != 1 || got[0] == nil {
		t.Fatalf("values = %#v", got)
	}
}
