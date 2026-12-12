-- name: InsertChatConversation :exec
INSERT INTO conversations (id, subject_kind, dashboard_id, observation_id, proposal_id, agent_id, visibility, owner_kind, owner_id, title, responder_id, scope)
VALUES (@id,
  CASE WHEN sqlc.narg('dashboard_id')::uuid IS NOT NULL THEN 'dashboard' WHEN sqlc.narg('observation_id')::uuid IS NOT NULL THEN 'observation'
    WHEN sqlc.narg('proposal_id')::uuid IS NOT NULL THEN 'proposal' WHEN sqlc.narg('agent_id')::uuid IS NOT NULL THEN 'agent' ELSE 'home' END,
  sqlc.narg('dashboard_id')::uuid, sqlc.narg('observation_id')::uuid, sqlc.narg('proposal_id')::uuid, sqlc.narg('agent_id')::uuid, 'private',
  CASE WHEN @owner_kind::text = 'user' THEN 'person' ELSE 'agent' END,
  CASE WHEN @owner_kind::text = 'user' THEN @owner_id::uuid ELSE (SELECT a.id FROM agents a WHERE a.service_account_id = @owner_id::uuid) END,
  sqlc.narg('title')::text,
  (SELECT a.id FROM agents a WHERE a.builtin AND a.owner_id IS NULL),
  sqlc.narg('scope')::jsonb)
ON CONFLICT DO NOTHING;

-- name: ChatSubjectViewable :one
SELECT CASE @kind::text
  WHEN 'dashboard' THEN EXISTS (SELECT 1 FROM dashboards d WHERE d.id = @id::uuid AND d.folder_id = ANY(sqlc.arg('folders')::uuid[]))
  WHEN 'observation' THEN EXISTS (SELECT 1 FROM observations o WHERE o.id = @id::uuid AND o.folder_id = ANY(sqlc.arg('folders')::uuid[]))
  WHEN 'proposal' THEN EXISTS (SELECT 1 FROM proposals p JOIN dashboards d ON d.id = p.dashboard_id WHERE p.id = @id::uuid AND d.folder_id = ANY(sqlc.arg('folders')::uuid[]))
  WHEN 'agent' THEN EXISTS (SELECT 1 FROM agents a WHERE a.id = @id::uuid AND a.owner_id IS NOT NULL AND (@reader_admin::boolean OR (a.owner_kind = @reader_kind::text AND a.owner_id = @reader_id::uuid) OR EXISTS (SELECT 1 FROM observations ao WHERE ao.id = a.observation_id AND ao.folder_id = ANY(sqlc.arg('folders')::uuid[]))))
  ELSE false
END::boolean AS viewable;

-- name: KeyShareChatProposal :one
SELECT id FROM proposals WHERE id = @id FOR KEY SHARE;

-- name: KeyShareChatAgent :one
SELECT id FROM agents WHERE id = @id AND owner_id IS NOT NULL FOR KEY SHARE;

-- name: GetChat :one
SELECT c.*, v.subject_kind, v.proposal_id, v.agent_id, v.visibility, coalesce(owner.requested_by_name, '')::text AS owner_name, d.title AS dashboard_title
FROM chat_rows c
JOIN conversations v ON v.id = c.id
LEFT JOIN LATERAL (
  SELECT t.requested_by_name FROM runs t WHERE t.conversation_id = c.id ORDER BY t.created_at, t.id LIMIT 1
) owner ON true
LEFT JOIN dashboards d ON d.id = c.dashboard_id AND d.folder_id = ANY(sqlc.arg('folders')::uuid[])
WHERE c.id = @id
  AND (sqlc.narg('owner_id')::uuid IS NULL OR (c.owner_kind = sqlc.narg('owner_kind')::text AND c.owner_id = sqlc.narg('owner_id')::uuid));

-- name: TouchChat :one
WITH chat AS (
  UPDATE conversations SET last_message_at = clock_timestamp()
  WHERE conversations.id = @id AND EXISTS (
    SELECT 1 FROM chat_rows x WHERE x.id = conversations.id AND x.owner_kind = @owner_kind AND x.owner_id = @owner_id AND x.archived_at IS NULL)
  RETURNING conversations.id
)
SELECT x.* FROM chat_rows x JOIN chat ON chat.id = x.id;

-- name: TouchLatestDashboardChat :one
WITH latest AS (
  SELECT l.id FROM chat_rows l
  WHERE l.owner_kind = @owner_kind AND l.owner_id = @owner_id AND l.dashboard_id = @dashboard_id AND l.archived_at IS NULL
  ORDER BY l.last_turn_at DESC, l.id DESC
  LIMIT 1
), chat AS (
  UPDATE conversations SET last_message_at = clock_timestamp()
  WHERE conversations.id = (SELECT id FROM latest)
  RETURNING conversations.id
)
SELECT x.* FROM chat_rows x JOIN chat ON chat.id = x.id;

-- name: LockConversation :one
SELECT id FROM conversations WHERE id = @id FOR NO KEY UPDATE;

-- name: ArchiveChat :one
WITH chat AS (
  SELECT x.* FROM chat_rows x WHERE x.id = @id AND x.owner_kind = @owner_kind AND x.owner_id = @owner_id
), unqueued_messages AS (
  DELETE FROM messages m
  USING chat c
  WHERE m.conversation_id = c.id AND m.state = 'queued'
), archived_for_agent AS (
  UPDATE conversations v SET archived_at = coalesce(v.archived_at, clock_timestamp())
  FROM chat c
  WHERE v.id = c.id AND c.owner_kind = 'service_account'
), archived_for_owner AS (
  INSERT INTO person_state (user_id, kind, target_kind, target_id, archived_at)
  SELECT c.owner_id, 'archive', 'conversation', c.id, clock_timestamp() FROM chat c
  WHERE c.owner_kind = 'user'
  ON CONFLICT (workspace_id, user_id, kind, target_kind, target_id) DO NOTHING
), turns AS (
  INSERT INTO person_state (user_id, kind, target_kind, target_id, archived_at)
  SELECT r.requested_by_id, 'archive', 'run', r.id, clock_timestamp()
  FROM chat c JOIN runs r ON r.conversation_id = c.id
  WHERE r.requested_by_kind = 'user'
  ON CONFLICT (workspace_id, user_id, kind, target_kind, target_id) DO NOTHING
)
SELECT c.* FROM chat c;

-- name: SetChatSubjectDashboard :exec
UPDATE conversations SET subject_kind = 'dashboard', dashboard_id = @dashboard_id
WHERE conversations.id = @id AND conversations.visibility = 'private' AND conversations.dashboard_id IS NULL AND conversations.observation_id IS NULL
  AND conversations.proposal_id IS NULL AND conversations.agent_id IS NULL;

-- name: AttachRunChatToDashboard :exec
UPDATE conversations SET subject_kind = 'dashboard', dashboard_id = @dashboard_id
FROM runs r
WHERE r.id = @run_id AND conversations.id = r.conversation_id AND conversations.visibility = 'private'
  AND conversations.dashboard_id IS NULL AND conversations.observation_id IS NULL
  AND conversations.proposal_id IS NULL AND conversations.agent_id IS NULL
  AND EXISTS (SELECT 1 FROM chat_rows x WHERE x.id = conversations.id AND x.owner_kind = @owner_kind AND x.owner_id = @owner_id);

-- name: ListChats :many
WITH c AS (
  SELECT r.id, r.owner_kind, r.owner_id, r.title, r.dashboard_id, r.observation_id, v.proposal_id, v.agent_id, v.subject_kind, v.responder_id, v.visibility,
    r.pinned_at, r.created_at, r.last_turn_at, r.scope
  FROM chat_rows r JOIN conversations v ON v.id = r.id
  WHERE r.archived_at IS NULL
    AND (sqlc.narg('owner_id')::uuid IS NULL OR (r.owner_kind = sqlc.narg('owner_kind')::text AND r.owner_id = sqlc.narg('owner_id')::uuid))
  UNION ALL
  SELECT v.id, ''::text, NULL::uuid, v.title, v.dashboard_id, v.observation_id, v.proposal_id, v.agent_id, v.subject_kind, v.responder_id, v.visibility,
    pin.pinned_at, v.created_at, v.last_message_at, v.scope
  FROM conversations v
  LEFT JOIN person_state pin ON pin.user_id = @reader_id::uuid AND pin.kind = 'pin' AND pin.target_kind = 'conversation' AND pin.target_id = v.id
  WHERE v.visibility = 'shared'
    AND NOT EXISTS (SELECT 1 FROM person_state a WHERE a.user_id = @reader_id::uuid AND a.kind = 'archive' AND a.target_kind = 'conversation' AND a.target_id = v.id)
    AND CASE v.subject_kind
      WHEN 'dashboard' THEN EXISTS (SELECT 1 FROM dashboards d WHERE d.id = v.dashboard_id AND d.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      WHEN 'observation' THEN EXISTS (SELECT 1 FROM observations o WHERE o.id = v.observation_id AND o.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      WHEN 'proposal' THEN EXISTS (SELECT 1 FROM proposals p JOIN dashboards d ON d.id = p.dashboard_id WHERE p.id = v.proposal_id AND d.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      WHEN 'agent' THEN EXISTS (SELECT 1 FROM agents a WHERE a.id = v.agent_id AND a.owner_id IS NOT NULL AND (@reader_admin::boolean OR (a.owner_kind = @reader_kind::text AND a.owner_id = @reader_id::uuid) OR EXISTS (SELECT 1 FROM observations ao WHERE ao.id = a.observation_id AND ao.folder_id = ANY(sqlc.arg('folders')::uuid[]))))
      ELSE false
    END
    AND (
      EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = v.id AND m.state = 'sent' AND m.author_kind = @reader_kind::text AND m.author_id = @reader_id::uuid)
      OR (@reader_kind::text = 'user' AND EXISTS (
        SELECT 1 FROM messages m CROSS JOIN LATERAL jsonb_array_elements(COALESCE(m.refs -> 'mentions', '[]'::jsonb)) AS e(mention)
        WHERE m.conversation_id = v.id AND m.state = 'sent' AND e.mention ->> 'kind' = 'user' AND e.mention ->> 'id' = @reader_id::text))
      OR EXISTS (SELECT 1 FROM runs t WHERE t.conversation_id = v.id AND t.requested_by_kind = @reader_kind::text AND t.requested_by_id = @reader_id::uuid))
)
SELECT c.*, turns.count AS turns, coalesce(first.prompt, '')::text AS first_prompt, coalesce(first.requested_by_name, '')::text AS owner_name,
  last.id AS last_turn_id, coalesce(last.state, '')::text AS last_turn_state, coalesce(last.prompt, '')::text AS last_turn_prompt,
  coalesce(last.investigation, false)::boolean AS last_turn_investigation, last.subject_observation_id AS last_turn_subject_observation_id,
  last.anchor AS last_turn_anchor, last.block_id AS last_turn_block_id,
  d.title AS dashboard_title,
  coalesce(CASE c.subject_kind WHEN 'dashboard' THEN d.title WHEN 'observation' THEN o.title WHEN 'proposal' THEN pr.title WHEN 'agent' THEN sa.name END, '')::text AS subject_title
FROM c
LEFT JOIN dashboards d ON d.id = c.dashboard_id AND d.folder_id = ANY(sqlc.arg('folders')::uuid[])
LEFT JOIN observations o ON o.id = c.observation_id AND o.folder_id = ANY(sqlc.arg('folders')::uuid[])
LEFT JOIN LATERAL (
  SELECT p.title FROM proposals p JOIN dashboards pd ON pd.id = p.dashboard_id
  WHERE p.id = c.proposal_id AND pd.folder_id = ANY(sqlc.arg('folders')::uuid[])
) pr ON true
LEFT JOIN agents sa ON sa.id = c.agent_id AND sa.owner_id IS NOT NULL
  AND (@reader_admin::boolean OR (sa.owner_kind = @reader_kind::text AND sa.owner_id = @reader_id::uuid) OR EXISTS (SELECT 1 FROM observations so WHERE so.id = sa.observation_id AND so.folder_id = ANY(sqlc.arg('folders')::uuid[])))
CROSS JOIN LATERAL (SELECT count(*) AS count FROM runs t WHERE t.conversation_id = c.id) turns
LEFT JOIN LATERAL (
  SELECT t.prompt, t.requested_by_name FROM run_rows t WHERE t.conversation_id = c.id ORDER BY t.created_at, t.id LIMIT 1
) first ON true
LEFT JOIN LATERAL (
  SELECT t.id, t.state, t.prompt, t.investigation, t.subject_observation_id, t.anchor, (t.input ->> 'block_id')::uuid AS block_id
  FROM run_rows t WHERE t.conversation_id = c.id ORDER BY t.created_at DESC, t.id DESC LIMIT 1
) last ON true
WHERE (sqlc.narg('dashboard_id')::uuid IS NULL OR c.dashboard_id = sqlc.narg('dashboard_id')::uuid)
  AND (sqlc.narg('observation_id')::uuid IS NULL OR c.observation_id = sqlc.narg('observation_id')::uuid)
  AND (sqlc.narg('subject_kind')::text IS NULL OR (c.subject_kind = sqlc.narg('subject_kind')::text
    AND (sqlc.narg('subject_id')::uuid IS NULL OR coalesce(c.dashboard_id, c.observation_id, c.proposal_id, c.agent_id) = sqlc.narg('subject_id')::uuid)))
  AND (sqlc.narg('visibility')::text IS NULL OR c.visibility = sqlc.narg('visibility')::text)
  AND (sqlc.narg('mine')::boolean IS NULL
    OR (c.visibility = 'shared' OR (c.owner_kind = @reader_kind::text AND c.owner_id = @reader_id::uuid)) = sqlc.narg('mine')::boolean)
  AND (sqlc.narg('saved_agent')::uuid IS NULL OR c.agent_id = sqlc.narg('saved_agent')::uuid OR c.responder_id = sqlc.narg('saved_agent')::uuid)
  AND (sqlc.narg('pinned')::boolean IS NULL OR (c.pinned_at IS NOT NULL) = sqlc.narg('pinned')::boolean)
  AND (sqlc.narg('pattern')::text IS NULL OR c.title ILIKE sqlc.narg('pattern')::text OR EXISTS (
    SELECT 1 FROM run_rows t WHERE t.conversation_id = c.id AND t.prompt ILIKE sqlc.narg('pattern')::text))
  AND (sqlc.narg('cursor_at')::timestamptz IS NULL
    OR ((@pinned_first::boolean AND c.pinned_at IS NOT NULL) = @cursor_pinned::boolean
      AND (c.last_turn_at, c.id) < (sqlc.narg('cursor_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
    OR (@cursor_pinned::boolean AND NOT (@pinned_first::boolean AND c.pinned_at IS NOT NULL)))
ORDER BY (@pinned_first::boolean AND c.pinned_at IS NOT NULL) DESC, c.last_turn_at DESC, c.id DESC
LIMIT @row_limit OFFSET @row_offset;

-- name: CountChats :one
WITH c AS (
  SELECT r.id, r.owner_kind, r.owner_id, r.title, r.dashboard_id, r.observation_id, v.proposal_id, v.agent_id, v.subject_kind, v.responder_id, v.visibility,
    r.pinned_at
  FROM chat_rows r JOIN conversations v ON v.id = r.id
  WHERE r.archived_at IS NULL
    AND (sqlc.narg('owner_id')::uuid IS NULL OR (r.owner_kind = sqlc.narg('owner_kind')::text AND r.owner_id = sqlc.narg('owner_id')::uuid))
  UNION ALL
  SELECT v.id, ''::text, NULL::uuid, v.title, v.dashboard_id, v.observation_id, v.proposal_id, v.agent_id, v.subject_kind, v.responder_id, v.visibility,
    pin.pinned_at
  FROM conversations v
  LEFT JOIN person_state pin ON pin.user_id = @reader_id::uuid AND pin.kind = 'pin' AND pin.target_kind = 'conversation' AND pin.target_id = v.id
  WHERE v.visibility = 'shared'
    AND NOT EXISTS (SELECT 1 FROM person_state a WHERE a.user_id = @reader_id::uuid AND a.kind = 'archive' AND a.target_kind = 'conversation' AND a.target_id = v.id)
    AND CASE v.subject_kind
      WHEN 'dashboard' THEN EXISTS (SELECT 1 FROM dashboards d WHERE d.id = v.dashboard_id AND d.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      WHEN 'observation' THEN EXISTS (SELECT 1 FROM observations o WHERE o.id = v.observation_id AND o.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      WHEN 'proposal' THEN EXISTS (SELECT 1 FROM proposals p JOIN dashboards d ON d.id = p.dashboard_id WHERE p.id = v.proposal_id AND d.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      WHEN 'agent' THEN EXISTS (SELECT 1 FROM agents a WHERE a.id = v.agent_id AND a.owner_id IS NOT NULL AND (@reader_admin::boolean OR (a.owner_kind = @reader_kind::text AND a.owner_id = @reader_id::uuid) OR EXISTS (SELECT 1 FROM observations ao WHERE ao.id = a.observation_id AND ao.folder_id = ANY(sqlc.arg('folders')::uuid[]))))
      ELSE false
    END
    AND (
      EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = v.id AND m.state = 'sent' AND m.author_kind = @reader_kind::text AND m.author_id = @reader_id::uuid)
      OR (@reader_kind::text = 'user' AND EXISTS (
        SELECT 1 FROM messages m CROSS JOIN LATERAL jsonb_array_elements(COALESCE(m.refs -> 'mentions', '[]'::jsonb)) AS e(mention)
        WHERE m.conversation_id = v.id AND m.state = 'sent' AND e.mention ->> 'kind' = 'user' AND e.mention ->> 'id' = @reader_id::text))
      OR EXISTS (SELECT 1 FROM runs t WHERE t.conversation_id = v.id AND t.requested_by_kind = @reader_kind::text AND t.requested_by_id = @reader_id::uuid))
)
SELECT count(*) FROM c
WHERE (sqlc.narg('dashboard_id')::uuid IS NULL OR c.dashboard_id = sqlc.narg('dashboard_id')::uuid)
  AND (sqlc.narg('observation_id')::uuid IS NULL OR c.observation_id = sqlc.narg('observation_id')::uuid)
  AND (sqlc.narg('subject_kind')::text IS NULL OR (c.subject_kind = sqlc.narg('subject_kind')::text
    AND (sqlc.narg('subject_id')::uuid IS NULL OR coalesce(c.dashboard_id, c.observation_id, c.proposal_id, c.agent_id) = sqlc.narg('subject_id')::uuid)))
  AND (sqlc.narg('visibility')::text IS NULL OR c.visibility = sqlc.narg('visibility')::text)
  AND (sqlc.narg('mine')::boolean IS NULL
    OR (c.visibility = 'shared' OR (c.owner_kind = @reader_kind::text AND c.owner_id = @reader_id::uuid)) = sqlc.narg('mine')::boolean)
  AND (sqlc.narg('saved_agent')::uuid IS NULL OR c.agent_id = sqlc.narg('saved_agent')::uuid OR c.responder_id = sqlc.narg('saved_agent')::uuid)
  AND (sqlc.narg('pinned')::boolean IS NULL OR (c.pinned_at IS NOT NULL) = sqlc.narg('pinned')::boolean)
  AND (sqlc.narg('pattern')::text IS NULL OR c.title ILIKE sqlc.narg('pattern')::text OR EXISTS (
    SELECT 1 FROM run_rows t WHERE t.conversation_id = c.id AND t.prompt ILIKE sqlc.narg('pattern')::text));

-- name: ListChatActivity :many
SELECT q.id::uuid AS chat_id, th.total, th.running, th.open, th.resolved, p.kinds, p.ids, p.names, p.agent_kinds, p.clients
FROM unnest(@chat_ids::uuid[]) AS q(id)
CROSS JOIN LATERAL (
  SELECT count(*)::integer AS total,
    count(*) FILTER (WHERE t.running)::integer AS running,
    count(*) FILTER (WHERE t.resolved_at IS NULL)::integer AS open,
    count(*) FILTER (WHERE t.resolved_at IS NOT NULL)::integer AS resolved
  FROM (
    SELECT m.resolved_at,
      EXISTS (SELECT 1 FROM runs r WHERE r.conversation_id = m.conversation_id AND r.thread_id = m.id AND r.state IN ('queued', 'running')) AS running
    FROM messages m
    WHERE m.conversation_id = q.id AND m.thread_id IS NULL AND m.state = 'sent' AND m.kind IN ('message', 'run')
      AND (EXISTS (SELECT 1 FROM card_threads ct WHERE ct.id = m.id)
        OR EXISTS (SELECT 1 FROM messages x WHERE x.conversation_id = m.conversation_id AND x.thread_id = m.id AND x.state = 'sent' AND x.kind IN ('message', 'run'))
        OR EXISTS (SELECT 1 FROM runs r WHERE r.conversation_id = m.conversation_id AND r.thread_id = m.id))
  ) t
) th
CROSS JOIN LATERAL (
  SELECT coalesce(array_agg(a.kind ORDER BY a.first_at, a.kind, a.id), '{}')::text[] AS kinds,
    coalesce(array_agg(a.id ORDER BY a.first_at, a.kind, a.id), '{}')::uuid[] AS ids,
    coalesce(array_agg(a.name ORDER BY a.first_at, a.kind, a.id), '{}')::text[] AS names,
    coalesce(array_agg(a.agent_kind ORDER BY a.first_at, a.kind, a.id), '{}')::text[] AS agent_kinds,
    coalesce(array_agg(a.client ORDER BY a.first_at, a.kind, a.id), '{}')::text[] AS clients
  FROM (
    SELECT w.kind, w.id, min(w.created_at) AS first_at,
      (array_agg(w.name ORDER BY w.created_at DESC, w.message_id DESC))[1] AS name,
      coalesce(max(w.agent_kind), '')::text AS agent_kind,
      coalesce((array_agg(w.client ORDER BY w.created_at DESC, w.message_id DESC) FILTER (WHERE w.client IS NOT NULL))[1], '')::text AS client
    FROM (
      SELECT m.id AS message_id, m.created_at,
        (CASE WHEN ra.run_id IS NOT NULL THEN 'agent' ELSE m.author_kind END)::text AS kind,
        (CASE WHEN ra.run_id IS NOT NULL THEN ra.agent_id ELSE m.author_id END)::uuid AS id,
        coalesce(ra.name, ai.name, m.author_name)::text AS name,
        coalesce(ra.kind, ai.kind)::text AS agent_kind,
        m.origin_client AS client
      FROM (
        SELECT x.id, x.created_at, x.run_id, x.author_kind, x.author_id, x.author_name, x.origin_client
        FROM messages x
        WHERE x.conversation_id = q.id AND x.state = 'sent' AND x.kind IN ('message', 'run')
        ORDER BY x.created_at DESC, x.id DESC
        LIMIT @recent_messages::integer
      ) m
      LEFT JOIN run_agents ra ON ra.run_id = m.run_id
      LEFT JOIN agent_identities ai ON m.run_id IS NULL AND m.author_kind = 'agent' AND ai.agent_id = m.author_id
    ) w
    GROUP BY w.kind, w.id
    ORDER BY min(w.created_at), w.kind, w.id
    LIMIT @participant_limit::integer
  ) a
) p;

-- name: ListChatRequests :many
SELECT * FROM run_rows WHERE conversation_id = @chat_id ORDER BY created_at, id;

-- name: DeleteChatsEmptiedByDashboardDelete :one
WITH emptied AS (
  SELECT v.id FROM conversations v
  WHERE v.visibility = 'private' AND v.dashboard_id = @dashboard_id
    AND NOT EXISTS (SELECT 1 FROM runs r WHERE r.conversation_id = v.id AND r.dashboard_id IS DISTINCT FROM @dashboard_id)
), threads_cleared AS (
  UPDATE runs r SET thread_id = NULL FROM emptied g WHERE r.conversation_id = g.id AND r.thread_id IS NOT NULL
), conversations_gone AS (
  DELETE FROM conversations v USING emptied g WHERE v.id = g.id
)
SELECT count(*) AS deleted FROM emptied;

-- name: GetOwnChatScope :one
SELECT scope FROM chat_rows
WHERE id = @id AND owner_kind = @owner_kind AND owner_id = @owner_id AND archived_at IS NULL;

-- name: SetChatScope :one
WITH chat AS (
  UPDATE conversations SET scope = sqlc.narg('scope')::jsonb
  WHERE conversations.id = @id AND EXISTS (
    SELECT 1 FROM chat_rows x WHERE x.id = conversations.id AND x.owner_kind = @owner_kind AND x.owner_id = @owner_id AND x.archived_at IS NULL)
  RETURNING conversations.id
)
SELECT x.* FROM chat_rows x JOIN chat ON chat.id = x.id;
