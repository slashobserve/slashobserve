package db_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/internal/db/dbtest"
)

var schemaProblemRules = []string{
	"observation_links pin rows and observation_pins",
	"observation_links link rows and observation_dashboards",
	"datasources of kind tools and mcp_sources",
	"datasources of kind import and grafana_connections",
	"provisioned_files and provisioned_dashboards",
	"mcp_source_tools with a datasource_id and all mcp_source_tools",
	"grafana_syncs with a datasource_id and all grafana_syncs",
	"thread_id_map rows and threads",
	"in the new table, %s in the old one",
	"workspace %s holds %s %s",
	"access requests of a dashboard or observation without their target_kind",
	"dashboard_views rows without day",
	"point at a datasource other than their source or connection",
	"whose items differ in number from their grafana_sync_items rows",
	"model_provider_lists rows that their provider does not show a copy of",
	"chats with no private conversation of the same id",
	"private conversations with no chats row",
	"thread_messages with no message of the same id",
	"threads whose map row or messages do not put their first message at the root",
	"annotation and finding threads whose first message does not carry the anchor",
	"runs in a conversation with no message that started them",
	"runs with more than one run message",
	"run messages outside the thread of the message that started their run",
	"dashboard_versions made by a run that lack the run_id",
	"proposals made by a run that lack the proposal output",
	"findings whose answer_id is not the run they were saved by",
	"runs whose last_output_seq is below the seq of one of their outputs",
	"thread_reads with no read row in person_state",
	"dashboards with a dashboard_health row but no health",
	"dashboards with an imports row but no import",
	"dashboards of the starter content that are not created_via starter",
	"messages whose mentions differ from their thread_mentions rows",
	"workspaces without exactly one Observer agent",
	"grants and service accounts that requests, threads or chats use with no agent row",
	"run_tokens whose run_id is not their agent_request_id",
	"runs whose thread_id names a message that is itself a reply",
	"the audit export job state is behind audit_export_cursor",
}

var wordsOfAMessage = regexp.MustCompile(`'((?:[^']|'')*)'`)

func TestSchemaProblemsKeepsExactlyTheRulesListedBesideThisTest(t *testing.T) {
	t.Parallel()
	raw := dbtest.New(t)
	def := rawScalar[string](t, raw, `SELECT pg_get_functiondef('schema_problems()'::regprocedure)`)

	var messages []string
	for _, m := range wordsOfAMessage.FindAllStringSubmatch(def, -1) {
		if strings.Count(m[1], " ") >= 3 && !slices.Contains(messages, m[1]) {
			messages = append(messages, m[1])
		}
	}
	for _, rule := range schemaProblemRules {
		if n := countContaining(messages, rule); n != 1 {
			t.Errorf("rule %q is in %d messages of schema_problems(), want 1: a migration that redefines the function must start from the latest definition, and a rule is dropped or added only on purpose by updating schemaProblemRules", rule, n)
		}
	}
	for _, message := range messages {
		if !slices.ContainsFunc(schemaProblemRules, func(rule string) bool { return strings.Contains(message, rule) }) {
			t.Errorf("schema_problems() has a rule that schemaProblemRules does not list: %q; add it on purpose, or restore the definition the migration should have started from", message)
		}
	}
}

func countContaining(messages []string, rule string) int {
	n := 0
	for _, message := range messages {
		if strings.Contains(message, rule) {
			n++
		}
	}
	return n
}
