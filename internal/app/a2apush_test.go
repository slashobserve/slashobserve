package app

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/a2a"
	"github.com/slashobserve/slashobserve/internal/a2a/inbound"
	a2aserve "github.com/slashobserve/slashobserve/internal/a2a/serve"
	"github.com/slashobserve/slashobserve/internal/answers"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/conversations"
	"github.com/slashobserve/slashobserve/internal/db/dbsqlc"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/egress/domains"
	"github.com/slashobserve/slashobserve/internal/egress/egresstest"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/links"
	"github.com/slashobserve/slashobserve/internal/logtest"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/sealed"
	"github.com/slashobserve/slashobserve/internal/secretkeys"
	"github.com/slashobserve/slashobserve/internal/workspace"
)

type pushHosts domains.List

func (p pushHosts) Allowed(context.Context) (domains.List, error) { return domains.List(p), nil }

func TestThePushPosterSaysWhichFailuresCanNeverBeDelivered(t *testing.T) {
	t.Parallel()
	pattern, err := domains.ParsePattern("hooks.example")
	if err != nil {
		t.Fatal(err)
	}
	poster := a2aPoster{client: egresstest.NewClient(t, pushHosts{pattern}, http.NotFoundHandler(), "hooks.example", "other.example")}
	header := http.Header{inbound.NotificationTokenHeader: {"tok"}}
	for _, url := range []string{"https://other.example/a", "https://hooks.example/a", "::"} {
		if _, err := poster.Post(t.Context(), url, header, nil); !errors.Is(err, inbound.ErrUndeliverable) {
			t.Errorf("%s: %v", url, err)
		}
	}
}

func TestAPushHostIsTheUrlsHostName(t *testing.T) {
	t.Parallel()
	if pushHost("https://hooks.example:8443/a?b=c") != "hooks.example" || pushHost("::") != "" {
		t.Error("pushHost")
	}
}

func TestAFinishedTasksPushIsDueOnceAndOneThatCanNeverBeSentIsDropped(t *testing.T) {
	d := dbtest.New(t)
	logger, logs := logtest.New()
	public := &url.URL{Scheme: "https", Host: "so.example"}
	principals, err := auth.New(auth.Config{PublicURL: public, IssuerURL: "https://idp.example"}, d.Queries(), logger)
	if err != nil {
		t.Fatal(err)
	}
	access := folders.NewAccess(d.DB)
	findings, err := answers.New(d.DB, access, nil, struct{ answers.Observations }{}, logger)
	if err != nil {
		t.Fatal(err)
	}
	ctx := workspace.With(t.Context(), workspace.Default())
	ring := secretkeys.New(d.DB, sealed.Key("0123456789abcdef0123456789abcdef"), logger)
	if err := ring.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	runs := revisions.NewService(d.DB, logger, revisions.WithPrincipals(principals), revisions.WithAccess(access), revisions.WithBuiltInAgent(), revisions.WithConversations(conversations.NewRuns()), revisions.WithClaimSweepEvery(0))
	tasks := a2aRuns{runs: runs, findings: findings, base: links.NewBase(public, nil, false), key: ring, logger: logger}
	user, err := d.Queries().UpsertUser(ctx, dbsqlc.UpsertUserParams{OidcIssuer: "https://idp.example", OidcSubject: "ada", Email: "ada@example.com", Name: "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	d.Exec(t, `INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'editor')`, workspace.DefaultID, user.ID)
	ada := auth.WithPrincipal(ctx, auth.Principal{Kind: auth.KindUser, ID: user.ID.String(), Name: "Ada", Email: user.Email, Role: auth.RoleEditor})
	start := func(prompt string) inbound.Run {
		t.Helper()
		run, err := tasks.Start(ada, inbound.Start{Prompt: prompt, Skill: inbound.SkillAsk, Push: &a2aserve.PushConfig{ID: "default", URL: "https://hooks.example/" + prompt, Token: "tok"}})
		if err != nil {
			t.Fatal(err)
		}
		d.Exec(t, `UPDATE runs SET state = 'succeeded', finished_at = now() WHERE id = $1`, run.ID)
		return run
	}
	sent, unreadable, gone := start("sent"), start("unreadable"), start("gone")
	d.Exec(t, `UPDATE runs SET push_config = '\x00'::bytea WHERE id = $1`, unreadable.ID)
	d.Exec(t, `UPDATE runs SET requested_by_id = gen_random_uuid() WHERE id = $1`, gone.ID)

	due, err := tasks.Due(ctx)
	if err != nil || len(due) != 1 {
		t.Fatalf("due = %+v, %v", due, err)
	}
	if p := due[0]; p.Run.ID != sent.ID || p.Run.State != "succeeded" || p.Config.URL != "https://hooks.example/sent" || p.Config.Token != "tok" || p.FinishedAt.IsZero() {
		t.Fatalf("the due push = %+v", p)
	}
	if !strings.Contains(logs.String(), "a2a_push_unreadable") || strings.Contains(logs.String(), "hooks.example") {
		t.Errorf("logs = %s", logs)
	}
	if err := tasks.Done(ctx, inbound.Push{Stored: "elsewhere"}); !errors.Is(err, a2a.ErrTaskNotFound) {
		t.Errorf("done with a push from elsewhere = %v", err)
	}
	if err := tasks.Done(ctx, due[0]); err != nil {
		t.Fatal(err)
	}
	if left, err := tasks.Due(ctx); err != nil || len(left) != 0 {
		t.Errorf("after delivery = %+v, %v", left, err)
	}
}
