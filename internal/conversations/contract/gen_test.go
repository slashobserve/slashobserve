package contract

import (
	"fmt"
	"os"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

const writeFixtureEnv = "SLASHOBSERVE_WRITE_CONVERSATIONS_FIXTURE"

func textDashboard(title string) map[string]any {
	return map[string]any{"specVersion": "0", "title": title, "panels": []any{
		map[string]any{"id": "notes", "type": "text", "title": "Notes", "gridPos": map[string]any{"x": 0, "y": 0, "w": 12, "h": 6}, "content": "Checkout notes"},
	}, "time": map[string]any{"from": "now-1h", "to": "now"}}
}

func id(m map[string]any, path ...string) string {
	var cur any = m
	for _, k := range path {
		next, ok := cur.(map[string]any)
		if !ok {
			panic(fmt.Sprintf("no %v in %v", path, m))
		}
		cur = next[k]
	}
	s, ok := cur.(string)
	if !ok {
		panic(fmt.Sprintf("no %v in %v", path, m))
	}
	return s
}

func TestWriteTheConversationsFixture(t *testing.T) {
	if os.Getenv(writeFixtureEnv) == "" {
		t.Skip("set " + writeFixtureEnv + "=1 to write internal/db/dbtest/conversations_fixture.sql")
	}
	if err := os.WriteFile(fixturePath(), []byte(generatedFixture(t)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestAFreshlyGeneratedFixtureLoadsAtTheOldSchemaAndUpgrades(t *testing.T) {
	requireEveryRunHasItsRow(t, upgradedFrom(t, generatedFixture(t)))
}

func generatedFixture(t *testing.T) string {
	t.Helper()
	s := boot(t, dbtest.New(t))
	ada := s.member("Ada", "editor")
	bea := s.member("Bea", "editor")
	s.member("Cy", "admin")
	dee := s.member("Dee", "commenter")

	folder := id(s.want(ada, "POST", "/folders", map[string]any{"title": "Payments"}, 201), "id")
	t.Logf("folder %s", folder)
	dash := s.want(ada, "POST", "/dashboards", map[string]any{"spec": textDashboard("Checkout"), "summary": "Create Checkout", "folder_id": folder}, 201)
	dashID := id(dash, "dashboard", "id")

	chatAsk := s.want(ada, "POST", "/observe", map[string]any{"prompt": "Why is checkout slow?", "dashboard_id": dashID}, 202)
	t.Logf("chat ask %v", chatAsk["request"].(map[string]any)["chat_id"])
	first := s.claimBuiltIn(id(chatAsk, "request", "id"))
	s.answer(s.harness, first, map[string]any{"title": "Checkout waits on the payment call", "markdown": "Most of the checkout time is spent waiting on the payment call."})
	followUp := s.want(ada, "POST", "/observe", map[string]any{"prompt": "Is it every region?", "dashboard_id": dashID, "chat_id": id(chatAsk, "request", "chat_id")}, 202)
	second := s.claimBuiltIn(id(followUp, "request", "id"))
	s.answer(s.harness, second, map[string]any{"title": "Only eu-west is slow", "markdown": "The other regions answer within their usual time."})

	plain := s.want(bea, "POST", "/threads", map[string]any{"target": "dashboard:" + dashID, "version": 1, "panel_id": "notes", "body": "Are these notes current?", "to": "everyone"}, 201)
	t.Logf("plain thread %v", plain)
	plainID := id(plain, "thread", "id")
	s.want(ada, "POST", "/threads/"+plainID+"/messages", map[string]any{"body": "Yes, updated this morning.", "to": "everyone"}, 201)

	mention := s.want(ada, "POST", "/threads", map[string]any{"target": "dashboard:" + dashID, "version": 1, "body": "@observe what changed in checkout today?"}, 201)
	t.Logf("mention thread %v", mention)
	mentionRun := s.claimBuiltIn("")
	s.answer(s.harness, mentionRun, map[string]any{"title": "Nothing changed today", "markdown": "No version or datasource changed today."})

	obs := s.want(ada, "POST", "/observations", map[string]any{"title": "Checkout latency in eu-west", "folder_id": folder}, 201)
	t.Logf("observation %v", obs)
	obsID := id(obs, "observation", "id")
	block := s.want(ada, "POST", "/observations/"+obsID+"/blocks", map[string]any{"kind": "text", "body": map[string]any{"markdown": "Latency rose at 09:00."}}, 201)
	t.Logf("block %v", block)
	s.want(bea, "POST", "/threads", map[string]any{"target": "observation:" + obsID, "body": "Who is looking at this?", "to": "everyone"}, 201)
	s.want(bea, "POST", "/threads", map[string]any{"target": "observation:" + obsID, "block_id": id(block, "block", "id"), "body": "Which clock is this?", "to": "everyone"}, 201)

	proposed := s.as(dee, "POST", "/dashboards/"+dashID+"/versions", map[string]any{"spec": textDashboard("Checkout latency"), "summary": "Rename to Checkout latency", "parent_version": 1, "propose_if_needed": true})
	t.Logf("proposal %s", statusText(proposed))
	proposal := proposed.json(t)
	propID, _ := proposal["proposal_id"].(string)
	if p, ok := proposal["proposal"].(map[string]any); ok {
		propID, _ = p["id"].(string)
	}
	s.want(ada, "POST", "/threads", map[string]any{"target": "proposal:" + propID, "body": "Is the new title clearer?", "to": "everyone"}, 201)

	agent := s.want(ada, "POST", "/saved-agents", map[string]any{"name": "Checkout watcher", "instructions": "Watch checkout latency and say when it rises.", "folder_ids": []string{folder}}, 201)
	t.Logf("agent %v", agent)
	agentID := id(agent, "id")
	for range 2 {
		woke := s.as(ada, "POST", "/saved-agents/"+agentID+"/run", nil)
		t.Logf("wake %s", statusText(woke))
		if woke.status == 202 {
			c := s.claimBuiltIn("")
			s.answer(s.harness, c, map[string]any{"title": "Checkout latency is normal", "markdown": "Latency is within its usual range."})
		}
	}

	grantID, grantToken := s.oauthToken(ada, "Cursor")
	s.want(ada, "POST", "/threads", map[string]any{"target": "dashboard:" + dashID, "version": 1, "body": "@[Cursor](grant:" + grantID + ") check the payment errors"}, 201)
	held := s.claimAs(grantToken, "")
	s.mustTool(grantToken, "report_run", map[string]any{"run_id": held.runID, "attempt": held.attempt, "claim_epoch": held.epoch, "note": "Reading the payment errors"})

	dump, err := dumpFixture(t.Context(), s.db.SQLDB(t), tablesAtFixtureVersion(t))
	if err != nil {
		t.Fatal(err)
	}
	return dump
}
