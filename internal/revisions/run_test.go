package revisions

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
)

func filled(t *testing.T, row *dbsqlc.AgentRequest) {
	t.Helper()
	stamp := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	value := reflect.ValueOf(row).Elem()
	for i := range value.NumField() {
		field, name := value.Field(i), value.Type().Field(i).Name
		switch field.Type() {
		case reflect.TypeFor[pgtype.UUID]():
			field.Set(reflect.ValueOf(pgtype.UUID{Bytes: [16]byte{byte(i + 1), 7}, Valid: true}))
		case reflect.TypeFor[pgtype.Text]():
			field.Set(reflect.ValueOf(pgtype.Text{String: "text-" + name, Valid: true}))
		case reflect.TypeFor[pgtype.Int4]():
			field.Set(reflect.ValueOf(pgtype.Int4{Int32: int32(i + 1), Valid: true}))
		case reflect.TypeFor[pgtype.Timestamptz]():
			field.Set(reflect.ValueOf(pgtype.Timestamptz{Time: stamp.Add(time.Duration(i) * time.Minute), Valid: true}))
		case reflect.TypeFor[string]():
			field.SetString("string-" + name)
		case reflect.TypeFor[int32]():
			field.SetInt(int64(i + 1))
		case reflect.TypeFor[bool]():
			field.SetBool(true)
		case reflect.TypeFor[[]byte]():
			field.SetBytes([]byte(`{"field":"` + name + `"}`))
		default:
			t.Fatalf("column %s has the type %s, which this test cannot fill", name, field.Type())
		}
	}
	row.Steps = []byte(`[{"tool":"read","status":"ok"}]`)
}

func TestARunKeepsEveryColumnOfItsRow(t *testing.T) {
	t.Parallel()
	var row dbsqlc.AgentRequest
	filled(t, &row)
	run := RunOf(row)

	rowValue, runValue, inputValue := reflect.ValueOf(row), reflect.ValueOf(run), reflect.ValueOf(run.Input)
	for i := range rowValue.NumField() {
		name := rowValue.Type().Field(i).Name
		if name == "Steps" {
			continue
		}
		got := runValue.FieldByName(name)
		if !got.IsValid() {
			got = inputValue.FieldByName(name)
		}
		if !got.IsValid() {
			t.Errorf("the column %s has no field on Run or Input", name)
			continue
		}
		if !reflect.DeepEqual(got.Interface(), rowValue.Field(i).Interface()) {
			t.Errorf("%s = %v, want %v", name, got.Interface(), rowValue.Field(i).Interface())
		}
	}

	events, err := run.Events()
	if err != nil || len(events) != 1 || events[0].Tool != "read" || events[0].Status != "ok" {
		t.Errorf("events = %+v, %v", events, err)
	}
}

func TestRunsOfKeepsTheOrderOfTheRows(t *testing.T) {
	t.Parallel()
	rows := []dbsqlc.AgentRequest{{Title: pgtype.Text{String: "a", Valid: true}}, {Title: pgtype.Text{String: "b", Valid: true}}}
	runs := RunsOf(rows)
	if len(runs) != 2 || runs[0].Title.String != "a" || runs[1].Title.String != "b" {
		t.Errorf("runs = %+v", runs)
	}
	if got, err := RunsResult(nil, errors.New("read")); len(got) != 0 || err == nil {
		t.Errorf("a failed read = %v, %v", got, err)
	}
}

const backfilledInput = `{
	"scope": {"agent": {"id": "5b0b7a8e-0a62-4b2d-9d2e-6f2b8d5b9a11", "trigger_id": "3f1c5a42-3e7a-4a52-8d5e-0d8f3f0b3c10"}, "names": ["web"]},
	"context": [{"kind": "dashboard", "id": "7c2d3f6e-9b0a-4f43-bb6c-1a5d2e8f9a01", "name": "Checkout"}],
	"window": {"from": "2026-12-01T10:00:00+00:00", "to": "2026-12-01T11:30:00.123456+00:00"},
	"time_zone": "Asia/Kolkata",
	"as_of": "2026-12-01T10:30:00.5+00:00",
	"panel_id": "latency",
	"anchor": {"annotation_id": "0b8c1d2e-3f40-4a51-8b62-73849a5b6c70"},
	"block_id": "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d",
	"base_version": 4,
	"subject_observation_id": "11111111-2222-4333-8444-555555555555",
	"ask_dashboard_id": "66666666-7777-4888-8999-aaaaaaaaaaaa",
	"continue_note": "look at the cache",
	"extra_calls": 3,
	"build_new": true,
	"origin": "mcp",
	"origin_client": "claude-code",
	"prompt": "why is checkout slow"
}`

func decodeInput(t *testing.T, raw string) Input {
	t.Helper()
	var in Input
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
	return in
}

func TestTheInputReadsEveryKeyTheBackfillsWrote(t *testing.T) {
	t.Parallel()
	in := decodeInput(t, backfilledInput)
	stamp := func(s string) time.Time {
		parsed, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	switch {
	case in.Prompt != "why is checkout slow", in.Origin.String != "mcp", in.OriginClient.String != "claude-code",
		in.TimeZone.String != "Asia/Kolkata", in.PanelID.String != "latency", in.ContinueNote.String != "look at the cache",
		in.BaseVersion != (pgtype.Int4{Int32: 4, Valid: true}), in.ExtraCalls != 3, !in.BuildNew:
		t.Errorf("scalars = %+v", in)
	case !in.ContextFrom.Time.Equal(stamp("2026-12-01T10:00:00Z")) || !in.ContextTo.Time.Equal(stamp("2026-12-01T11:30:00.123456Z")) || !in.AsOf.Time.Equal(stamp("2026-12-01T10:30:00.5Z")):
		t.Errorf("times = %v %v %v", in.ContextFrom, in.ContextTo, in.AsOf)
	case in.BlockID.String() != "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d" || in.SubjectObservationID.String() != "11111111-2222-4333-8444-555555555555" || in.AskDashboardID.String() != "66666666-7777-4888-8999-aaaaaaaaaaaa":
		t.Errorf("ids = %v %v %v", in.BlockID, in.SubjectObservationID, in.AskDashboardID)
	case !bytes.Contains(in.Scope, []byte("trigger_id")) || !bytes.Contains(in.Context, []byte("Checkout")) || !bytes.Contains(in.Anchor, []byte("annotation_id")):
		t.Errorf("raw parts = %s %s %s", in.Scope, in.Context, in.Anchor)
	}
	if err := in.Validate(); err != nil {
		t.Errorf("the backfilled shape is refused: %v", err)
	}

	encoded, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	again := decodeInput(t, string(encoded))
	reencoded, err := json.Marshal(again)
	if err != nil || !bytes.Equal(encoded, reencoded) {
		t.Errorf("round trip changed the input:\n%s\n%s", encoded, reencoded)
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &keys); err != nil || len(keys) != 17 {
		t.Errorf("an input with every key writes %d keys, %v", len(keys), err)
	}
}

func TestTwoIdKeysWithOneValueAreBothKept(t *testing.T) {
	t.Parallel()
	const id = "9a8b7c6d-5e4f-4a3b-8c2d-1e0f9a8b7c6d"
	in := decodeInput(t, `{"block_id": "`+id+`", "subject_observation_id": "`+id+`", "ask_dashboard_id": "`+id+`"}`)
	if in.BlockID.String() != id || in.SubjectObservationID.String() != id || in.AskDashboardID.String() != id {
		t.Errorf("ids = %v %v %v", in.BlockID, in.SubjectObservationID, in.AskDashboardID)
	}
}

func TestAnInputWritesOnlyTheKeysItHas(t *testing.T) {
	t.Parallel()
	encoded, err := json.Marshal(Input{})
	if err != nil || string(encoded) != "{}" {
		t.Errorf("an empty input = %s, %v", encoded, err)
	}
	in := decodeInput(t, `{"window": {"from": "2026-12-01T10:00:00+00:00", "to": null}, "extra_calls": 0, "build_new": false}`)
	if !in.ContextFrom.Valid || in.ContextTo.Valid || in.ExtraCalls != 0 || in.BuildNew {
		t.Errorf("an open window = %+v", in)
	}
	encoded, err = json.Marshal(in)
	if err != nil || string(encoded) != `{"window":{"from":"2026-12-01T10:00:00Z","to":null}}` {
		t.Errorf("an open window writes %s, %v", encoded, err)
	}
	if got := decodeInput(t, `{"scope": null, "context": null}`); got.Scope != nil || got.Context != nil {
		t.Errorf("null parts = %s %s", got.Scope, got.Context)
	}
}

func TestTheInputRefusesWhatItDoesNotKnow(t *testing.T) {
	t.Parallel()
	for name, raw := range map[string]string{
		"an unknown key":          `{"colour": "red"}`,
		"a key of the wrong type": `{"extra_calls": "many"}`,
		"a bad id":                `{"block_id": "not-a-uuid"}`,
		"trailing data":           `{} {}`,
		"an array":                `[]`,
	} {
		var in Input
		if err := json.Unmarshal([]byte(raw), &in); err == nil {
			t.Errorf("%s was read as %+v", name, in)
		}
	}
	var in Input
	if err := json.Unmarshal([]byte(`{"colour": 1}`), &in); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("an unknown key answers %v", err)
	}
}

func TestTheInputRefusesWhatIsTooLargeOrMalformed(t *testing.T) {
	t.Parallel()
	refs := strings.TrimSuffix(strings.Repeat(`{"kind":"dashboard"},`, MaxContextRefs+1), ",")
	for name, in := range map[string]Input{
		"a prompt over the limit":       {Prompt: strings.Repeat("a", MaxPromptRunes+1)},
		"a note over the limit":         {ContinueNote: pgtype.Text{String: strings.Repeat("a", MaxPromptRunes+1), Valid: true}},
		"a prompt that is not text":     {Prompt: "a\xffb"},
		"a panel id over the limit":     {PanelID: pgtype.Text{String: strings.Repeat("p", MaxPanelIDRunes+1), Valid: true}},
		"a time zone over the limit":    {TimeZone: pgtype.Text{String: strings.Repeat("z", maxTimeZoneBytes+1), Valid: true}},
		"too many extra calls":          {ExtraCalls: MaxExtraCalls + 1},
		"negative extra calls":          {ExtraCalls: -1},
		"too many context references":   {Context: []byte("[" + refs + "]")},
		"a context that is not a list":  {Context: []byte(`{}`)},
		"a scope that is not an object": {Scope: []byte(`[]`)},
		"an anchor that is not JSON":    {Anchor: []byte(`{`)},
		"a window that ends first": {
			ContextFrom: pgtype.Timestamptz{Time: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), Valid: true},
			ContextTo:   pgtype.Timestamptz{Time: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Valid: true},
		},
		"a value over the size cap": {Scope: []byte(`{"names":"` + strings.Repeat("n", MaxInputBytes) + `"}`)},
	} {
		if err := in.Validate(); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: Validate = %v", name, err)
		}
		if _, err := in.Encode(); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: Encode = %v", name, err)
		}
	}
	full := Input{Prompt: strings.Repeat("a", MaxPromptRunes), ExtraCalls: MaxExtraCalls, Context: []byte("[" + strings.TrimSuffix(strings.Repeat(`{"kind":"dashboard"},`, MaxContextRefs), ",") + "]")}
	if _, err := full.Encode(); err != nil {
		t.Errorf("an input at every limit is refused: %v", err)
	}
}

func recordedSteps(t *testing.T) []Step {
	t.Helper()
	at := time.Date(2026, 12, 1, 10, 0, 5, 123456000, time.UTC)
	return []Step{
		{
			At: at, Attempt: 1, Phase: "query", Tool: "query_metrics", Source: "mcp", Status: "ok", Message: "read the latency panel", Code: "refused",
			DurationMS: 42,
			Budget:     &StepBudget{From: 1, To: 2, Ceiling: 9, Hypotheses: []string{"cache", "db"}},
			Query:      &StepQuery{DatasourceUID: "prom", DatasourceName: "Prometheus", Text: "up", Rows: 3},
		},
		{At: at.Add(time.Second), Attempt: 1, Phase: "save", Tool: "", Status: "error", Message: "no observation"},
		{At: at.Add(2 * time.Second), Attempt: 2, Phase: "discover", Tool: "report_run", Status: "ok"},
	}
}

func storedSteps(t *testing.T, steps []Step) []byte {
	t.Helper()
	raw, err := json.Marshal(steps)
	if err != nil {
		t.Fatal(err)
	}
	var generic []map[string]any
	if err := json.Unmarshal(raw, &generic); err != nil {
		t.Fatal(err)
	}
	stored, err := json.Marshal(generic)
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func TestTheEventsOfARunLiftTheToolStatusAndTimeOutOfTheData(t *testing.T) {
	t.Parallel()
	steps := recordedSteps(t)
	run := Run{steps: storedSteps(t, steps)}
	events, err := run.Events()
	if err != nil || len(events) != len(steps) {
		t.Fatalf("events = %+v, %v", events, err)
	}
	for i, event := range events {
		if event.Kind != "step" || event.Tool != steps[i].Tool || event.Status != steps[i].Status || !event.At.Equal(steps[i].At) {
			t.Errorf("event %d = %+v", i, event)
		}
		var data map[string]json.RawMessage
		if err := json.Unmarshal(event.Data, &data); err != nil {
			t.Fatal(err)
		}
		for _, lifted := range []string{"tool", "status", "at"} {
			if _, ok := data[lifted]; ok {
				t.Errorf("event %d keeps %s in its data", i, lifted)
			}
		}
		if _, ok := data["phase"]; !ok {
			t.Errorf("event %d lost its phase: %s", i, event.Data)
		}
	}
}

func TestTheStepsOfARunAreTheStepsTheAPIReturnsToday(t *testing.T) {
	t.Parallel()
	steps := recordedSteps(t)
	stored := storedSteps(t, steps)
	var today []Step
	if err := json.Unmarshal(stored, &today); err != nil {
		t.Fatal(err)
	}
	got, err := Run{steps: stored}.Steps()
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(today)
	if err != nil {
		t.Fatal(err)
	}
	gotJSON, err := json.Marshal(got)
	if err != nil || !bytes.Equal(gotJSON, wantJSON) {
		t.Errorf("steps differ:\n%s\n%s", gotJSON, wantJSON)
	}
	if !reflect.DeepEqual(got, today) {
		t.Errorf("steps = %+v, want %+v", got, today)
	}
}

func TestARunWithNoStepsHasNoEventsAndABadRecordIsAnError(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"", "[]", "null"} {
		events, err := Run{steps: []byte(raw)}.Events()
		if err != nil || len(events) != 0 {
			t.Errorf("steps %q = %+v, %v", raw, events, err)
		}
		steps, err := Run{steps: []byte(raw)}.Steps()
		if err != nil || steps == nil || len(steps) != 0 {
			t.Errorf("steps %q read as %#v, %v", raw, steps, err)
		}
	}
	for _, raw := range []string{"{", `{}`, `[{"tool": 4}]`, `[{"at": "yesterday"}]`, `[{"attempt": "one"}]`} {
		if _, err := (Run{steps: []byte(raw)}).Steps(); err == nil {
			t.Errorf("steps %s were read", raw)
		}
	}
}
