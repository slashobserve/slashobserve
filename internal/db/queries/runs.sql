-- name: LockRunsForDashboard :exec
SELECT pg_advisory_xact_lock(hashtextextended('runs:dashboard:' || CAST(@dashboard_id::uuid AS text), 0));

-- name: LockRunQueue :exec
SELECT pg_advisory_xact_lock(hashtextextended(@key::text, 0));

-- name: LockRunSession :exec
SELECT pg_advisory_xact_lock(hashtextextended('runs:session:' || CAST(@id::uuid AS text), 0));

-- name: LockRun :one
SELECT id FROM runs WHERE id = @id FOR NO KEY UPDATE;

-- name: GetRun :one
SELECT * FROM run_rows WHERE id = @id;

-- name: GetRuns :many
SELECT * FROM run_rows r WHERE r.id = ANY(@ids::uuid[]) ORDER BY r.created_at, r.id;

-- name: CountActiveDashboardApplies :one
SELECT count(*) FROM runs
WHERE dashboard_id = @dashboard_id AND intent = 'apply' AND state IN ('queued', 'running', 'canceling');

-- name: InsertRun :one
WITH chosen AS (
  SELECT coalesce(sqlc.narg('agent_id')::uuid, (SELECT a.id FROM agents a WHERE a.builtin AND a.owner_id IS NULL)) AS id
)
INSERT INTO runs (
  id, conversation_id, message_id, thread_id, kind, intent, agent_id, agent_kind, agent_name, requested_by_kind, requested_by_id, requested_by_name, origin,
  dashboard_id, applies_run_id, continues_id, rerun_of, model, effort, input, conclude_requested_at
)
SELECT
  coalesce(sqlc.narg('id')::uuid, gen_random_uuid()), sqlc.narg('conversation_id')::uuid, sqlc.narg('message_id')::uuid, sqlc.narg('thread_id')::uuid, @kind::text, @intent::text,
  chosen.id, i.kind, i.name, @requested_by_kind::text, @requested_by_id::uuid, @requested_by_name::text, @origin::text,
  sqlc.narg('dashboard_id')::uuid, sqlc.narg('applies_run_id')::uuid, sqlc.narg('continues_id')::uuid, sqlc.narg('rerun_of')::uuid,
  sqlc.narg('model')::text, sqlc.narg('effort')::text, @input::jsonb, CASE WHEN @conclude::boolean THEN clock_timestamp() END
FROM chosen
LEFT JOIN agent_identities i ON i.agent_id = chosen.id
RETURNING id;

-- name: AgentOfAssignee :one
SELECT a.id FROM agents a
WHERE (@kind::text = 'grant' AND a.grant_id = @id::uuid) OR (@kind::text = 'service_account' AND a.service_account_id = @id::uuid)
  OR (@kind::text = 'a2a' AND a.id = @id::uuid AND a.protocol = 'a2a');

-- name: InsertAgentOfAssignee :one
WITH named AS (
  SELECT coalesce(
    (SELECT c.name FROM oauth_grants g JOIN oauth_clients c ON c.id = g.client_id WHERE @kind::text = 'grant' AND g.id = @id::uuid),
    (SELECT s.name FROM service_accounts s WHERE @kind::text = 'service_account' AND s.id = @id::uuid),
    'Connected agent')::text AS base
)
INSERT INTO agents (name, owner_kind, cost_cap_usd, grant_id, service_account_id)
SELECT CASE WHEN NOT @suffixed::boolean AND NOT EXISTS (SELECT 1 FROM agents a WHERE lower(a.name) = lower(n.base)) THEN n.base
    ELSE left(n.base, 100) || ' (' || left(CAST(@id::uuid AS text), 8) || ')' END,
  'user', 1,
  CASE WHEN @kind::text = 'grant' THEN @id::uuid END,
  CASE WHEN @kind::text = 'service_account' THEN @id::uuid END
FROM named n
ON CONFLICT DO NOTHING
RETURNING id;

-- name: ObserverAgent :one
SELECT id FROM agents WHERE builtin AND owner_id IS NULL;

-- name: GetRunApplyingFinding :one
SELECT * FROM run_rows
WHERE applies_run_id = (SELECT f.run_id FROM run_answers f WHERE f.id = @finding_id)
  AND state IN ('queued', 'running', 'canceling', 'succeeded');

-- name: RunOfFinding :one
SELECT f.run_id::uuid AS run_id FROM run_answers f WHERE f.id = @finding_id;

-- name: ClaimRun :one
WITH running AS (
  SELECT b.requested_by_kind, b.requested_by_id, count(*) AS runs FROM runs b
  WHERE b.state IN ('running', 'canceling') AND b.lease_until >= clock_timestamp()
  GROUP BY b.requested_by_kind, b.requested_by_id
), picked AS (
  SELECT r.id, (r.started_at IS NULL) AS first_claim FROM runs r
  LEFT JOIN running ON running.requested_by_kind = r.requested_by_kind AND running.requested_by_id = r.requested_by_id
  WHERE r.state IN ('queued', 'running', 'canceling')
    AND r.state = ANY(@from_states::text[])
    AND (r.state = 'queued' OR r.lease_until < clock_timestamp())
    AND r.cancel_requested_at IS NULL
    AND NOT run_saved(r.id)
    AND r.attempt < @max_attempts::integer
    AND CASE @assigned_kind::text
      WHEN 'builtin' THEN r.agent_id IS NULL OR EXISTS (SELECT 1 FROM agents a WHERE a.id = r.agent_id AND a.grant_id IS NULL AND a.service_account_id IS NULL AND a.protocol = 'mcp')
      WHEN 'grant' THEN EXISTS (SELECT 1 FROM agents a WHERE a.id = r.agent_id AND a.grant_id = sqlc.narg('assigned_id')::uuid)
      WHEN 'service_account' THEN EXISTS (SELECT 1 FROM agents a WHERE a.id = r.agent_id AND a.service_account_id = sqlc.narg('assigned_id')::uuid)
      WHEN 'a2a' THEN r.agent_id = sqlc.narg('assigned_id')::uuid
        AND EXISTS (SELECT 1 FROM agents a WHERE a.id = r.agent_id AND a.protocol = 'a2a')
        AND (SELECT count(*) FROM runs o WHERE o.agent_id = r.agent_id AND o.state IN ('running', 'canceling') AND o.id <> r.id) < @a2a_in_flight::integer
      ELSE false END
    AND (r.dashboard_id IS NULL OR r.intent <> 'apply' OR NOT EXISTS (
      SELECT 1 FROM runs o
      WHERE o.dashboard_id = r.dashboard_id AND o.state IN ('running', 'canceling') AND o.intent = 'apply' AND o.id <> r.id
    ))
    AND (r.conversation_id IS NULL
      OR NOT EXISTS (SELECT 1 FROM conversations cv WHERE cv.id = r.conversation_id AND cv.visibility = 'private')
      OR NOT EXISTS (
        SELECT 1 FROM runs e
        WHERE e.conversation_id = r.conversation_id AND e.state IN ('queued', 'running', 'canceling') AND (e.created_at, e.id) < (r.created_at, r.id)
          AND NOT (e.state = 'queued' AND e.cancel_requested_at IS NOT NULL)
      ))
  ORDER BY coalesce(running.runs, 0), r.created_at, r.id
  FOR UPDATE OF r SKIP LOCKED
  LIMIT 1
), claimed AS (
  UPDATE runs
  SET state = 'running',
    attempt = attempt + 1,
    claim_epoch = claim_epoch + 1,
    lease_until = clock_timestamp() + make_interval(secs => @lease_seconds::double precision),
    started_at = coalesce(started_at, clock_timestamp()),
    last_event_seq = last_event_seq + 1
  FROM picked
  WHERE runs.id = picked.id
  RETURNING runs.workspace_id, runs.id, runs.last_event_seq, runs.claim_epoch, runs.attempt, picked.first_claim
), recorded AS (
  INSERT INTO run_events (workspace_id, run_id, seq, kind, data)
  SELECT c.workspace_id, c.id, c.last_event_seq, 'state',
    jsonb_build_object('state', 'running', 'claimed_by', @claimed_by::text, 'claim_epoch', c.claim_epoch, 'attempt', c.attempt)
  FROM claimed c
)
SELECT id, first_claim::boolean AS first_claim FROM claimed;

-- name: RenewRunLease :one
UPDATE runs
SET lease_until = clock_timestamp() + make_interval(secs => @lease_seconds::double precision)
WHERE id = @id AND state IN ('running', 'canceling') AND claim_epoch = @claim_epoch
RETURNING cancel_requested_at, conclude_requested_at;

-- name: RequestRunConclude :one
UPDATE runs
SET conclude_requested_at = coalesce(conclude_requested_at, clock_timestamp())
WHERE id = @id AND state = ANY(@from_states::text[]) AND kind = 'investigate' AND cancel_requested_at IS NULL
RETURNING id;

-- name: LockExhaustedRuns :many
SELECT r.id FROM runs r
WHERE r.state IN ('running', 'canceling') AND r.state = ANY(@from_states::text[])
  AND r.lease_until < clock_timestamp() AND (r.attempt >= @max_attempts::integer OR run_saved(r.id))
ORDER BY r.id
FOR NO KEY UPDATE OF r;

-- name: LockCanceledRuns :many
SELECT r.id FROM runs r
WHERE r.state IN ('queued', 'running', 'canceling') AND r.state = ANY(@from_states::text[])
  AND r.cancel_requested_at IS NOT NULL
  AND (r.state = 'queued' OR r.lease_until IS NULL OR r.lease_until < clock_timestamp())
ORDER BY r.id
FOR NO KEY UPDATE OF r;

-- name: LockHeldRunToSettle :one
SELECT r.id FROM runs r
WHERE r.id = @id AND r.claim_epoch = @claim_epoch AND r.state = ANY(@from_states::text[]) AND r.cancel_requested_at IS NOT NULL
FOR NO KEY UPDATE OF r;

-- name: LockUnclaimedRuns :many
SELECT r.id FROM runs r
WHERE r.state IN ('queued', 'running', 'canceling')
  AND r.state = ANY(@from_states::text[])
  AND EXISTS (SELECT 1 FROM agents a WHERE a.id = r.agent_id AND (a.grant_id IS NOT NULL OR a.service_account_id IS NOT NULL OR a.protocol <> 'mcp'))
  AND r.cancel_requested_at IS NULL
  AND (r.state = 'queued' OR r.lease_until < clock_timestamp())
  AND greatest(r.created_at, coalesce(r.lease_until, r.created_at)) < clock_timestamp() - make_interval(secs => @unclaimed_seconds::double precision)
ORDER BY r.id
FOR NO KEY UPDATE OF r;

-- name: LockQueuedBuiltInRuns :many
SELECT r.id, (r.cancel_requested_at IS NOT NULL)::boolean AS cancel_requested FROM runs r
WHERE r.state = 'queued'
  AND (r.agent_id IS NULL OR EXISTS (SELECT 1 FROM agents a WHERE a.id = r.agent_id AND a.grant_id IS NULL AND a.service_account_id IS NULL AND a.protocol = 'mcp'))
ORDER BY r.id
FOR NO KEY UPDATE OF r;

-- name: EndRuns :many
UPDATE runs r
SET state = CASE WHEN s.kept THEN 'succeeded' ELSE @ended_state::text END,
  intent = CASE WHEN s.dashboard_id IS NOT NULL THEN 'apply' ELSE r.intent END,
  dashboard_id = coalesce(r.dashboard_id, s.dashboard_id),
  error = CASE WHEN s.kept THEN NULL ELSE sqlc.narg('error')::text END,
  failure_code = CASE WHEN s.kept THEN NULL ELSE sqlc.narg('failure_code')::text END,
  usage = coalesce(sqlc.narg('usage')::jsonb, r.usage),
  lease_until = NULL,
  finished_at = clock_timestamp()
FROM (
  SELECT x.id, run_saved(x.id) AS kept,
    (SELECT v.dashboard_id FROM dashboard_versions v JOIN runs q ON q.id = v.run_id
      WHERE v.run_id = x.id AND (q.dashboard_id IS NULL OR v.dashboard_id = q.dashboard_id)
      ORDER BY v.version DESC LIMIT 1) AS dashboard_id
  FROM unnest(@ids::uuid[]) AS x(id)
) s
WHERE r.id = s.id
RETURNING r.id;

-- name: LockRunToCancel :one
SELECT r.id, r.state AS prior_state, (r.cancel_requested_at IS NULL)::boolean AS first_request,
  (r.state = 'queued' OR r.lease_until IS NULL OR r.lease_until < clock_timestamp())::boolean AS finishes
FROM runs r
WHERE r.id = @id AND r.state = ANY(@from_states::text[]) AND r.intent <> 'suggest'
FOR UPDATE OF r;

-- name: RequestRunCancel :exec
WITH requested AS (
  UPDATE runs
  SET cancel_requested_at = coalesce(cancel_requested_at, clock_timestamp()),
    state = CASE WHEN @finishes::boolean THEN state ELSE 'canceling' END,
    last_event_seq = last_event_seq + CASE WHEN @first_request::boolean THEN 1 ELSE 0 END
  WHERE id = @id
  RETURNING workspace_id, id, last_event_seq
)
INSERT INTO run_events (workspace_id, run_id, seq, kind, data)
SELECT q.workspace_id, q.id, q.last_event_seq, 'state',
  jsonb_build_object('state', 'canceling', 'by', jsonb_build_object('kind', @by_kind::text, 'id', @by_id::uuid, 'name', @by_name::text))
FROM requested q
WHERE @first_request::boolean;

-- name: CountQueuedRunsBefore :one
SELECT count(*) FROM runs
WHERE state = 'queued' AND (created_at, id) < (@created_at::timestamptz, @id::uuid);

-- name: SucceedRun :one
WITH done AS (
  UPDATE runs r
  SET state = 'succeeded',
    intent = 'apply',
    usage = sqlc.narg('usage')::jsonb,
    dashboard_id = coalesce(r.dashboard_id, (
      SELECT v.dashboard_id FROM dashboard_versions v WHERE v.run_id = r.id ORDER BY v.version DESC LIMIT 1)),
    lease_until = NULL,
    finished_at = clock_timestamp()
  WHERE r.id = @id AND r.state = ANY(@from_states::text[]) AND r.claim_epoch = @claim_epoch
  RETURNING r.id
)
SELECT id FROM done;

-- name: FailRun :one
UPDATE runs
SET state = 'failed',
  error = @error::text,
  failure_code = sqlc.narg('failure_code')::text,
  usage = sqlc.narg('usage')::jsonb,
  lease_until = NULL,
  finished_at = clock_timestamp()
WHERE id = @id AND state = ANY(@from_states::text[]) AND claim_epoch = @claim_epoch
RETURNING id;

-- name: LockHeldRun :one
SELECT id FROM runs
WHERE id = @id AND state = ANY(@from_states::text[]) AND claim_epoch = @claim_epoch
FOR NO KEY UPDATE;

-- name: ReleaseRun :one
WITH released AS (
  UPDATE runs
  SET state = 'queued', attempt = attempt - 1, lease_until = NULL,
    last_event_seq = last_event_seq + CASE WHEN @check_failed::boolean THEN 1 ELSE 0 END
  WHERE id = @id AND state = ANY(@from_states::text[]) AND claim_epoch = @claim_epoch AND NOT run_saved(id)
  RETURNING workspace_id, id, last_event_seq
), noted AS (
  INSERT INTO run_events (workspace_id, run_id, seq, kind, data)
  SELECT workspace_id, id, last_event_seq, 'note', '{"check_failures": 1}'::jsonb FROM released WHERE @check_failed::boolean
)
SELECT id FROM released;

-- name: ParkRun :one
UPDATE runs
SET state = 'input_required', lease_until = NULL
WHERE id = @id AND state = ANY(@from_states::text[]) AND claim_epoch = @claim_epoch AND cancel_requested_at IS NULL AND NOT run_saved(id)
RETURNING id;

-- name: LockParkedRunInThread :one
SELECT r.id FROM runs r
WHERE r.state = 'input_required' AND r.agent_id = @agent_id::uuid AND r.conversation_id = @conversation_id::uuid AND r.thread_id = @thread_id::uuid
ORDER BY r.created_at DESC, r.id DESC
LIMIT 1
FOR NO KEY UPDATE OF r;

-- name: LockParkedRunInThreadNow :one
SELECT r.id FROM runs r
WHERE r.state = 'input_required' AND r.agent_id = @agent_id::uuid AND r.conversation_id = @conversation_id::uuid AND r.thread_id = @thread_id::uuid
ORDER BY r.created_at DESC, r.id DESC
LIMIT 1
FOR NO KEY UPDATE OF r NOWAIT;

-- name: ResumeRun :one
UPDATE runs
SET state = 'queued', attempt = attempt - 1,
  session = coalesce(session, '{}'::jsonb) || jsonb_build_object('reply', jsonb_build_object('message_id', @message_id::uuid, 'text', @reply::text))
WHERE id = @id AND state = ANY(@from_states::text[]) AND cancel_requested_at IS NULL
RETURNING id;

-- name: GetRunReply :one
SELECT coalesce(session -> 'reply', 'null'::jsonb)::jsonb AS reply FROM runs
WHERE id = @id AND claim_epoch = @claim_epoch;

-- name: GetDashboardRun :one
SELECT * FROM run_rows WHERE id = @id AND dashboard_id = @dashboard_id AND intent = 'apply';

-- name: ListDashboardRuns :many
SELECT * FROM run_rows
WHERE dashboard_id = @dashboard_id AND intent = 'apply'
  AND (@reader_admin::boolean OR (requested_by_kind = @reader_kind AND requested_by_id = @reader_id::uuid) OR NOT run_answer_kept_with_admins(id, '{}'))
  AND (sqlc.narg('cursor_created_at')::timestamptz IS NULL
    OR (created_at, id) < (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: LatestRunsForComments :many
SELECT DISTINCT ON (r.input ->> 'comment_id') (r.input ->> 'comment_id')::uuid AS comment_id, r.id,
  (CASE r.state WHEN 'canceling' THEN 'running' WHEN 'canceled' THEN 'failed' ELSE r.state END)::text AS status
FROM runs r
WHERE r.input ? 'comment_id' AND r.input ->> 'comment_id' = ANY(ARRAY(SELECT unnest(@comment_ids::uuid[])::text))
ORDER BY r.input ->> 'comment_id', r.created_at DESC, r.id DESC;

-- name: CountActiveObserveRequestsBy :one
SELECT count(*) FROM runs r
WHERE r.kind = 'build' AND r.intent = 'ask' AND r.state IN ('queued', 'running', 'canceling') AND r.requested_by_id = @requested_by_id
  AND NOT EXISTS (SELECT 1 FROM conversations c WHERE c.id = r.conversation_id AND c.visibility = 'private' AND c.observation_id IS NOT NULL);

-- name: CountActiveObserveRequests :one
SELECT count(*) FROM runs r
WHERE r.kind = 'build' AND r.intent = 'ask' AND r.state IN ('queued', 'running', 'canceling')
  AND NOT EXISTS (SELECT 1 FROM conversations c WHERE c.id = r.conversation_id AND c.visibility = 'private' AND c.observation_id IS NOT NULL);

-- name: GetRunByClient :one
SELECT r.* FROM run_rows r
JOIN messages m ON m.id = r.message_id
WHERE m.author_kind = @requested_by_kind::text AND m.author_id = @requested_by_id::uuid AND m.client_id = @client_id::text
  AND r.requested_by_kind = @requested_by_kind::text AND r.requested_by_id = @requested_by_id::uuid;

-- name: GetRunSavedVersion :one
SELECT dashboard_id, version FROM dashboard_versions
WHERE run_id = @run_id
  AND (sqlc.narg('dashboard_id')::uuid IS NULL OR dashboard_id = sqlc.narg('dashboard_id')::uuid);

-- name: AppendRunStep :execrows
WITH next AS (
  UPDATE runs SET last_event_seq = last_event_seq + 1
  WHERE id = @id AND state IN ('running', 'canceling') AND claim_epoch = @claim_epoch::integer
  RETURNING workspace_id, id, last_event_seq
)
INSERT INTO run_events (workspace_id, run_id, seq, kind, tool, status, data)
SELECT n.workspace_id, n.id, n.last_event_seq, 'step', sqlc.narg('tool')::text, sqlc.narg('status')::text, @data::jsonb FROM next n;

-- name: SeedRunStep :execrows
WITH next AS (
  UPDATE runs SET last_event_seq = last_event_seq + 1
  WHERE id = @id AND state = 'queued'
  RETURNING workspace_id, id, last_event_seq
)
INSERT INTO run_events (workspace_id, run_id, seq, kind, tool, status, data)
SELECT n.workspace_id, n.id, n.last_event_seq, 'step', sqlc.narg('tool')::text, sqlc.narg('status')::text, @data::jsonb FROM next n;

-- name: ListRunEvents :many
SELECT seq, kind, coalesce(tool, '')::text AS tool, coalesce(status, '')::text AS status, data, at
FROM run_events WHERE run_id = @run_id
ORDER BY seq;

-- name: ListRunStepsForUpdate :many
SELECT e.seq, e.at, e.tool, e.status, e.data FROM run_events e
JOIN runs r ON r.id = e.run_id
WHERE e.run_id = @id AND e.kind = 'step' AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer
ORDER BY e.seq
FOR UPDATE OF e;

-- name: SetRunStepData :execrows
UPDATE run_events e SET data = @data::jsonb
FROM runs r
WHERE e.run_id = @id AND e.seq = @seq AND e.at = @at AND e.kind = 'step'
  AND r.id = e.run_id AND r.state IN ('running', 'canceling') AND r.claim_epoch = @claim_epoch::integer;

-- name: ListRunsBy :many
SELECT r.id, r.intent, r.kind, r.investigation, r.trigger, r.prompt, r.dashboard_id, r.input, r.status, r.state, r.result_kind, r.attempts, r.result_version, r.error,
  r.created_at, r.started_at, r.finished_at,
  r.failure_code, r.build_saved_at, r.continues_id,
  r.title, r.pinned_at, r.observation_id, r.chat_id,
  r.comment_id, r.thread_message_id, r.subject_observation_id,
  r.committed_kind, r.committed_version, r.committed_dashboard_id, r.conclude_requested_at,
  r.requested_by_kind, r.requested_by_id, r.requested_by_name,
  ch.observation_id AS chat_observation_id,
  d.title AS dashboard_title,
  o.title AS observation_title,
  f.id AS finding_id
FROM run_rows r
LEFT JOIN conversations ch ON ch.id = r.chat_id AND ch.visibility = 'private'
LEFT JOIN dashboards d ON d.id = r.dashboard_id AND d.folder_id = ANY(sqlc.arg('folders')::uuid[])
LEFT JOIN observations o ON o.id = r.observation_id AND o.folder_id = ANY(sqlc.arg('folders')::uuid[])
LEFT JOIN run_answers f ON f.run_id = r.id AND f.agent_request_id IS NOT NULL AND o.id IS NOT NULL
WHERE r.requested_by_kind = @requested_by_kind AND r.requested_by_id = @requested_by_id AND r.intent <> 'suggest' AND r.run_origin <> 'system'
  AND r.archived_at IS NULL
  AND (sqlc.narg('dashboard_id')::uuid IS NULL OR r.dashboard_id = sqlc.narg('dashboard_id')::uuid)
  AND (sqlc.narg('chat_id')::uuid IS NULL OR r.chat_id = sqlc.narg('chat_id')::uuid OR r.id = sqlc.narg('chat_id')::uuid)
  AND (sqlc.narg('observation_id')::uuid IS NULL OR r.subject_observation_id = sqlc.narg('observation_id')::uuid OR r.observation_id = sqlc.narg('observation_id')::uuid)
  AND (NOT sqlc.arg('anchored')::boolean OR r.anchor IS NOT NULL)
  AND (sqlc.narg('pinned')::boolean IS NULL OR (r.pinned_at IS NOT NULL) = sqlc.narg('pinned')::boolean)
  AND (sqlc.narg('pattern')::text IS NULL OR r.title ILIKE sqlc.narg('pattern')::text OR r.prompt ILIKE sqlc.narg('pattern')::text OR EXISTS (
    SELECT 1 FROM run_answers sf
    WHERE sf.run_id = r.id AND sf.agent_request_id IS NOT NULL AND sf.markdown ILIKE sqlc.narg('pattern')::text
      AND CASE WHEN sf.observation_id IS NULL
        THEN sf.dashboard_id IS NULL OR EXISTS (SELECT 1 FROM dashboards sd WHERE sd.id = sf.dashboard_id AND sd.folder_id = ANY(sqlc.arg('folders')::uuid[]))
        ELSE EXISTS (SELECT 1 FROM observations so WHERE so.id = sf.observation_id AND so.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      END))
  AND (sqlc.narg('states')::text[] IS NULL OR r.state = ANY(sqlc.narg('states')::text[]))
  AND (sqlc.narg('cursor_created_at')::timestamptz IS NULL
    OR ((r.pinned_at IS NOT NULL) = @cursor_pinned::boolean
      AND (r.created_at, r.id) < (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
    OR (@cursor_pinned::boolean AND r.pinned_at IS NULL))
ORDER BY (r.pinned_at IS NOT NULL) DESC, r.created_at DESC, r.id DESC
LIMIT @row_limit;

-- name: ListRunsAll :many
SELECT r.id, r.intent, r.kind, r.investigation, r.trigger, r.prompt, r.dashboard_id, r.input, r.status, r.state, r.result_kind, r.attempts, r.result_version, r.error,
  r.created_at, r.started_at, r.finished_at,
  r.failure_code, r.build_saved_at, r.continues_id,
  r.title, r.pinned_at, r.observation_id, r.chat_id,
  r.comment_id, r.thread_message_id, r.subject_observation_id,
  r.committed_kind, r.committed_version, r.committed_dashboard_id, r.conclude_requested_at,
  r.requested_by_kind, r.requested_by_id, r.requested_by_name,
  ch.observation_id AS chat_observation_id,
  d.title AS dashboard_title,
  o.title AS observation_title,
  f.id AS finding_id
FROM run_rows r
LEFT JOIN conversations ch ON ch.id = r.chat_id AND ch.visibility = 'private'
LEFT JOIN dashboards d ON d.id = r.dashboard_id AND d.folder_id = ANY(sqlc.arg('folders')::uuid[])
LEFT JOIN observations o ON o.id = r.observation_id AND o.folder_id = ANY(sqlc.arg('folders')::uuid[])
LEFT JOIN run_answers f ON f.run_id = r.id AND f.agent_request_id IS NOT NULL AND o.id IS NOT NULL
WHERE r.intent <> 'suggest' AND r.run_origin <> 'system'
  AND r.archived_at IS NULL
  AND (sqlc.narg('dashboard_id')::uuid IS NULL OR r.dashboard_id = sqlc.narg('dashboard_id')::uuid)
  AND (sqlc.narg('chat_id')::uuid IS NULL OR r.chat_id = sqlc.narg('chat_id')::uuid OR r.id = sqlc.narg('chat_id')::uuid)
  AND (sqlc.narg('observation_id')::uuid IS NULL OR r.subject_observation_id = sqlc.narg('observation_id')::uuid OR r.observation_id = sqlc.narg('observation_id')::uuid)
  AND (sqlc.narg('pinned')::boolean IS NULL OR (r.pinned_at IS NOT NULL) = sqlc.narg('pinned')::boolean)
  AND (sqlc.narg('pattern')::text IS NULL OR r.title ILIKE sqlc.narg('pattern')::text OR r.prompt ILIKE sqlc.narg('pattern')::text OR EXISTS (
    SELECT 1 FROM run_answers sf
    WHERE sf.run_id = r.id AND sf.agent_request_id IS NOT NULL AND sf.markdown ILIKE sqlc.narg('pattern')::text
      AND CASE WHEN sf.observation_id IS NULL
        THEN sf.dashboard_id IS NULL OR EXISTS (SELECT 1 FROM dashboards sd WHERE sd.id = sf.dashboard_id AND sd.folder_id = ANY(sqlc.arg('folders')::uuid[]))
        ELSE EXISTS (SELECT 1 FROM observations so WHERE so.id = sf.observation_id AND so.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      END))
  AND (sqlc.narg('states')::text[] IS NULL OR r.state = ANY(sqlc.narg('states')::text[]))
  AND (sqlc.narg('cursor_created_at')::timestamptz IS NULL
    OR (r.created_at, r.id) < (sqlc.narg('cursor_created_at')::timestamptz, sqlc.narg('cursor_id')::uuid))
ORDER BY r.created_at DESC, r.id DESC
LIMIT @row_limit;

-- name: CountRunsBy :one
SELECT count(*) AS total
FROM run_rows r
WHERE r.requested_by_kind = @requested_by_kind AND r.requested_by_id = @requested_by_id AND r.intent <> 'suggest' AND r.run_origin <> 'system'
  AND r.archived_at IS NULL
  AND (sqlc.narg('dashboard_id')::uuid IS NULL OR r.dashboard_id = sqlc.narg('dashboard_id')::uuid)
  AND (sqlc.narg('chat_id')::uuid IS NULL OR r.chat_id = sqlc.narg('chat_id')::uuid OR r.id = sqlc.narg('chat_id')::uuid)
  AND (sqlc.narg('observation_id')::uuid IS NULL OR r.subject_observation_id = sqlc.narg('observation_id')::uuid OR r.observation_id = sqlc.narg('observation_id')::uuid)
  AND (NOT sqlc.arg('anchored')::boolean OR r.anchor IS NOT NULL)
  AND (sqlc.narg('pinned')::boolean IS NULL OR (r.pinned_at IS NOT NULL) = sqlc.narg('pinned')::boolean)
  AND (sqlc.narg('pattern')::text IS NULL OR r.title ILIKE sqlc.narg('pattern')::text OR r.prompt ILIKE sqlc.narg('pattern')::text OR EXISTS (
    SELECT 1 FROM run_answers sf
    WHERE sf.run_id = r.id AND sf.agent_request_id IS NOT NULL AND sf.markdown ILIKE sqlc.narg('pattern')::text
      AND CASE WHEN sf.observation_id IS NULL
        THEN sf.dashboard_id IS NULL OR EXISTS (SELECT 1 FROM dashboards sd WHERE sd.id = sf.dashboard_id AND sd.folder_id = ANY(sqlc.arg('folders')::uuid[]))
        ELSE EXISTS (SELECT 1 FROM observations so WHERE so.id = sf.observation_id AND so.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      END))
  AND (sqlc.narg('states')::text[] IS NULL OR r.state = ANY(sqlc.narg('states')::text[]));

-- name: CountRunsAll :one
SELECT count(*) AS total, count(DISTINCT (r.requested_by_kind, r.requested_by_id)) AS people
FROM run_rows r
WHERE r.intent <> 'suggest' AND r.run_origin <> 'system'
  AND r.archived_at IS NULL
  AND (sqlc.narg('dashboard_id')::uuid IS NULL OR r.dashboard_id = sqlc.narg('dashboard_id')::uuid)
  AND (sqlc.narg('chat_id')::uuid IS NULL OR r.chat_id = sqlc.narg('chat_id')::uuid OR r.id = sqlc.narg('chat_id')::uuid)
  AND (sqlc.narg('observation_id')::uuid IS NULL OR r.subject_observation_id = sqlc.narg('observation_id')::uuid OR r.observation_id = sqlc.narg('observation_id')::uuid)
  AND (sqlc.narg('pinned')::boolean IS NULL OR (r.pinned_at IS NOT NULL) = sqlc.narg('pinned')::boolean)
  AND (sqlc.narg('pattern')::text IS NULL OR r.title ILIKE sqlc.narg('pattern')::text OR r.prompt ILIKE sqlc.narg('pattern')::text OR EXISTS (
    SELECT 1 FROM run_answers sf
    WHERE sf.run_id = r.id AND sf.agent_request_id IS NOT NULL AND sf.markdown ILIKE sqlc.narg('pattern')::text
      AND CASE WHEN sf.observation_id IS NULL
        THEN sf.dashboard_id IS NULL OR EXISTS (SELECT 1 FROM dashboards sd WHERE sd.id = sf.dashboard_id AND sd.folder_id = ANY(sqlc.arg('folders')::uuid[]))
        ELSE EXISTS (SELECT 1 FROM observations so WHERE so.id = sf.observation_id AND so.folder_id = ANY(sqlc.arg('folders')::uuid[]))
      END))
  AND (sqlc.narg('states')::text[] IS NULL OR r.state = ANY(sqlc.narg('states')::text[]));

-- name: CountActiveSuggestRequestsBy :one
SELECT count(*) FROM runs
WHERE intent = 'suggest' AND state IN ('queued', 'running', 'canceling') AND requested_by_id = @requested_by_id;

-- name: CountActiveSuggestRequests :one
SELECT count(*) FROM runs WHERE intent = 'suggest' AND state IN ('queued', 'running', 'canceling');

-- name: InsertRunOutput :exec
WITH next AS (
  UPDATE runs SET last_output_seq = last_output_seq + 1
  WHERE id = @run_id
  RETURNING id, last_output_seq
)
INSERT INTO run_outputs (run_id, seq, kind, ref_kind, ref_id, ref_version, body)
SELECT n.id, n.last_output_seq, @kind::text, sqlc.narg('ref_kind')::text, sqlc.narg('ref_id')::uuid, sqlc.narg('ref_version')::integer, @body::jsonb
FROM next n;

-- name: SucceedSuggestRun :one
WITH done AS (
  UPDATE runs
  SET state = 'succeeded',
    usage = sqlc.narg('usage')::jsonb,
    lease_until = NULL,
    finished_at = clock_timestamp(),
    last_output_seq = last_output_seq + 1
  WHERE id = @id AND state = ANY(@from_states::text[]) AND claim_epoch = @claim_epoch
  RETURNING id, dashboard_id, last_output_seq, (input ->> 'base_version')::integer AS base_version, input ->> 'panel_id' AS panel_id
), proposed AS (
  INSERT INTO run_outputs (run_id, seq, kind, ref_kind, ref_id, ref_version, body)
  SELECT d.id, d.last_output_seq, 'proposal', 'dashboard', d.dashboard_id, d.base_version,
    jsonb_strip_nulls(jsonb_build_object('panel_id', d.panel_id, 'suggestion', @suggestion::jsonb))
  FROM done d
)
SELECT id FROM done;

-- name: GetSuggestRun :one
SELECT * FROM run_rows WHERE id = @id AND dashboard_id = @dashboard_id AND intent = 'suggest';

-- name: CountActiveInvestigationsBy :one
SELECT count(*) FROM runs
WHERE kind = 'investigate' AND state IN ('queued', 'running', 'canceling') AND requested_by_id = @requested_by_id;

-- name: CountActiveInvestigations :one
SELECT count(*) FROM runs WHERE kind = 'investigate' AND state IN ('queued', 'running', 'canceling');

-- name: SucceedFindingRun :one
UPDATE runs
SET state = 'succeeded',
  usage = sqlc.narg('usage')::jsonb,
  lease_until = NULL,
  finished_at = clock_timestamp()
WHERE runs.id = @id AND runs.state = ANY(@from_states::text[]) AND runs.claim_epoch = @claim_epoch
  AND runs.intent <> 'suggest'
  AND EXISTS (SELECT 1 FROM run_answers f WHERE f.run_id = runs.id AND f.agent_request_id IS NOT NULL)
RETURNING id;

-- name: RunHasProposal :one
SELECT EXISTS (SELECT 1 FROM proposals WHERE run_id = @id);

-- name: SucceedProposalRun :one
UPDATE runs
SET state = 'succeeded',
  usage = sqlc.narg('usage')::jsonb,
  lease_until = NULL,
  finished_at = clock_timestamp()
WHERE runs.id = @id AND runs.state = ANY(@from_states::text[]) AND runs.claim_epoch = @claim_epoch
  AND EXISTS (SELECT 1 FROM proposals p WHERE p.run_id = runs.id)
RETURNING id;

-- name: UpdateRunListFields :one
WITH run AS (
  UPDATE runs
  SET title = CASE WHEN @set_title::boolean THEN sqlc.narg('title')::text ELSE runs.title END
  WHERE runs.id = @id
  RETURNING runs.id, runs.requested_by_kind, runs.requested_by_id
), conversation AS (
  UPDATE conversations SET title = sqlc.narg('title')::text
  WHERE conversations.id = @id AND @set_title::boolean
), pinned AS (
  INSERT INTO person_state (user_id, kind, target_kind, target_id, pinned_at)
  SELECT run.requested_by_id, 'pin', t.kind, run.id, clock_timestamp()
  FROM run CROSS JOIN (VALUES ('run'), ('conversation')) AS t(kind)
  WHERE sqlc.narg('pinned')::boolean AND run.requested_by_kind = 'user'
    AND (t.kind = 'run' OR EXISTS (SELECT 1 FROM conversations c WHERE c.id = run.id))
  ON CONFLICT (workspace_id, user_id, kind, target_kind, target_id) DO NOTHING
), unpinned AS (
  DELETE FROM person_state p USING run
  WHERE NOT sqlc.narg('pinned')::boolean AND p.user_id = run.requested_by_id AND p.kind = 'pin'
    AND p.target_kind IN ('run', 'conversation') AND p.target_id = run.id
)
SELECT id FROM run;

-- name: ArchiveRun :execrows
WITH run AS (
  SELECT r.id, r.requested_by_kind, r.requested_by_id, r.conversation_id FROM runs r WHERE r.id = @id
), archived AS (
  INSERT INTO person_state (user_id, kind, target_kind, target_id, archived_at)
  SELECT run.requested_by_id, 'archive', t.kind, t.target, clock_timestamp()
  FROM run CROSS JOIN LATERAL (VALUES ('run', run.id), ('conversation', run.conversation_id)) AS t(kind, target)
  WHERE run.requested_by_kind = 'user' AND t.target IS NOT NULL
    AND (t.kind = 'run' OR (
      EXISTS (SELECT 1 FROM conversations c WHERE c.id = run.conversation_id AND c.visibility = 'private')
      AND NOT EXISTS (
        SELECT 1 FROM runs o
        WHERE o.conversation_id = run.conversation_id AND o.id <> run.id
          AND NOT EXISTS (SELECT 1 FROM person_state a WHERE a.user_id = o.requested_by_id AND a.kind = 'archive' AND a.target_kind = 'run' AND a.target_id = o.id))))
  ON CONFLICT (workspace_id, user_id, kind, target_kind, target_id) DO NOTHING
)
SELECT 1 FROM run;

-- name: GetAssigneeName :one
SELECT coalesce(
  (SELECT c.name FROM oauth_grants g JOIN oauth_clients c ON c.id = g.client_id WHERE @kind::text = 'grant' AND g.id = @id::uuid),
  (SELECT s.name FROM service_accounts s WHERE @kind::text = 'service_account' AND s.id = @id::uuid),
  (SELECT a.name FROM agents a WHERE @kind::text = 'a2a' AND a.id = @id::uuid AND a.protocol = 'a2a'),
  ''
)::text AS name;

-- name: SetRunObservation :exec
WITH next AS (
  UPDATE runs SET last_output_seq = last_output_seq + 1
  WHERE id = @id AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = @id AND o.kind = 'block' AND o.ref_id = @observation_id::uuid)
  RETURNING id, last_output_seq
)
INSERT INTO run_outputs (run_id, seq, kind, ref_kind, ref_id, body)
SELECT n.id, n.last_output_seq, 'block', 'observation', @observation_id::uuid, '{}'::jsonb
FROM next n;

-- name: ListRunsAwaitingReply :many
SELECT r.* FROM run_rows r
WHERE r.state = ANY(@terminal::text[])
  AND r.thread_message_id IS NOT NULL
  AND r.finished_at > clock_timestamp() - make_interval(secs => @within_seconds::float8)
  AND r.thread_replied_at IS NULL
  AND r.thread_reply_abandoned_at IS NULL
  AND (sqlc.narg('after_finished_at')::timestamptz IS NULL
    OR r.finished_at < sqlc.narg('after_finished_at')::timestamptz
    OR (r.finished_at = sqlc.narg('after_finished_at')::timestamptz AND r.id > sqlc.narg('after_id')::uuid))
ORDER BY r.finished_at DESC, r.id
LIMIT @max_rows::int;

-- name: AbandonThreadReplies :execrows
WITH abandoned AS (
  UPDATE runs r SET last_event_seq = r.last_event_seq + 1
  WHERE r.state = ANY(@terminal::text[])
    AND r.input ? 'thread_message_id'
    AND r.finished_at <= clock_timestamp() - make_interval(secs => @within_seconds::float8)
    AND NOT EXISTS (SELECT 1 FROM messages m JOIN conversations c ON c.id = m.conversation_id
      WHERE m.run_id = r.id AND m.kind = 'run' AND c.visibility = 'shared')
    AND NOT EXISTS (SELECT 1 FROM run_events e WHERE e.run_id = r.id AND e.kind = 'note' AND e.data ->> 'thread_reply' = 'abandoned')
  RETURNING r.workspace_id, r.id, r.last_event_seq
)
INSERT INTO run_events (workspace_id, run_id, seq, kind, data)
SELECT a.workspace_id, a.id, a.last_event_seq, 'note', '{"thread_reply": "abandoned"}'::jsonb FROM abandoned a;

-- name: ChatTurnsBefore :many
SELECT r.id, r.prompt, r.result_version, f.markdown AS answer, v.summary AS version_summary
FROM run_rows r
LEFT JOIN run_answers f ON f.run_id = r.id AND f.agent_request_id IS NOT NULL
LEFT JOIN dashboard_versions v ON v.run_id = r.id
WHERE r.chat_id = @chat_id AND r.state = 'succeeded'
  AND (r.created_at, r.id) < (SELECT b.created_at, b.id FROM runs b WHERE b.id = @before_id)
ORDER BY r.created_at DESC, r.id DESC
LIMIT @row_limit;

-- name: ListRunVersions :many
SELECT id, state, (input -> 'window' ->> 'from')::timestamptz AS context_from, (input -> 'window' ->> 'to')::timestamptz AS context_to,
  (input ->> 'as_of')::timestamptz AS as_of, created_at
FROM run_rows
WHERE (id = @root OR rerun_of = @root) AND chat_id = @chat_id
ORDER BY created_at, id
LIMIT 50;

-- name: BuiltinSpendSince :one
SELECT (
  coalesce((SELECT sum((f.usage ->> 'cost_usd')::float8) FROM runs f
    LEFT JOIN agents a ON a.id = f.agent_id
    WHERE a.grant_id IS NULL AND a.service_account_id IS NULL AND a.protocol IS DISTINCT FROM 'a2a' AND f.usage IS NOT NULL AND f.finished_at >= @since), 0)
  + coalesce((SELECT sum((r.session -> 'live' ->> 'cost_usd')::float8) FROM runs r
    LEFT JOIN agents a ON a.id = r.agent_id
    WHERE r.state IN ('running', 'canceling') AND a.grant_id IS NULL AND a.service_account_id IS NULL AND a.protocol IS DISTINCT FROM 'a2a' AND r.usage IS NULL
      AND (r.session ->> 'attempt')::integer = r.attempt), 0)
)::float8 AS cost_usd;

-- name: CountBuiltinRunsStartedSince :one
SELECT count(*)::bigint FROM runs r
LEFT JOIN agents a ON a.id = r.agent_id
WHERE a.grant_id IS NULL AND a.service_account_id IS NULL AND a.protocol IS DISTINCT FROM 'a2a' AND r.started_at >= @since AND r.origin <> 'system'
  AND coalesce(r.failure_code, '') NOT IN ('daily_run_limit', 'daily_spend_limit', 'daily_spend_unread');

-- name: ListSavedAgentRuns :many
SELECT id, state, created_at, finished_at, failure_code FROM runs
WHERE agent_id = @agent_id::uuid
ORDER BY created_at DESC, id DESC
LIMIT @row_limit;

-- name: GetRunSession :one
SELECT (session - 'attempt')::jsonb AS state, claim_epoch FROM runs
WHERE id = @id AND session IS NOT NULL AND (session ->> 'attempt')::integer = @attempt::integer;

-- name: StoreRunSession :execrows
UPDATE runs SET session = @state::jsonb || jsonb_build_object('attempt', @attempt::integer)
  || CASE WHEN session ? 'a2a' THEN jsonb_build_object('a2a', session -> 'a2a') ELSE '{}'::jsonb END
WHERE id = @id AND attempt = @attempt::integer AND claim_epoch = @claim_epoch::integer;

-- name: GetRunSessionSettled :one
SELECT coalesce(session -> 'settled' ->> 'kind', '')::text AS kind
FROM runs
WHERE id = @id AND (session ->> 'attempt')::integer = @attempt::integer AND claim_epoch = @claim_epoch;

-- name: GetRunSessionLive :one
SELECT coalesce(session -> 'live', 'null'::jsonb)::jsonb AS live
FROM runs
WHERE id = @id AND (session ->> 'attempt')::integer = @attempt::integer AND claim_epoch = @claim_epoch;

-- name: GetPriorRunSession :one
SELECT (session - 'attempt')::jsonb AS state FROM runs
WHERE id = @id AND session IS NOT NULL AND coalesce((session ->> 'attempt')::integer, 0) < @attempt::integer;

-- name: GetContinuedRunSession :one
SELECT (p.session - 'attempt')::jsonb AS state FROM runs r
JOIN runs p ON p.id = r.continues_id
WHERE r.id = @id AND p.session IS NOT NULL;

-- name: ShareRunTargets :exec
WITH targets AS (
  SELECT r.dashboard_id, r.observation_id, (b.body ->> 'folder_id')::uuid AS folder_id
  FROM run_rows r LEFT JOIN run_outputs b ON b.run_id = r.id AND b.kind = 'draft' AND b.body ? 'spec' WHERE r.id = @id
  UNION ALL
  SELECT b.ref_id, r.subject_observation_id, NULL
  FROM run_rows r LEFT JOIN run_outputs b ON b.run_id = r.id AND b.kind = 'draft' AND b.body ? 'spec' WHERE r.id = @id
  UNION ALL
  SELECT COALESCE(c.dashboard_id, p.dashboard_id), c.observation_id, NULL
  FROM run_rows r
  JOIN messages m ON m.id = r.thread_message_id
  JOIN conversations c ON c.id = m.conversation_id
  LEFT JOIN proposals p ON p.id = c.proposal_id
  WHERE r.id = @id
),
locked_dashboards AS (
  SELECT d.folder_id FROM dashboards d WHERE d.id IN (SELECT dashboard_id FROM targets) ORDER BY d.id FOR SHARE
),
locked_observations AS (
  SELECT o.folder_id FROM observations o WHERE o.id IN (SELECT observation_id FROM targets) ORDER BY o.id FOR SHARE
)
SELECT f.id FROM folders f
WHERE f.id IN (SELECT folder_id FROM locked_dashboards UNION SELECT folder_id FROM locked_observations UNION SELECT folder_id FROM targets)
ORDER BY f.id FOR SHARE;

-- name: GetRunWrites :one
SELECT
  r.intent,
  (r.thread_message_id IS NOT NULL)::boolean AS in_thread,
  (r.observation_id IS NOT NULL)::boolean AS into_observation,
  (r.dashboard_id IS NOT NULL)::boolean AS on_dashboard,
  (b.run_id IS NOT NULL)::boolean AS building,
  COALESCE((
    SELECT f.admins_only
    FROM messages m
    JOIN conversations c ON c.id = m.conversation_id
    LEFT JOIN proposals p ON p.id = c.proposal_id
    LEFT JOIN dashboards d ON d.id = COALESCE(c.dashboard_id, p.dashboard_id)
    LEFT JOIN observations o ON o.id = c.observation_id
    JOIN folders f ON f.id = COALESCE(d.folder_id, o.folder_id)
    WHERE m.id = r.thread_message_id
  ), false)::boolean AS thread_admins_only,
  COALESCE((
    SELECT f.admins_only FROM observations o JOIN folders f ON f.id = o.folder_id WHERE o.id = r.observation_id
  ), false)::boolean AS observation_admins_only,
  COALESCE((
    SELECT f.admins_only FROM dashboards d JOIN folders f ON f.id = d.folder_id WHERE d.id = r.dashboard_id
  ), false)::boolean AS dashboard_admins_only,
  COALESCE((
    SELECT f.admins_only FROM folders f
    WHERE f.id = COALESCE((SELECT x.id FROM folders x WHERE x.id = (b.body ->> 'folder_id')::uuid), (SELECT d.folder_id FROM dashboards d WHERE d.id = b.ref_id))
  ), false)::boolean AS build_admins_only,
  (
    SELECT COALESCE(d.folder_id, o.folder_id)
    FROM messages m
    JOIN conversations c ON c.id = m.conversation_id
    LEFT JOIN proposals p ON p.id = c.proposal_id
    LEFT JOIN dashboards d ON d.id = COALESCE(c.dashboard_id, p.dashboard_id)
    LEFT JOIN observations o ON o.id = c.observation_id
    WHERE m.id = r.thread_message_id
  )::uuid AS thread_folder_id,
  (SELECT o.folder_id FROM observations o WHERE o.id = r.observation_id)::uuid AS observation_folder_id,
  (SELECT d.folder_id FROM dashboards d WHERE d.id = r.dashboard_id)::uuid AS dashboard_folder_id,
  COALESCE((SELECT x.id FROM folders x WHERE x.id = (b.body ->> 'folder_id')::uuid), (SELECT d.folder_id FROM dashboards d WHERE d.id = b.ref_id))::uuid AS build_folder_id
FROM run_rows r
LEFT JOIN run_outputs b ON b.run_id = r.id AND b.kind = 'draft' AND b.body ? 'spec'
WHERE r.id = @id;

-- name: MarkRunReadRestricted :exec
UPDATE runs SET read_restricted = true WHERE id = @id AND NOT read_restricted;

-- name: RunInheritsReadRestricted :one
SELECT (EXISTS (SELECT 1 FROM messages asked
    CROSS JOIN LATERAL thread_message_ids(message_thread_id(asked.id, asked.conversation_id, asked.thread_id)) AS tm(id)
    JOIN messages m ON m.id = tm.id
    WHERE asked.id = r.thread_message_id AND run_answer_kept_with_admins(m.run_id, ARRAY[r.dashboard_id, r.observation_id, r.subject_observation_id]))
  OR EXISTS (SELECT 1 FROM run_answers f WHERE f.id = r.applies_finding_id AND run_answer_kept_with_admins(f.agent_request_id, ARRAY[r.dashboard_id, r.observation_id, r.subject_observation_id]))
  OR COALESCE(run_answer_kept_with_admins(r.continues_id, ARRAY[r.dashboard_id, r.observation_id, r.subject_observation_id]), false))::boolean
FROM run_rows r WHERE r.id = @id;

-- name: TurnsKeptWithAdminsFrom :one
SELECT EXISTS (SELECT 1 FROM unnest(@turn_ids::uuid[]) AS t(id) WHERE run_answer_kept_with_admins(t.id, ARRAY[r.dashboard_id, r.observation_id, r.subject_observation_id]))::boolean
FROM run_rows r WHERE r.id = @id;

-- name: GetRunA2A :one
SELECT coalesce(session -> 'a2a', 'null'::jsonb)::jsonb AS a2a FROM runs
WHERE id = @id AND claim_epoch = @claim_epoch;

-- name: SetRunA2A :execrows
UPDATE runs SET session = coalesce(session, '{}'::jsonb) || jsonb_build_object('a2a', @a2a::jsonb)
WHERE id = @id AND claim_epoch = @claim_epoch AND state IN ('running', 'canceling');

-- name: LockUnfinishedRunsOfAgent :many
SELECT r.id, r.state, (r.cancel_requested_at IS NOT NULL)::boolean AS cancel_requested FROM runs r
WHERE r.agent_id = @agent_id AND r.state IN ('queued', 'running', 'canceling', 'input_required')
ORDER BY r.id
FOR NO KEY UPDATE OF r;

-- name: PutChatTurnInThread :exec
UPDATE messages SET thread_id = @thread_id::uuid WHERE id = @id::uuid AND thread_id IS NULL;
