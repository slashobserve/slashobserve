-- name: AddAgentConversation :exec
INSERT INTO conversations (subject_kind, agent_id, visibility, responder_id)
VALUES ('agent', @agent_id::uuid, 'shared', @agent_id::uuid)
ON CONFLICT (subject_kind, (COALESCE(dashboard_id, observation_id, proposal_id, agent_id)))
  WHERE visibility = 'shared' AND COALESCE(dashboard_id, observation_id, proposal_id, agent_id) IS NOT NULL DO NOTHING;

-- name: GetAgentConversation :one
SELECT c.id FROM conversations c WHERE c.subject_kind = 'agent' AND c.agent_id = @agent_id::uuid AND c.visibility = 'shared';

-- name: InsertRunPost :exec
INSERT INTO messages (id, conversation_id, kind, state, author_kind, author_id, author_name, body, refs)
VALUES (@id::uuid, @conversation_id::uuid, @kind::text, 'sent', @author_kind::text, @author_id::uuid, @author_name::text, @body::text, @refs::jsonb);

-- name: TouchConversation :exec
UPDATE conversations SET last_message_at = greatest(last_message_at, clock_timestamp()) WHERE id = @id::uuid;

-- name: LinkFiringToItsMessage :exec
WITH firing AS (
  UPDATE agent_trigger_firings SET message_id = @message_id::uuid WHERE id = @firing_id::uuid RETURNING id
)
UPDATE messages m SET refs = jsonb_set(m.refs, '{wake,firing_id}', to_jsonb(@firing_id::uuid))
WHERE m.id = @message_id::uuid AND m.kind = 'wake' AND m.refs ? 'wake' AND EXISTS (SELECT 1 FROM firing);

-- name: RunReportedFinding :one
SELECT f.title FROM findings f
WHERE f.agent_request_id = @run_id::uuid AND f.no_incident IS NOT TRUE
ORDER BY f.created_at DESC, f.id DESC
LIMIT 1;
