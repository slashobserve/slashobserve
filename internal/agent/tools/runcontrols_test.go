package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/lifecycle"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/threads"
)

const nextRunID = "99999999-2222-3333-4444-555555555555"

type fakeControls struct {
	err      error
	called   string
	gotID    pgtype.UUID
	gotNote  string
	gotExtra int
	gotRerun revisions.RerunParams
	next     pgtype.UUID
}

func (f *fakeControls) answer(name string, id pgtype.UUID) (dbsqlc.AgentRequest, error) {
	f.called, f.gotID = name, id
	if f.err != nil {
		return dbsqlc.AgentRequest{}, f.err
	}
	return dbsqlc.AgentRequest{ID: f.next}, nil
}

func (f *fakeControls) Conclude(_ context.Context, id pgtype.UUID, _ auth.Principal) (dbsqlc.AgentRequest, error) {
	return f.answer("conclude", id)
}

func (f *fakeControls) ContinueWith(_ context.Context, id pgtype.UUID, _ auth.Principal, note string, extra int) (dbsqlc.AgentRequest, error) {
	f.gotNote, f.gotExtra = note, extra
	return f.answer("continue", id)
}

func (f *fakeControls) Rerun(_ context.Context, id pgtype.UUID, _ auth.Principal, p revisions.RerunParams) (dbsqlc.AgentRequest, error) {
	f.gotRerun = p
	return f.answer("rerun", id)
}

func newControls(t *testing.T) *fakeControls {
	t.Helper()
	next, err := db.ParseUUID(nextRunID)
	if err != nil {
		t.Fatal(err)
	}
	return &fakeControls{next: next}
}

func callControl(t *testing.T, runs *fakeRuns, controls *fakeControls, tool, input string) Result {
	t.Helper()
	r := New(Deps{Runs: runs, RunControls: controls})
	by := auth.Principal{Kind: auth.KindUser, Name: "n", Role: auth.RoleViewer}
	res, err := r.Call(auth.WithPrincipal(t.Context(), by), tool, []byte(input))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func requireInvalid(t *testing.T, res Result, want string) {
	t.Helper()
	if code := errorCode(t, res); code != codeInvalidRequest {
		t.Fatalf("code %q, want %q", code, codeInvalidRequest)
	}
	if body := res.Content.(errorBody); !strings.Contains(body.Message, want) {
		t.Fatalf("message %q, want it to contain %q", body.Message, want)
	}
}

func TestRunControlsCheckTheirInputBeforeCallingTheService(t *testing.T) {
	cases := []struct{ name, tool, input, want string }{
		{"conclude without an id", nameConcludeRun, `{}`, "id must be a UUID"},
		{"continue with a blank note", nameContinueRun, `{"id":"` + runID + `","note":"   "}`, "note"},
		{"continue with extra calls", nameContinueRun, `{"id":"` + runID + `","extra_calls":5}`, "unknown field"},
		{"rerun that changes nothing", nameRerunRun, `{"id":"` + runID + `"}`, "send at least one of"},
		{"rerun with half a window", nameRerunRun, `{"id":"` + runID + `","from":"now-6h"}`, "from and to go together"},
		{"rerun with a number as_of", nameRerunRun, `{"id":"` + runID + `","as_of":5}`, "as_of must be a string or null"},
		{"rerun with a long zone", nameRerunRun, `{"id":"` + runID + `","time_zone":"` + strings.Repeat("a", 65) + `"}`, "time_zone"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runs, controls := &fakeRuns{raw: json.RawMessage(`{}`)}, newControls(t)
			requireInvalid(t, callControl(t, runs, controls, tc.tool, tc.input), tc.want)
			if controls.called != "" {
				t.Fatalf("the service was called: %q", controls.called)
			}
		})
	}
}

func TestConcludeRunAsksTheServiceAndReturnsTheRun(t *testing.T) {
	runs, controls := &fakeRuns{raw: json.RawMessage(`{"id":"` + runID + `","state":"running"}`)}, newControls(t)
	res := callControl(t, runs, controls, nameConcludeRun, `{"id":"`+runID+`"}`)
	if res.IsError || controls.called != "conclude" || controls.gotID.String() != runID {
		t.Fatalf("result %+v, called %q", res.Content, controls.called)
	}
	if runs.gotID.String() != nextRunID || runs.gotMax != runStepLimit {
		t.Fatalf("read back %s with %d steps", runs.gotID.String(), runs.gotMax)
	}
}

func TestContinueAndRerunRefuseAnInvestigation(t *testing.T) {
	for tool, input := range map[string]string{
		nameContinueRun: `{"id":"` + runID + `"}`,
		nameRerunRun:    `{"id":"` + runID + `","time_zone":"Asia/Kolkata"}`,
	} {
		runs, controls := &fakeRuns{raw: json.RawMessage(`{"id":"` + runID + `","investigation":true}`)}, newControls(t)
		res := callControl(t, runs, controls, tool, input)
		if code := errorCode(t, res); code != threads.RefusalPersonStarts || controls.called != "" {
			t.Fatalf("%s: code %q, service called %q", tool, code, controls.called)
		}
	}
}

func TestConcludeRunRefusesAStoppedInvestigationButAsksARunningOne(t *testing.T) {
	runs, controls := &fakeRuns{raw: json.RawMessage(`{"id":"` + runID + `","investigation":true,"state":"failed"}`)}, newControls(t)
	res := callControl(t, runs, controls, nameConcludeRun, `{"id":"`+runID+`"}`)
	if code := errorCode(t, res); code != threads.RefusalPersonStarts || controls.called != "" {
		t.Fatalf("code %q, service called %q", code, controls.called)
	}
	runs, controls = &fakeRuns{raw: json.RawMessage(`{"id":"` + runID + `","investigation":true,"state":"running"}`)}, newControls(t)
	if res := callControl(t, runs, controls, nameConcludeRun, `{"id":"`+runID+`"}`); res.IsError || controls.called != "conclude" {
		t.Fatalf("result %+v, called %q", res.Content, controls.called)
	}
}

func TestContinueRunPassesTheTrimmedNoteAndNoExtraCalls(t *testing.T) {
	runs, controls := &fakeRuns{raw: json.RawMessage(`{"id":"` + runID + `","investigation":false}`)}, newControls(t)
	res := callControl(t, runs, controls, nameContinueRun, `{"id":"`+runID+`","note":"  keep the latency row "}`)
	if res.IsError || controls.called != "continue" || controls.gotNote != "keep the latency row" || controls.gotExtra != 0 {
		t.Fatalf("result %+v, called %q, note %q, extra %d", res.Content, controls.called, controls.gotNote, controls.gotExtra)
	}
	if runs.gotID.String() != nextRunID {
		t.Fatalf("read back %s, want the new run", runs.gotID.String())
	}
}

func TestRerunRunPassesWhatChanges(t *testing.T) {
	cases := []struct {
		name, input string
		ok          func(revisions.RerunParams) bool
	}{
		{"a window", `"from":"now-6h","to":"now"`, func(p revisions.RerunParams) bool {
			return *p.From == "now-6h" && *p.To == "now" && p.AsOf == nil && !p.ClearAsOf
		}},
		{"the live clock", `"as_of":null`, func(p revisions.RerunParams) bool { return p.ClearAsOf && p.AsOf == nil }},
		{"a replay time", `"as_of":"2026-11-20T10:30:00Z"`, func(p revisions.RerunParams) bool { return p.AsOf != nil && !p.ClearAsOf }},
		{"a time zone", `"time_zone":"Asia/Kolkata"`, func(p revisions.RerunParams) bool { return *p.TimeZone == "Asia/Kolkata" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runs, controls := &fakeRuns{raw: json.RawMessage(`{"id":"` + runID + `"}`)}, newControls(t)
			res := callControl(t, runs, controls, nameRerunRun, `{"id":"`+runID+`",`+tc.input+`}`)
			if res.IsError || controls.called != "rerun" || !tc.ok(controls.gotRerun) {
				t.Fatalf("result %+v, called %q, params %+v", res.Content, controls.called, controls.gotRerun)
			}
		})
	}
}

func TestRunControlRefusalsKeepTheirCodeAndReason(t *testing.T) {
	runs, controls := &fakeRuns{raw: json.RawMessage(`{"id":"` + runID + `"}`)}, newControls(t)
	controls.err = &lifecycle.Refusal{Machine: "run", State: "succeeded", Action: "conclude", Allowed: []string{"retry"}, Code: revisions.CodeNotConcludable, Reason: "not_investigation"}
	res := callControl(t, runs, controls, nameConcludeRun, `{"id":"`+runID+`"}`)
	out, ok := res.Content.(invalidTransitionOut)
	if !ok || out.Code != revisions.CodeNotConcludable || out.Reason != "not_investigation" || !strings.Contains(out.Message, "not_investigation") {
		t.Fatalf("content %#v", res.Content)
	}
}

func TestRunControlsWithoutTheirServiceAreToolFailures(t *testing.T) {
	for tool, input := range map[string]string{
		nameConcludeRun:        `{"id":"` + runID + `"}`,
		nameContinueRun:        `{"id":"` + runID + `"}`,
		nameRerunRun:           `{"id":"` + runID + `","time_zone":"UTC"}`,
		nameSetChatScope:       `{"id":"` + runID + `"}`,
		namePreviewShareAnswer: `{"run_id":"` + runID + `"}`,
	} {
		r := New(Deps{})
		res, err := r.Call(auth.WithPrincipal(t.Context(), auth.Principal{Kind: auth.KindUser, Role: auth.RoleViewer}), tool, []byte(input))
		if err != nil {
			t.Fatal(err)
		}
		if code := errorCode(t, res); code != FailureToolFailed {
			t.Fatalf("%s: code %q", tool, code)
		}
	}
}

func TestSetChatScopeChecksTheScopeAndPassesIt(t *testing.T) {
	many := `"` + strings.TrimSuffix(strings.Repeat(`a","`, 21), `","`) + `"`
	for name, tc := range map[string]struct{ input, want string }{
		"half a window":      {`"to":"now"`, "from and to go together"},
		"an empty name":      {`"services":[""]`, "services must not hold an empty name"},
		"too many sources":   {`"datasource_uids":[` + many + `]`, "datasource_uids takes at most 20 names"},
		"a long replay time": {`"as_of":"` + strings.Repeat("1", 65) + `"`, "as_of"},
	} {
		t.Run(name, func(t *testing.T) {
			runs := &fakeRuns{raw: json.RawMessage(`{}`)}
			requireInvalid(t, callRunTool(t, runs, nameSetChatScope, `{"id":"`+runID+`",`+tc.input+`}`), tc.want)
			if runs.invoked {
				t.Fatal("the service was called")
			}
		})
	}
	runs := &fakeRuns{raw: json.RawMessage(`{"id":"` + runID + `","scope":null}`)}
	res := callRunTool(t, runs, nameSetChatScope, `{"id":"`+runID+`","from":"now-6h","to":"now","datasource_uids":["prom"],"services":["checkout"]}`)
	got := runs.scope
	if res.IsError || got == nil || *got.From != "now-6h" || (*got.DatasourceUIDs)[0] != "prom" || (*got.Services)[0] != "checkout" || got.AsOf != nil {
		t.Fatalf("result %+v, scope %+v", res.Content, got)
	}
	runs = &fakeRuns{raw: json.RawMessage(`{}`)}
	if res := callRunTool(t, runs, nameSetChatScope, `{"id":"`+runID+`"}`); res.IsError || runs.scope == nil || *runs.scope != (revisions.ScopeInput{}) {
		t.Fatalf("clearing: %+v, scope %+v", res.Content, runs.scope)
	}
}

func TestPreviewShareAnswerChecksTheTargetAndMapsRefusals(t *testing.T) {
	var gotTarget revisions.ShareTarget
	preview := func(err error) revisions.SharePreviewer {
		return func(_ context.Context, _ auth.Principal, _ pgtype.UUID, target revisions.ShareTarget) (json.RawMessage, error) {
			gotTarget = target
			return json.RawMessage(`{"run_id":"` + runID + `"}`), err
		}
	}
	by := auth.WithPrincipal(t.Context(), auth.Principal{Kind: auth.KindUser, Role: auth.RoleViewer})
	r := New(Deps{SharePreview: preview(nil)})
	res, err := r.Call(by, namePreviewShareAnswer, []byte(`{"run_id":"`+runID+`","observation_id":"`+nextRunID+`"}`))
	if err != nil || res.IsError || gotTarget.ObservationID.String() != nextRunID || gotTarget.ThreadID.Valid {
		t.Fatalf("err %v, result %+v, target %+v", err, res.Content, gotTarget)
	}
	res, err = r.Call(by, namePreviewShareAnswer, []byte(`{"run_id":"`+runID+`","observation_id":"`+nextRunID+`","thread_id":"`+nextRunID+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	if code := errorCode(t, res); code != codeWrongThread {
		t.Fatalf("both targets: code %q", code)
	}
	for want, refusal := range map[string]error{
		"already_shared": revisions.ErrAlreadyShared,
		codeNoAnswer:     revisions.ErrNoAnswerToShare,
		codeNotShareable: revisions.ErrNotShareable,
		codeWrongThread:  &revisions.ShareTargetError{Message: "not on that observation"},
		codeNotFound:     revisions.ErrRequestNotFound,
	} {
		r := New(Deps{SharePreview: preview(refusal)})
		res, err := r.Call(by, namePreviewShareAnswer, []byte(`{"run_id":"`+runID+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		if code := errorCode(t, res); code != want {
			t.Fatalf("%v: code %q, want %q", refusal, code, want)
		}
	}
}

func TestStartRunChecksItsScope(t *testing.T) {
	for name, tc := range map[string]struct{ input, want string }{
		"half a window":           {`"from":"now-6h"`, "from and to go together"},
		"a window on a revise":    {`"kind":"revise","dashboard_id":"` + runID + `","from":"now-6h","to":"now"`, "only for an ask about no dashboard"},
		"a window on a dashboard": {`"dashboard_id":"` + runID + `","from":"now-6h","to":"now"`, "only for an ask about no dashboard"},
		"an empty service":        {`"services":[""]`, "services must not hold an empty name"},
	} {
		t.Run(name, func(t *testing.T) {
			runs := &fakeRuns{raw: json.RawMessage(`{}`)}
			requireInvalid(t, callRunTool(t, runs, nameStartRun, `{"prompt":"x",`+tc.input+`}`), tc.want)
			if runs.invoked {
				t.Fatal("the service was called")
			}
		})
	}
	runs := &fakeRuns{raw: json.RawMessage(`{"id":"` + runID + `"}`)}
	res := callRunTool(t, runs, nameStartRun, `{"prompt":"what changed","from":"now-6h","to":"now","time_zone":"Asia/Kolkata","datasource_uids":["prom"],"services":["checkout"]}`)
	got := runs.started
	if res.IsError || got == nil || *got.From != "now-6h" || *got.To != "now" || *got.TimeZone != "Asia/Kolkata" || (*got.DatasourceUIDs)[0] != "prom" || (*got.Services)[0] != "checkout" {
		t.Fatalf("result %+v, start %+v", res.Content, got)
	}
}
