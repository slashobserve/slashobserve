-- name: RunObservation :one
SELECT observation_id FROM run_rows WHERE id = @id;

-- name: ObservationHasActiveRun :one
SELECT EXISTS (
  SELECT 1 FROM runs r
  WHERE r.state IN ('queued', 'running', 'canceling')
    AND (EXISTS (SELECT 1 FROM run_outputs b WHERE b.run_id = r.id AND b.kind = 'block' AND b.ref_id = @observation_id)
      OR r.id = (SELECT run_id FROM observations WHERE id = @observation_id))
);

-- name: RunHasTextBlock :one
SELECT EXISTS (
  SELECT 1 FROM observation_blocks
  WHERE observation_id = @observation_id AND run_id = @run_id AND kind = 'text'
);

-- name: HeldAnswerEvidence :many
SELECT a.evidence
FROM run_answers a
JOIN observation_blocks b ON b.observation_id = a.observation_id AND b.run_id = a.agent_request_id
  AND b.kind = 'run' AND b.state = 'live' AND coalesce(b.body -> 'cites', '[]'::jsonb) IN ('[]'::jsonb, 'null'::jsonb)
WHERE a.observation_id = @observation_id
  AND NOT EXISTS (
    SELECT 1 FROM observation_blocks t
    WHERE t.observation_id = a.observation_id AND t.run_id = a.agent_request_id AND t.kind = 'text'
  )
ORDER BY b.position;

-- name: RunBlockOfRun :one
SELECT * FROM observation_blocks
WHERE observation_id = @observation_id AND run_id = @run_id AND kind = 'run'
ORDER BY position
LIMIT 1;

-- name: ChatObservations :many
SELECT chat.id AS chat_id, chat.requested_by_kind, chat.requested_by_id, o.id AS observation_id
FROM run_rows chat
JOIN run_rows turn ON turn.id = chat.id OR turn.chat_id = chat.id
JOIN observations o ON o.run_id = turn.id
WHERE chat.chat_id = chat.id AND chat.dashboard_id IS NULL AND chat.archived_at IS NULL
  AND chat.id = coalesce(sqlc.narg('chat_id')::uuid, (
    SELECT r.chat_id FROM observations so JOIN run_rows r ON r.id = so.run_id
    WHERE so.id = sqlc.narg('observation_id')::uuid))
LIMIT 2;
