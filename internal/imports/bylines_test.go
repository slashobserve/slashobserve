package imports

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/slashobserve/slashobserve/internal/actor"
	"github.com/slashobserve/slashobserve/internal/auth"
	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

func bylineOf(a actor.JSON) dbtest.Byline {
	b := dbtest.Byline{Label: a.Label, HasAgent: a.Agent != nil, HasRunID: a.RunID != nil}
	if a.Agent != nil {
		b.Kind, b.Name = a.Agent.Kind, a.Agent.Name
	}
	return b
}

func TestAnImportNamesTheAgentOfTheRunThatMadeItToWhoMaySeeIt(t *testing.T) {
	t.Parallel()
	e := newEnv(t, source{uid: "prom-a"})
	eddie := e.user("ed", auth.RoleEditor)
	nina := e.user("nina", auth.RoleEditor)
	admin := e.user("ada", auth.RoleAdmin)

	for i, c := range dbtest.AgentCases {
		agent := e.d.AgentOfKind(t, eddie.ID, c)
		run := e.d.RunOfAgent(t, eddie.ID, agent)
		imported, err := e.svc.Import(e.ctx(eddie), eddie, Request{JSON: []byte(grafanaJSON(fmt.Sprintf("g%d", i), "Checkout", "prom")), RequestID: run})
		if err != nil {
			t.Fatalf("%s: %v", c.Kind, err)
		}
		if c.Origin == "" {
			if msg := c.Wrong("ed", true, bylineOf(imported.Record.Actor.JSON())); msg != "" {
				t.Errorf("a fresh import, %s run: %s", c.Kind, msg)
			}
		} else {
			e.d.Exec(t, `UPDATE dashboard_versions SET origin = $2, origin_client = $3 WHERE dashboard_id = $1`, uuid(t, imported.Dashboard.ID), c.Origin, c.Client)
		}
		for _, reader := range []struct {
			who  auth.Principal
			sees bool
		}{{eddie, true}, {admin, true}, {nina, false}} {
			read, err := e.svc.ReadForDashboard(e.ctx(reader.who), reader.who, uuid(t, imported.Dashboard.ID))
			if err != nil {
				t.Fatalf("%s: %v", c.Kind, err)
			}
			if msg := c.Wrong("ed", reader.sees, bylineOf(read.Actor.JSON())); msg != "" {
				t.Errorf("%s reads the import of a %s run: %s", reader.who.Name, c.Kind, msg)
			}
		}
		served := e.do(eddie, http.MethodGet, "/api/v1/dashboards/"+imported.Dashboard.ID+"/import", nil)
		if served.code != http.StatusOK || path(served.body, "actor", "agent", "kind") != c.Kind {
			t.Errorf("the import route, %s run: %d %s", c.Kind, served.code, served.raw)
		}
	}
}
