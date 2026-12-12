package app

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/conversations"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
	"github.com/slashobserve/slashobserve/internal/folders"
	"github.com/slashobserve/slashobserve/internal/folders/foldertest"
	"github.com/slashobserve/slashobserve/internal/links"
	"github.com/slashobserve/slashobserve/internal/observations"
	"github.com/slashobserve/slashobserve/internal/revisions"
	"github.com/slashobserve/slashobserve/internal/studio"
)

type allowAnyTool struct{}

func (allowAnyTool) Check(context.Context, auth.Principal, []string) error { return nil }

func (allowAnyTool) Allowable(context.Context, auth.Principal) []studio.ToolInfo { return nil }

type noRuns struct{}

func (noRuns) Start(context.Context, auth.Principal, revisions.StartRequest) (revisions.Started, error) {
	return revisions.Started{}, nil
}

func (noRuns) SavedAgentRuns(context.Context, string, int) ([]revisions.SavedAgentRun, error) {
	return nil, nil
}

type knownPeople map[string]auth.Principal

func (k knownPeople) Principal(_ context.Context, _ auth.PrincipalKind, id string) (auth.Principal, error) {
	return k[id], nil
}

func TestAnAgentsChatIsReadByWhoCanSeeTheAgentAndTheFolderItsObservationIsIn(t *testing.T) {
	t.Parallel()
	d := dbtest.New(t)
	access := folders.NewAccess(d.DB)
	notes := observations.New(d.DB, access, nil, links.Base{}, slog.Default())
	people := knownPeople{}
	person := func(name string, role auth.Role) auth.Principal {
		var id string
		if err := d.SQLDB(t).QueryRowContext(t.Context(), `WITH u AS (INSERT INTO users (oidc_issuer, oidc_subject, email, name, role) VALUES ('t', $1, $1 || '@example.com', $1, $2) RETURNING id, role), m AS (INSERT INTO workspace_members (workspace_id, user_id, role) SELECT '00000000-0000-0000-0000-000000000001', id, role FROM u) SELECT id::text FROM u`, name, string(role)).Scan(&id); err != nil {
			t.Fatal(err)
		}
		who := auth.Principal{Kind: auth.KindUser, ID: id, Name: name, Role: role}
		people[id] = who
		return who
	}
	admin, editor, viewer := person("Ada", auth.RoleAdmin), person("Ed", auth.RoleEditor), person("Vic", auth.RoleViewer)
	agents := studio.New(studio.Config{
		DB: d.DB, Access: access, Observations: notes, Tools: allowAnyTool{}, Principals: people, Runs: noRuns{},
		DatasourceReadable: func(context.Context, auth.Principal, string) bool { return true },
		Choice:             func(context.Context, *string, *string) (string, error) { return "", nil },
		Priced:             func(context.Context, *string) (bool, error) { return true, nil },
		Logger:             slog.New(slog.DiscardHandler),
	})
	read := agentChatPlace(agents, notes)

	made, err := agents.Create(t.Context(), editor, studio.Input{Name: "Checkout", Instructions: "Watch checkout for errors and report a spike."})
	if err != nil {
		t.Fatal(err)
	}
	var agent pgtype.UUID
	if err := agent.Scan(made.ID); err != nil {
		t.Fatal(err)
	}

	for name, who := range map[string]auth.Principal{"its owner": editor, "an Admin": admin} {
		if place, err := read(t.Context(), who, agent); err != nil || place.AdminsOnly {
			t.Errorf("%s reads the chat as %+v, %v", name, place, err)
		}
	}
	if _, err := read(t.Context(), viewer, agent); !errors.Is(err, conversations.ErrNotFound) {
		t.Errorf("someone who cannot see the agent reads its chat: %v", err)
	}

	var observation pgtype.UUID
	if err := observation.Scan(made.ObservationID); err != nil {
		t.Fatal(err)
	}
	audit := foldertest.AdminsOnly(t, d, "Audit")
	if _, err := notes.Move(t.Context(), admin, observation, audit); err != nil {
		t.Fatalf("move the observation: %v", err)
	}
	place, err := read(t.Context(), admin, agent)
	if err != nil || !place.AdminsOnly || place.Folder != audit.String() {
		t.Errorf("an Admin reads the chat of an agent in an admins-only folder as %+v, %v", place, err)
	}
}
