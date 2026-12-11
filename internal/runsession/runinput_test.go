package runsession

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/api"
	"github.com/slashobserve/slashobserve/internal/activity"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/folders/foldertest"
	"github.com/slashobserve/slashobserve/internal/objects"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/transcript"
)

type plainCards struct{}

func (plainCards) Card(_ context.Context, _ auth.Principal, ref objects.Ref, _ int) (objects.Card, error) {
	return objects.Card{Ref: ref, Title: "Shop"}, nil
}

type failingLevels struct{}

func (failingLevels) Levels(context.Context, auth.Principal) (folders.Levels, error) {
	return folders.Levels{}, errors.New("folders are unreadable")
}

func withInput(levels transcript.Levels) func(*Config) {
	return func(c *Config) {
		access := folders.NewAccess(c.DB)
		if levels == nil {
			levels = access
		}
		c.Input = &transcript.Builder{Cards: plainCards{}, Log: activity.NewStore(c.DB, access), Access: levels}
	}
}

func inNewChat(prompt string) revisions.StartRequest {
	yes := true
	return revisions.StartRequest{Prompt: &prompt, NewChat: &yes}
}

func TestABriefCarriesTheRunsInputWhenTheRunAnswersInAChat(t *testing.T) {
	t.Parallel()
	w := newWorld(t, withInput(nil))
	ada := w.user("Ada")
	req := w.claimed(ada, inNewChat("Build a checkout dashboard"))
	got, err := w.svc.Brief(t.Context(), req, "")
	if err != nil || got.Brief == nil {
		t.Fatalf("brief = %+v, %v", got, err)
	}
	in := got.Brief.RunInput
	if in == nil || in.Run.ID != req.ID || in.Finish.Result != transcript.ResultAnswer || in.Layers.Cause.Message.Body != "Build a checkout dashboard" {
		t.Fatalf("run input = %+v", in)
	}

	if _, err := w.runs.SubmitSuggestion(t.Context(), w.dashboard(), 1, "p1", "Show it as a gauge", nil, ada); err != nil {
		t.Fatal(err)
	}
	alone := w.claim()
	if got, err := w.svc.Brief(t.Context(), alone, ""); err != nil || got.Brief == nil || got.Brief.RunInput != nil {
		t.Errorf("a suggestion = %+v, %v", got, err)
	}
	if strings.Contains(w.logs.String(), "run_input_unbuilt") {
		t.Errorf("logged %s", w.logs.String())
	}
	keepsTheContract(t, *in)
}

func keepsTheContract(t *testing.T, in transcript.RunInput) {
	t.Helper()
	doc, err := api.Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if err := doc.Components.Schemas["RunInputV1"].Value.VisitJSON(v); err != nil {
		t.Errorf("the run input breaks the contract: %v", err)
	}
}

func TestAnAdminWhoseRunIsSharedSeesNoAdminOnlyFolderInItsInput(t *testing.T) {
	t.Parallel()
	w := newWorld(t, withInput(nil))
	foldertest.AdminsOnly(t, w.d, "Payroll")
	ada := w.user("Ada")
	w.d.Exec(t, `UPDATE workspace_members SET role = 'admin' WHERE user_id = $1`, ada.ID)
	ada.Role = auth.RoleAdmin
	req := w.claimed(ada, revise(w.dashboard()))
	got, err := w.svc.Brief(t.Context(), req, "")
	if err != nil || got.Brief == nil || !got.Brief.Withheld || got.Brief.RunInput == nil {
		t.Fatalf("brief = %+v, %v", got, err)
	}
	in := *got.Brief.RunInput
	if scope := in.Layers.Definition.Scope; strings.Contains(scope, "Payroll") || !strings.Contains(scope, "General") {
		t.Errorf("scope %q", scope)
	}
	if in.Layers.Subject == nil || in.Layers.Subject.Title != "Shop" {
		t.Errorf("subject %+v", in.Layers.Subject)
	}
	keepsTheContract(t, in)
}

func TestABriefWhoseInputCannotBeBuiltCarriesTheRequestAlone(t *testing.T) {
	t.Parallel()
	w := newWorld(t, withInput(failingLevels{}))
	req := w.claimed(w.user("Ada"), inNewChat("Build a checkout dashboard"))
	got, err := w.svc.Brief(t.Context(), req, "")
	if err != nil || got.Brief == nil || got.Brief.RunInput != nil || !strings.Contains(got.Brief.Request.Prompt, "checkout") {
		t.Fatalf("brief = %+v, %v", got, err)
	}
	if !strings.Contains(w.logs.String(), "run_input_unbuilt") {
		t.Errorf("logged %s", w.logs.String())
	}
}
