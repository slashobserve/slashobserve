package revisions_test

import (
	"errors"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/revisions"
)

func modelsService(t *testing.T) (*revisions.Service, *revisions.Service) {
	t.Helper()
	_, d := newService(t, succeedWith(2))
	picking := newTestService(d.DB, succeedWith(2), quietLogger(), revisions.WithModels([]string{"default-m", "other-m"}))
	defaultOnly := newTestService(d.DB, succeedWith(2), quietLogger(), revisions.WithModels([]string{"default-m"}))
	return picking, defaultOnly
}

func TestARunWithoutAModelRunsOnTheDefault(t *testing.T) {
	svc, _ := modelsService(t)
	for _, kind := range []string{revisions.KindAsk, revisions.KindInvestigate} {
		started, err := svc.Start(reading(t.Context()), user, revisions.StartRequest{Prompt: text("why did checkout errors rise"), Kind: text(kind)})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if started.Model.String != "default-m" {
			t.Fatalf("%s recorded model %+v, want the default", kind, started.Model)
		}
	}
	claimed, found := claimAs(t, svc, builtinClaimant)
	if !found || claimed.Request.Model != "default-m" {
		t.Fatalf("claimed %v with model %q, want the default", found, claimed.Request.Model)
	}
}

func TestARunPicksAListedModelAndTheClaimCarriesIt(t *testing.T) {
	svc, _ := modelsService(t)
	for _, kind := range []string{revisions.KindAsk, revisions.KindInvestigate} {
		started, err := svc.Start(reading(t.Context()), user, revisions.StartRequest{Prompt: text("why did checkout errors rise"), Kind: text(kind), Model: text("other-m")})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if started.Model.String != "other-m" {
			t.Fatalf("%s recorded model %+v, want other-m", kind, started.Model)
		}
	}
	claimed, found := claimAs(t, svc, builtinClaimant)
	if !found || claimed.Request.Model != "other-m" {
		t.Fatalf("claimed %v with model %q, want other-m", found, claimed.Request.Model)
	}
}

func TestAnUnlistedModelStartsNothing(t *testing.T) {
	svc, _ := modelsService(t)
	_, err := svc.Start(reading(t.Context()), user, revisions.StartRequest{Prompt: text("why did checkout errors rise"), Model: text("third-m")})
	if !errors.Is(err, revisions.ErrModelNotAllowed) {
		t.Fatalf("Start = %v, want %v", err, revisions.ErrModelNotAllowed)
	}
	if reply := revisions.StartReplyFor(err); reply.Status != 400 || reply.Code != revisions.CodeModelNotAllowed {
		t.Fatalf("reply = %+v, want 400 %s", reply, revisions.CodeModelNotAllowed)
	}
	if claimed, found := claimAs(t, svc, builtinClaimant); found {
		t.Fatalf("a refused start queued %s", claimed.Row.ID)
	}
}

func TestRetryAndRerunKeepTheRequestsModel(t *testing.T) {
	svc, _ := modelsService(t)
	started, err := svc.Start(reading(t.Context()), user, revisions.StartRequest{
		Prompt: text("why did checkout errors rise"), Kind: text(revisions.KindInvestigate), From: text("now-1h"), To: text("now"), Model: text("other-m"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Cancel(reading(t.Context()), started.ID, user); err != nil {
		t.Fatal(err)
	}
	retried, err := svc.Retry(reading(t.Context()), started.ID, user)
	if err != nil {
		t.Fatal(err)
	}
	assertModel(t, "the retry", retried, "other-m")
	if _, err := svc.Cancel(reading(t.Context()), retried.ID, user); err != nil {
		t.Fatal(err)
	}
	rerun, err := svc.Rerun(reading(t.Context()), retried.ID, user, revisions.RerunParams{From: text("now-6h"), To: text("now")})
	if err != nil {
		t.Fatal(err)
	}
	assertModel(t, "the re-run", rerun, "other-m")
}

func TestResumeKeepsTheRequestsModel(t *testing.T) {
	svc, _ := modelsService(t)
	started, err := svc.Start(reading(t.Context()), user, revisions.StartRequest{Prompt: text("why did checkout errors rise"), Kind: text(revisions.KindInvestigate), Model: text("other-m")})
	if err != nil {
		t.Fatal(err)
	}
	claimed, found := claimAs(t, svc, builtinClaimant)
	if !found || claimed.Row.ID != started.ID {
		t.Fatalf("claimed %v, want %s", found, started.ID)
	}
	if _, err := svc.End(reading(t.Context()), claimed.Row, revisions.Ending{Failure: revisions.FailureRateLimited, Message: "rate limited"}); err != nil {
		t.Fatal(err)
	}
	resumed, err := svc.Resume(reading(t.Context()), started.ID, user, "")
	if err != nil {
		t.Fatal(err)
	}
	assertModel(t, "the resume", resumed, "other-m")
}

func TestARetryOfAModelNoLongerListedRunsOnTheDefault(t *testing.T) {
	svc, defaultOnly := modelsService(t)
	started, err := svc.Start(reading(t.Context()), user, revisions.StartRequest{Prompt: text("why did checkout errors rise"), Model: text("other-m")})
	if err != nil {
		t.Fatal(err)
	}
	claimed, found := claimAs(t, defaultOnly, builtinClaimant)
	if !found || claimed.Request.Model != "default-m" {
		t.Fatalf("claimed %v with model %q, want the default once other-m is off the list", found, claimed.Request.Model)
	}
	if _, err := defaultOnly.End(reading(t.Context()), claimed.Row, revisions.Ending{Failure: revisions.FailureAgentFailed, Message: "stopped"}); err != nil {
		t.Fatal(err)
	}
	retried, err := defaultOnly.Retry(reading(t.Context()), started.ID, user)
	if err != nil {
		t.Fatal(err)
	}
	assertModel(t, "the retry", retried, "default-m")
}

func assertModel(t *testing.T, what string, row dbsqlc.AgentRequest, want string) {
	t.Helper()
	if !row.Model.Valid || row.Model.String != want {
		t.Fatalf("%s recorded model %+v, want %s", what, row.Model, want)
	}
}
