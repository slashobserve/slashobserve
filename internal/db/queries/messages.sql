-- name: InsertChatTurnMessage :one
INSERT INTO messages (id, conversation_id, kind, state, author_kind, author_id, author_name, author_email, origin, origin_client, body, refs, client_id)
VALUES (@id, @conversation_id, 'message', 'sent', @author_kind::text, @author_id::uuid, @author_name::text, sqlc.narg('author_email')::text,
  sqlc.narg('origin')::text, sqlc.narg('origin_client')::text, @body::text, @refs::jsonb, sqlc.narg('client_id')::text)
ON CONFLICT ON CONSTRAINT messages_client_key DO UPDATE
SET state = 'sent', body = EXCLUDED.body, refs = EXCLUDED.refs, author_name = EXCLUDED.author_name, author_email = EXCLUDED.author_email,
  origin = EXCLUDED.origin, origin_client = EXCLUDED.origin_client, due_at = NULL, starting_until = NULL, created_at = clock_timestamp()
WHERE messages.state = 'queued' AND messages.conversation_id = EXCLUDED.conversation_id
RETURNING id;
