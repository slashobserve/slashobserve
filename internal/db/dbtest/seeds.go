package dbtest

import (
	"testing"

	"github.com/google/uuid"
)

type Seed struct {
	Table string
	SQL   string
}

const (
	ws     = "$1::uuid"
	wsText = "$1::uuid::text"
	person = "(SELECT id FROM users WHERE oidc_subject = " + wsText + ")"
	digest = "sha256(" + wsText + "::bytea)"
	hex64  = "repeat('ab', 32)"
)

func its(table string) string {
	return "(SELECT id FROM " + table + " WHERE workspace_id = " + ws + ")"
}

func itsSeq() string {
	return "(SELECT seq FROM activity WHERE workspace_id = " + ws + ")"
}

var seedsBeforeAColumn = []struct{ table, column, sql string }{
	{"findings", "answer_id", `INSERT INTO findings (workspace_id, agent_request_id, title, markdown, time_from, time_to, created_by_kind, created_by_id, created_by_name)
		VALUES (` + ws + `, ` + its("agent_requests") + `, 'Seed', 'Seed', now() - interval '1 hour', now(), 'user', ` + person + `, 'Seed')`},
}

var coreSeeds = []Seed{
	{"users", `INSERT INTO users (oidc_issuer, oidc_subject, email) VALUES ('seed', ` + wsText + `, ` + wsText + ` || '@seed.test')`},
	{"oauth_clients", `INSERT INTO oauth_clients (id, redirect_uris) VALUES (` + wsText + `, ARRAY['https://seed.test/callback'])`},
	{"folders", `INSERT INTO folders (workspace_id, title) VALUES (` + ws + `, 'Seed')`},
	{"dashboards", `INSERT INTO dashboards (workspace_id, folder_id, title, latest_version, created_by_kind, created_by_id, created_by_name, created_via)
		VALUES (` + ws + `, ` + its("folders") + `, 'Seed', 1, 'user', ` + person + `, 'Seed', 'direct')`},
	{"dashboard_versions", `INSERT INTO dashboard_versions (workspace_id, dashboard_id, version, spec, summary, author_kind, author_id, author_name)
		VALUES (` + ws + `, ` + its("dashboards") + `, 1, '{}', 'Seed', 'user', ` + person + `, 'Seed')`},
	{"observations", `INSERT INTO observations (workspace_id, folder_id, title, created_by_kind, created_by_id, created_by_name)
		VALUES (` + ws + `, ` + its("folders") + `, 'Seed', 'user', ` + person + `, 'Seed')`},
	{"agent_requests", `INSERT INTO agent_requests (workspace_id, prompt, requested_by_kind, requested_by_id, requested_by_name, intent)
		VALUES (` + ws + `, 'Seed', 'user', ` + person + `, 'Seed', 'ask')`},
	{"conversations", `INSERT INTO conversations (workspace_id, subject_kind, visibility, owner_kind, owner_id) VALUES (` + ws + `, 'home', 'private', 'person', ` + person + `)`},
	{"messages", `INSERT INTO messages (workspace_id, conversation_id, author_kind, author_id, author_name, body)
		VALUES (` + ws + `, ` + its("conversations") + `, 'user', ` + person + `, 'Seed', 'Seed')`},
	{"runs", `INSERT INTO runs (id, workspace_id, conversation_id, message_id, kind, intent, requested_by_kind, requested_by_id, requested_by_name, origin)
		VALUES (` + its("agent_requests") + `, ` + ws + `, ` + its("conversations") + `, ` + its("messages") + `, 'ask', 'ask', 'user', ` + person + `, 'Seed', 'person')`},
	{"agent_request_builds", `INSERT INTO agent_request_builds (workspace_id, agent_request_id, spec, summary)
		VALUES (` + ws + `, ` + its("agent_requests") + `, '{}', 'Seed')`},
	{"chats", `INSERT INTO chats (workspace_id, owner_kind, owner_id) VALUES (` + ws + `, 'user', ` + person + `)`},
	{"chat_queued_turns", `INSERT INTO chat_queued_turns (workspace_id, chat_id, prompt, kind, requested_by_name)
		VALUES (` + ws + `, ` + its("chats") + `, 'Seed', 'ask', 'Seed')`},
	{"activity", `INSERT INTO activity (workspace_id, type, target_kind, target_id, actor_kind, actor_id, actor_name)
		VALUES (` + ws + `, 'dashboard.created', 'dashboard', ` + its("dashboards") + `, 'user', ` + person + `, 'Seed')`},
	{"access_requests", `INSERT INTO access_requests (workspace_id, id, dashboard_id, requester_kind, requester_id, requester_name, granters)
		VALUES (` + ws + `, gen_random_uuid(), ` + its("dashboards") + `, 'user', ` + person + `, 'Seed', ARRAY[` + person + `])`},
	{"datasources", `INSERT INTO datasources (workspace_id, uid, type, name, config) VALUES (` + ws + `, 'seed', 'prometheus', 'Seed', '{}')`},
	{"datasource_access_requests", `INSERT INTO datasource_access_requests (workspace_id, id, datasource_id, requester_id, requester_name, activity_seq)
		VALUES (` + ws + `, gen_random_uuid(), ` + its("datasources") + `, ` + person + `, 'Seed', ` + itsSeq() + `)`},
	{"annotations", `INSERT INTO annotations (workspace_id, dashboard_id, time_from, text) VALUES (` + ws + `, ` + its("dashboards") + `, now(), 'Seed')`},
	{"agents", `INSERT INTO agents (workspace_id, name, owner_kind, owner_id, instructions, cost_cap_usd)
		VALUES (` + ws + `, 'Seed', 'user', ` + person + `, 'Seed', 1)`},
	{"agent_triggers", `INSERT INTO agent_triggers (workspace_id, agent_id, kind, filter) VALUES (` + ws + `, ` + its("agents") + `, 'event', '{}')`},
	{"agent_trigger_firings", `INSERT INTO agent_trigger_firings (workspace_id, agent_id, trigger_id, trigger_kind, outcome, summary)
		VALUES (` + ws + `, ` + its("agents") + `, ` + its("agent_triggers") + `, 'event', 'woke', 'Seed')`},
	{"applied_dashboards", `INSERT INTO applied_dashboards (workspace_id, path, dashboard_id, content_sha256, applied_by_id)
		VALUES (` + ws + `, 'seed.json', ` + its("dashboards") + `, ` + hex64 + `, ` + person + `)`},
	{"dashboard_health", `INSERT INTO dashboard_health (workspace_id, dashboard_id, version, checked_at) VALUES (` + ws + `, ` + its("dashboards") + `, 1, now())`},
	{"dashboard_stars", `INSERT INTO dashboard_stars (workspace_id, user_id, dashboard_id) VALUES (` + ws + `, ` + person + `, ` + its("dashboards") + `)`},
	{"dashboard_view_days", `INSERT INTO dashboard_view_days (workspace_id, dashboard_id, user_id, day) VALUES (` + ws + `, ` + its("dashboards") + `, ` + person + `, current_date)`},
	{"dashboard_viewers", `INSERT INTO dashboard_viewers (workspace_id, dashboard_id, user_id, seen_at) VALUES (` + ws + `, ` + its("dashboards") + `, ` + person + `, now())`},
	{"dashboard_views", `INSERT INTO dashboard_views (workspace_id, user_id, dashboard_id) VALUES (` + ws + `, ` + person + `, ` + its("dashboards") + `)`},
	{"home_dashboards", `INSERT INTO home_dashboards (workspace_id, user_id, dashboard_id) VALUES (` + ws + `, ` + person + `, ` + its("dashboards") + `)`},
	{"draft_query_spend", `INSERT INTO draft_query_spend (workspace_id, principal_key, window_start, calls) VALUES (` + ws + `, 'seed', now(), 1)`},
	{"observation_blocks", `INSERT INTO observation_blocks (workspace_id, observation_id, kind, position, body, created_by_kind, created_by_id, created_by_name)
		VALUES (` + ws + `, ` + its("observations") + `, 'text', 0, '{}', 'user', ` + person + `, 'Seed')`},
	{"evidence_pins", `INSERT INTO evidence_pins (workspace_id, chat_id, agent_request_id, evidence_id, pinned_by_id, observation_id, block_id)
		VALUES (` + ws + `, ` + its("chats") + `, ` + its("agent_requests") + `, 'seed', ` + person + `, ` + its("observations") + `, ` + its("observation_blocks") + `)`},
	{"findings", `INSERT INTO findings (workspace_id, answer_id, agent_request_id, title, markdown, time_from, time_to, created_by_kind, created_by_id, created_by_name)
		VALUES (` + ws + `, ` + its("agent_requests") + `, ` + its("agent_requests") + `, 'Seed', 'Seed', now() - interval '1 hour', now(), 'user', ` + person + `, 'Seed')`},
	{"folder_permissions", `INSERT INTO folder_permissions (workspace_id, folder_id, user_id, level) VALUES (` + ws + `, ` + its("folders") + `, ` + person + `, 'view')`},
	{"grafana_connections", `INSERT INTO grafana_connections (workspace_id, name, url, token_ciphertext) VALUES (` + ws + `, 'Seed', 'https://grafana.seed.test', '\x01')`},
	{"grafana_syncs", `INSERT INTO grafana_syncs (workspace_id, connection_id, state, finished_at) VALUES (` + ws + `, ` + its("grafana_connections") + `, 'finished', now())`},
	{"grafana_sync_items", `INSERT INTO grafana_sync_items (workspace_id, sync_id, uid, title, outcome) VALUES (` + ws + `, ` + its("grafana_syncs") + `, 'seed', 'Seed', 'imported')`},
	{"imports", `INSERT INTO imports (workspace_id, dashboard_id, version, source, importer_version, original, mapping, summary, datasources, report, title, created_by_kind, created_by_id, created_by_name)
		VALUES (` + ws + `, ` + its("dashboards") + `, 1, 'grafana', 1, '\x01', '{}', '{}', '[]', '{}', 'Seed', 'user', ` + person + `, 'Seed')`},
	{"inbox_cursors", `INSERT INTO inbox_cursors (workspace_id, user_id, read_xid, read_seq) VALUES (` + ws + `, ` + person + `, '1'::xid8, 0)`},
	{"inbox_item_states", `INSERT INTO inbox_item_states (workspace_id, user_id, seq, unread) VALUES (` + ws + `, ` + person + `, ` + itsSeq() + `, true)`},
	{"person_state", `INSERT INTO person_state (workspace_id, user_id, kind, seq, unread, done) VALUES (` + ws + `, ` + person + `, 'inbox_item', ` + itsSeq() + `, true, false)`},
	{"mcp_sources", `INSERT INTO mcp_sources (workspace_id, uid, name, url) VALUES (` + ws + `, 'seed', 'Seed', 'https://mcp.seed.test')`},
	{"mcp_source_tools", `WITH d AS (
			INSERT INTO datasources (workspace_id, uid, kind, type, name, config)
			SELECT ` + ws + `, 'seed-tools', 'tools', 'mcp', 'Seed', '{}'
			WHERE EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'mcp_source_tools' AND column_name = 'source_id' AND is_nullable = 'YES')
			RETURNING id)
		INSERT INTO mcp_source_tools (workspace_id, source_id, datasource_id, name, state, description, input_schema, hash)
		VALUES (` + ws + `, ` + its("mcp_sources") + `, (SELECT id FROM d), 'seed', 'offered', 'Seed', '{}', ` + hex64 + `)`},
	{"model_provider_lists", `INSERT INTO model_provider_lists (workspace_id, provider) VALUES (` + ws + `, 'seed')`},
	{"model_providers", `INSERT INTO model_providers (workspace_id, id, uid, kind, label, models) VALUES (` + ws + `, gen_random_uuid(), 'seed', 'anthropic', 'Seed', ARRAY['seed'])`},
	{"oauth_grants", `INSERT INTO oauth_grants (workspace_id, client_id, user_id, resource, expires_at)
		VALUES (` + ws + `, ` + wsText + `, ` + person + `, 'https://seed.test/mcp', now() + interval '1 hour')`},
	{"oauth_codes", `INSERT INTO oauth_codes (workspace_id, code_hash, client_id, user_id, redirect_uri, code_challenge, resource, expires_at)
		VALUES (` + ws + `, ` + digest + `, ` + wsText + `, ` + person + `, 'https://seed.test/callback', 'seed', 'https://seed.test/mcp', now() + interval '1 hour')`},
	{"oauth_tokens", `INSERT INTO oauth_tokens (workspace_id, token_hash, grant_id, kind, expires_at)
		VALUES (` + ws + `, ` + digest + `, ` + its("oauth_grants") + `, 'access', now() + interval '1 hour')`},
	{"observation_dashboards", `INSERT INTO observation_dashboards (workspace_id, observation_id, dashboard_id, created_by_kind, created_by_id)
		VALUES (` + ws + `, ` + its("observations") + `, ` + its("dashboards") + `, 'user', ` + person + `)`},
	{"observation_pins", `INSERT INTO observation_pins (workspace_id, observation_id, dashboard_id, annotation_id)
		VALUES (` + ws + `, ` + its("observations") + `, ` + its("dashboards") + `, ` + its("annotations") + `)`},
	{"observation_links", `INSERT INTO observation_links (workspace_id, observation_id, kind, dashboard_id, annotation_id)
		VALUES (` + ws + `, ` + its("observations") + `, 'pin', ` + its("dashboards") + `, ` + its("annotations") + `)`},
	{"observation_rcas", `INSERT INTO observation_rcas (workspace_id, observation_id, revision, title, observation_state, content, created_by_kind, created_by_id, created_by_name)
		VALUES (` + ws + `, ` + its("observations") + `, 1, 'Seed', 'open', '{}', 'user', ` + person + `, 'Seed')`},
	{"outbound_domains", `INSERT INTO outbound_domains (workspace_id, domain, created_by_name) VALUES (` + ws + `, 'seed.test', 'Seed')`},
	{"proposals", `INSERT INTO proposals (workspace_id, dashboard_id, title, author_kind, author_id, author_name)
		VALUES (` + ws + `, ` + its("dashboards") + `, 'Seed', 'user', ` + person + `, 'Seed')`},
	{"proposal_revisions", `INSERT INTO proposal_revisions (workspace_id, proposal_id, revision, base_version, spec, summary)
		VALUES (` + ws + `, ` + its("proposals") + `, 1, 1, '{}', 'Seed')`},
	{"provision_errors", `INSERT INTO provision_errors (workspace_id, path, message, seen_at) VALUES (` + ws + `, 'seed.json', 'Seed', now())`},
	{"provisioned_dashboards", `INSERT INTO provisioned_dashboards (workspace_id, path, dashboard_id, content_sha256, folder_title)
		VALUES (` + ws + `, 'seed.json', ` + its("dashboards") + `, ` + hex64 + `, 'Seed')`},
	{"provisioned_files", `INSERT INTO provisioned_files (workspace_id, path, kind, dashboard_id, content_sha256, folder_title)
		VALUES (` + ws + `, 'seed.json', 'provisioned', ` + its("dashboards") + `, ` + hex64 + `, 'Seed')`},
	{"public_links", `INSERT INTO public_links (workspace_id, dashboard_id, token_hash, display_prefix, variables, created_by_kind, created_by_id)
		VALUES (` + ws + `, ` + its("dashboards") + `, ` + digest + `, 'seed', 'frozen', 'user', ` + person + `)`},
	{"query_terms", `INSERT INTO query_terms (workspace_id, dashboard_id, subject_kind, version, extractor, datasource_uids, datasource_types, metrics, metric_prefixes, selectors, services, tables, data_panels, unparsed, truncated)
		VALUES (` + ws + `, ` + its("dashboards") + `, 'dashboard', 1, 1, '{}', '{}', '{}', '{}', '{}', '{}', '{}', 0, 0, false)`},
	{"run_sessions", `INSERT INTO run_sessions (workspace_id, agent_request_id, attempt, state) VALUES (` + ws + `, ` + its("agent_requests") + `, 1, '{}')`},
	{"run_tokens", `INSERT INTO run_tokens (workspace_id, token_hash, agent_request_id, run_id, attempt, expires_at, claim_epoch)
		VALUES (` + ws + `, ` + digest + `, ` + its("agent_requests") + `, ` + its("agent_requests") + `, 1, now() + interval '1 hour', 1)`},
	{"saved_prompts", `INSERT INTO saved_prompts (workspace_id, owner_id, name, body) VALUES (` + ws + `, ` + person + `, 'Seed', 'Seed')`},
	{"saved_searches", `INSERT INTO saved_searches (workspace_id, kind, title, datasource_uid, query, time_from, time_to, folder_id, created_by_kind, created_by_id, created_by_name)
		VALUES (` + ws + `, 'logs', 'Seed', 'seed', 'seed', 'now-1h', 'now', ` + its("folders") + `, 'user', ` + person + `, 'Seed')`},
	{"service_accounts", `INSERT INTO service_accounts (workspace_id, name) VALUES (` + ws + `, 'seed')`},
	{"service_account_keys", `INSERT INTO service_account_keys (workspace_id, service_account_id, name, display_prefix, token_hash)
		VALUES (` + ws + `, ` + its("service_accounts") + `, 'seed', 'seed', ` + digest + `)`},
	{"snapshots", `INSERT INTO snapshots (workspace_id, observation_id, panel, query, frames, time_from, time_to, created_by_kind, created_by_id, created_by_name)
		VALUES (` + ws + `, ` + its("observations") + `, '{}', '[]', '{}', now() - interval '1 hour', now(), 'user', ` + person + `, 'Seed')`},
	{"starter_content", `INSERT INTO starter_content (workspace_id, key, ref) VALUES (` + ws + `, 'seed', gen_random_uuid())`},
	{"teams", `INSERT INTO teams (workspace_id, name) VALUES (` + ws + `, 'Seed')`},
	{"team_members", `INSERT INTO team_members (workspace_id, team_id, user_id) VALUES (` + ws + `, ` + its("teams") + `, ` + person + `)`},
	{"threads", `INSERT INTO threads (workspace_id, dashboard_id, dashboard_version) VALUES (` + ws + `, ` + its("dashboards") + `, 1)`},
	{"thread_messages", `INSERT INTO thread_messages (workspace_id, thread_id, body, author_kind, author_id, author_name)
		VALUES (` + ws + `, ` + its("threads") + `, 'Seed', 'user', ` + person + `, 'Seed')`},
	{"thread_mentions", `INSERT INTO thread_mentions (workspace_id, message_id, name, user_id) VALUES (` + ws + `, ` + its("thread_messages") + `, 'Seed', ` + person + `)`},
	{"thread_reads", `INSERT INTO thread_reads (workspace_id, user_id, thread_id, read_at) VALUES (` + ws + `, ` + person + `, ` + its("threads") + `, now())`},
	{"thread_id_map", `INSERT INTO thread_id_map (workspace_id, thread_id, conversation_id, message_id) VALUES (` + ws + `, gen_random_uuid(), ` + its("conversations") + `, ` + its("messages") + `)`},
	{"run_events", `INSERT INTO run_events (workspace_id, run_id, seq, kind) VALUES (` + ws + `, ` + its("runs") + `, 1, 'step')`},
	{"run_outputs", `INSERT INTO run_outputs (workspace_id, run_id, seq, kind) VALUES (` + ws + `, ` + its("runs") + `, 1, 'answer')`},
	{"message_reactions", `INSERT INTO message_reactions (workspace_id, message_id, actor_kind, actor_id, actor_name, emoji)
		VALUES (` + ws + `, ` + its("messages") + `, 'person', ` + person + `, 'Seed', 'seed')`},
	{"webhooks", `INSERT INTO webhooks (workspace_id, name, url, secret_ciphertext, event_types, owner_kind, owner_id, cursor_xid, cursor_seq)
		VALUES (` + ws + `, 'Seed', 'https://hooks.seed.test', '\x01', ARRAY['dashboard.created'], 'user', ` + person + `, '1'::xid8, 0)`},
	{"webhook_deliveries", `INSERT INTO webhook_deliveries (workspace_id, webhook_id, delivery_id, event_type, duration_ms, outcome)
		VALUES (` + ws + `, ` + its("webhooks") + `, 'seed', 'webhook.test', 1, 'delivered')`},
	{"workspace_secret_keys", `INSERT INTO workspace_secret_keys (workspace_id, version, sealed_key) VALUES (` + ws + `, 1, '\x01')`},
	{"workspace_settings", `INSERT INTO workspace_settings (workspace_id, key, value) VALUES (` + ws + `, 'seed', 'seed')`},
	{"audit_events", `INSERT INTO audit_events (workspace_id, id, occurred_at, category, action, outcome, actor_kind, initiator, origin, server_id, server_version)
		VALUES (` + ws + `, gen_random_uuid(), now(), 'auth', 'seed.done', 'success', 'system', 'system', 'api', 'seed', 'seed')`},
	{"workspace_members", `INSERT INTO workspace_members (workspace_id, user_id, role) VALUES (` + ws + `, ` + person + `, 'editor')`},
	{"user_invites", `INSERT INTO user_invites (workspace_id, email, role, created_by_kind, created_by_id, created_by_name)
		VALUES (` + ws + `, ` + wsText + ` || '@invite.test', 'viewer', 'user', ` + person + `, 'Seed')`},
}

func SeedEveryTable(t testing.TB, d *Database, w uuid.UUID) {
	t.Helper()
	for _, seed := range coreSeeds {
		d.Exec(t, seed.SQL, w)
	}
}
