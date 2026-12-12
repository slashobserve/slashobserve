-- name: StarDashboard :one
WITH d AS (SELECT x.id FROM dashboards x WHERE x.id = @dashboard_id FOR KEY SHARE),
ins AS (
  INSERT INTO person_state (user_id, kind, target_kind, target_id)
  SELECT @user_id, 'star', 'dashboard', d.id FROM d
  ON CONFLICT (workspace_id, user_id, kind, target_kind, target_id) DO NOTHING
)
SELECT EXISTS (SELECT 1 FROM d)::boolean AS found;

-- name: UnstarDashboard :exec
DELETE FROM person_state
WHERE kind = 'star' AND target_kind = 'dashboard' AND user_id = @user_id AND target_id = @dashboard_id;

-- name: DeleteDashboardStars :exec
DELETE FROM person_state WHERE kind = 'star' AND target_kind = 'dashboard' AND target_id = @dashboard_id;

-- name: ListStars :many
SELECT d.id, d.title, d.folder_id, f.title AS folder_title, s.created_at AS starred_at
FROM person_state s
JOIN dashboards d ON d.id = s.target_id
JOIN folders f ON f.id = d.folder_id
WHERE s.kind = 'star' AND s.target_kind = 'dashboard' AND s.user_id = @user_id
  AND d.folder_id = ANY(@folders::uuid[])
ORDER BY s.created_at DESC, d.id
LIMIT 200;

-- name: GetHomeDashboard :one
SELECT h.target_id AS dashboard_id, h.created_at AS set_at, d.title AS dashboard_title
FROM person_state h
LEFT JOIN dashboards d ON d.id = h.target_id
WHERE h.kind = 'home' AND h.user_id = @user_id;

-- name: SetHomeDashboard :exec
INSERT INTO person_state (user_id, kind, target_kind, target_id) VALUES (@user_id, 'home', 'dashboard', @dashboard_id)
ON CONFLICT (workspace_id, user_id) WHERE kind = 'home' DO UPDATE
SET target_id = EXCLUDED.target_id, created_at = now(), updated_at = now();

-- name: ClearHomeDashboard :exec
DELETE FROM person_state WHERE kind = 'home' AND user_id = @user_id;

-- name: MarkInboxRead :exec
WITH moved AS (
  INSERT INTO person_state (user_id, kind, read_xid, read_seq)
  VALUES (@user_id::uuid, 'inbox_cursor', @read_xid::xid8, @read_seq::bigint)
  ON CONFLICT (workspace_id, user_id) WHERE kind = 'inbox_cursor' DO UPDATE
  SET read_xid = EXCLUDED.read_xid, read_seq = EXCLUDED.read_seq, updated_at = now()
  WHERE (person_state.read_xid, person_state.read_seq) < (EXCLUDED.read_xid, EXCLUDED.read_seq)
  RETURNING read_xid, read_seq
)
DELETE FROM person_state s
USING activity a, moved
WHERE s.kind = 'inbox_item' AND s.user_id = @user_id::uuid AND NOT s.done AND a.seq = s.seq AND (a.xid, a.seq) <= (moved.read_xid, moved.read_seq);

-- name: SetInboxItemUnread :exec
INSERT INTO person_state (user_id, kind, seq, unread, done)
VALUES (@user_id::uuid, 'inbox_item', @seq::bigint, @unread::boolean, false)
ON CONFLICT (workspace_id, user_id, seq) WHERE kind = 'inbox_item' DO UPDATE
SET unread = EXCLUDED.unread, done = person_state.done AND NOT EXCLUDED.unread, updated_at = now();

-- name: SetInboxItemDone :exec
INSERT INTO person_state (user_id, kind, seq, unread, done)
VALUES (@user_id::uuid, 'inbox_item', @seq::bigint, false, true)
ON CONFLICT (workspace_id, user_id, seq) WHERE kind = 'inbox_item' DO UPDATE SET unread = false, done = true, updated_at = now();

-- name: ReopenInboxItem :exec
UPDATE person_state SET done = false, updated_at = now()
WHERE kind = 'inbox_item' AND user_id = @user_id::uuid AND seq = @seq::bigint;

-- name: MarkThreadRead :execrows
INSERT INTO person_state (user_id, kind, target_kind, target_id, read_at)
SELECT u.id, 'read', CASE WHEN mp.message_id IS NULL THEN 'conversation' ELSE 'message' END, coalesce(mp.message_id, mp.conversation_id), clock_timestamp()
FROM users u, thread_homes mp
WHERE u.id = @user_id::uuid AND mp.thread_id = @thread_id::uuid
ON CONFLICT (workspace_id, user_id, kind, target_kind, target_id) DO UPDATE SET read_at = EXCLUDED.read_at, updated_at = now();

-- name: UnreadThreads :many
SELECT mp.thread_id AS id
FROM thread_homes mp
WHERE mp.thread_id = ANY(@thread_ids::uuid[])
  AND EXISTS (
    SELECT 1 FROM messages m
    WHERE m.id IN (SELECT thread_message_ids(mp.thread_id)) AND m.kind IN ('message', 'run') AND m.state = 'sent'
      AND NOT (m.run_id IS NULL AND m.author_kind = @reader_kind::text AND m.author_id = @reader_id::uuid)
      AND m.created_at > greatest(
        coalesce((SELECT r.read_at FROM person_state r
          WHERE r.kind = 'read' AND r.user_id = @reader_id::uuid
            AND r.target_kind = CASE WHEN mp.message_id IS NULL THEN 'conversation' ELSE 'message' END
            AND r.target_id = coalesce(mp.message_id, mp.conversation_id)), '-infinity'::timestamptz),
        (SELECT u.threads_seen_since FROM users u WHERE u.id = @reader_id::uuid)
      )
  );

-- name: DeleteThreadReads :exec
DELETE FROM person_state p
USING thread_homes mp
WHERE mp.thread_id = @thread_id::uuid AND p.kind = 'read'
  AND p.target_kind = CASE WHEN mp.message_id IS NULL THEN 'conversation' ELSE 'message' END
  AND p.target_id = coalesce(mp.message_id, mp.conversation_id);
