-- +goose Up
UPDATE findings SET answer_id = coalesce(agent_request_id, id) WHERE answer_id IS NULL;
ALTER TABLE findings ALTER COLUMN answer_id SET NOT NULL;

UPDATE runs n SET last_output_seq = o.last
FROM (SELECT run_id, max(seq) AS last FROM run_outputs GROUP BY run_id) o
WHERE n.id = o.run_id;

-- +goose StatementBegin
DO $$
BEGIN
  CREATE TEMP TABLE duplicate_retries ON COMMIT DROP AS
  SELECT n.id
  FROM runs n
  JOIN agent_requests r ON r.workspace_id = n.workspace_id AND r.id = n.id
  WHERE r.retries_id IS NOT NULL AND n.continues_id IS NULL AND n.rerun_of IS NOT NULL
    AND (EXISTS (SELECT 1 FROM runs c WHERE c.continues_id = n.rerun_of)
      OR EXISTS (
        SELECT 1 FROM runs m JOIN agent_requests mr ON mr.workspace_id = m.workspace_id AND mr.id = m.id
        WHERE m.id <> n.id AND m.continues_id IS NULL AND m.rerun_of = n.rerun_of AND mr.retries_id IS NOT NULL
          AND (m.created_at, m.id) < (n.created_at, n.id)));

  UPDATE runs n SET input = n.input || jsonb_strip_nulls(jsonb_build_object(
      'comment_id', r.comment_id,
      'thread_message_id', r.thread_message_id,
      'thread_context', r.thread_context,
      'retry', CASE WHEN r.retries_id IS NOT NULL AND n.id NOT IN (SELECT id FROM duplicate_retries) THEN true END,
      'prompt', CASE WHEN NOT n.input ? 'prompt' AND NOT EXISTS (SELECT 1 FROM messages m WHERE m.id = n.message_id AND m.body = r.prompt) THEN r.prompt END))
  FROM agent_requests r
  WHERE r.workspace_id = n.workspace_id AND r.id = n.id
    AND (r.comment_id IS NOT NULL OR r.thread_message_id IS NOT NULL OR r.thread_context IS NOT NULL OR r.retries_id IS NOT NULL
      OR (NOT n.input ? 'prompt' AND NOT EXISTS (SELECT 1 FROM messages m WHERE m.id = n.message_id AND m.body = r.prompt)));

  UPDATE runs n SET session = n.session || jsonb_build_object('attempt', s.attempt)
  FROM (SELECT DISTINCT ON (agent_request_id) agent_request_id, attempt FROM run_sessions ORDER BY agent_request_id, attempt DESC) s
  WHERE n.id = s.agent_request_id AND n.session IS NOT NULL AND NOT n.session ? 'attempt';

  PERFORM run_events_add_partition(month)
  FROM (SELECT DISTINCT date_trunc('month', at AT TIME ZONE 'UTC')::date AS month
        FROM (SELECT clock_timestamp() AS at UNION ALL SELECT thread_reply_abandoned_at FROM agent_requests WHERE thread_reply_abandoned_at IS NOT NULL) x) months;

  CREATE TEMP TABLE stamped_run_events ON COMMIT DROP AS
  SELECT n.workspace_id, n.id AS run_id, e.ord, e.kind, e.data, e.at
  FROM agent_requests r
  JOIN runs n ON n.workspace_id = r.workspace_id AND n.id = r.id
  CROSS JOIN LATERAL (VALUES
      (1, 'state', CASE WHEN r.claimed_by IS NOT NULL AND n.state IN ('running', 'canceling')
          THEN jsonb_build_object('state', 'running', 'claimed_by', r.claimed_by, 'claim_epoch', n.claim_epoch, 'attempt', n.attempt) END, clock_timestamp()),
      (2, 'note', CASE WHEN r.thread_reply_abandoned_at IS NOT NULL THEN '{"thread_reply": "abandoned"}'::jsonb END, r.thread_reply_abandoned_at),
      (3, 'note', CASE WHEN n.id IN (SELECT id FROM duplicate_retries) THEN '{"retry": "another_successor_came_first"}'::jsonb END, clock_timestamp())
  ) e(ord, kind, data, at)
  WHERE e.data IS NOT NULL;

  UPDATE runs n SET last_event_seq = n.last_event_seq + c.added
  FROM (SELECT run_id, count(*) AS added FROM stamped_run_events GROUP BY run_id) c
  WHERE n.id = c.run_id;

  INSERT INTO run_events (workspace_id, run_id, seq, kind, data, at)
  SELECT s.workspace_id, s.run_id, n.last_event_seq - count(*) OVER (PARTITION BY s.run_id) + row_number() OVER (PARTITION BY s.run_id ORDER BY s.ord), s.kind, s.data, s.at
  FROM stamped_run_events s JOIN runs n ON n.id = s.run_id;
END
$$;
-- +goose StatementEnd

ALTER TABLE findings DROP CONSTRAINT findings_agent_request_id_fkey,
    ADD CONSTRAINT findings_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (agent_request_id);
ALTER TABLE thread_messages DROP CONSTRAINT thread_messages_run_id_fkey,
    ADD CONSTRAINT thread_messages_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (run_id);
ALTER TABLE proposals DROP CONSTRAINT proposals_run_id_fkey,
    ADD CONSTRAINT proposals_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (run_id);
ALTER TABLE observations DROP CONSTRAINT observations_run_id_fkey,
    ADD CONSTRAINT observations_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (run_id);
ALTER TABLE observation_blocks DROP CONSTRAINT observation_blocks_run_id_fkey,
    ADD CONSTRAINT observation_blocks_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (run_id);
ALTER TABLE observation_rcas DROP CONSTRAINT observation_rcas_run_id_fkey,
    ADD CONSTRAINT observation_rcas_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (run_id);
ALTER TABLE snapshots DROP CONSTRAINT snapshots_run_id_fkey,
    ADD CONSTRAINT snapshots_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (run_id);
ALTER TABLE dashboards DROP CONSTRAINT dashboards_created_run_id_fkey,
    ADD CONSTRAINT dashboards_created_run_id_fkey FOREIGN KEY (workspace_id, created_run_id) REFERENCES runs (workspace_id, id) ON DELETE SET NULL (created_run_id);
ALTER TABLE run_sessions DROP CONSTRAINT run_sessions_agent_request_id_fkey,
    ADD CONSTRAINT run_sessions_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES runs (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE agent_request_builds DROP CONSTRAINT agent_request_builds_agent_request_id_fkey,
    ADD CONSTRAINT agent_request_builds_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES runs (workspace_id, id) ON DELETE CASCADE;
ALTER TABLE evidence_pins DROP CONSTRAINT evidence_pins_agent_request_id_fkey,
    ADD CONSTRAINT evidence_pins_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES runs (workspace_id, id) ON DELETE CASCADE;

ALTER TABLE run_tokens DROP CONSTRAINT run_tokens_agent_request_id_fkey,
    ALTER COLUMN agent_request_id DROP NOT NULL;

DROP INDEX runs_running_dashboard_key;
ALTER INDEX runs_running_change_key RENAME TO runs_running_dashboard_key;

-- +goose StatementBegin
CREATE FUNCTION run_saved(run uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM dashboard_versions v WHERE v.run_id = run)
    OR EXISTS (SELECT 1 FROM findings f WHERE f.agent_request_id = run)
    OR EXISTS (SELECT 1 FROM proposals p WHERE p.run_id = run)
$$;
-- +goose StatementEnd

CREATE VIEW chat_rows WITH (security_invoker = true) AS
SELECT c.id, c.owner_kind, c.owner_id, c.title, c.dashboard_id, c.observation_id,
    (CASE WHEN c.owner_kind = 'user' THEN pin.pinned_at ELSE c.pinned_at END)::timestamptz AS pinned_at,
    (CASE WHEN c.owner_kind = 'user' THEN archive.archived_at ELSE c.archived_at END)::timestamptz AS archived_at,
    c.created_at, c.last_turn_at, c.scope, c.workspace_id
FROM chats c
LEFT JOIN person_state pin ON pin.user_id = c.owner_id AND pin.kind = 'pin' AND pin.target_kind = 'conversation' AND pin.target_id = c.id
LEFT JOIN person_state archive ON archive.user_id = c.owner_id AND archive.kind = 'archive' AND archive.target_kind = 'conversation' AND archive.target_id = c.id;

CREATE VIEW run_rows WITH (security_invoker = true) AS
SELECT r.id, r.workspace_id, r.dashboard_id,
    (SELECT x.id FROM threads x WHERE x.id = (r.input ->> 'comment_id')::uuid)::uuid AS comment_id,
    (CASE r.state WHEN 'canceling' THEN 'running' WHEN 'canceled' THEN 'failed' ELSE r.state END)::text AS status,
    r.state,
    r.attempt AS attempts,
    COALESCE((SELECT sum((e.data ->> 'check_failures')::integer) FROM run_events e
        WHERE e.run_id = r.id AND e.kind = 'note' AND e.data ? 'check_failures'), 0)::integer AS check_failures,
    r.lease_until,
    (CASE WHEN r.state IN ('succeeded', 'failed', 'canceled') THEN v.ref_version END)::integer AS result_version,
    (CASE
        WHEN v.partial THEN 'partial_version'
        WHEN r.state <> 'succeeded' THEN 'none'
        WHEN f.id IS NOT NULL THEN 'observation'
        WHEN v.ref_version IS NOT NULL THEN 'version'
        WHEN s.body IS NOT NULL THEN 'suggestion'
        WHEN p.ref_id IS NOT NULL THEN 'proposal'
        ELSE 'none'
    END)::text AS result_kind,
    (CASE WHEN v.partial THEN v.saved_at END)::timestamptz AS build_saved_at,
    (CASE
        WHEN f.id IS NOT NULL THEN 'finding'
        WHEN v.ref_version IS NOT NULL AND NOT v.partial THEN 'version'
        WHEN p.ref_id IS NOT NULL THEN 'proposal'
    END)::text AS committed_kind,
    (CASE WHEN NOT v.partial THEN v.ref_version END)::integer AS committed_version,
    (CASE WHEN NOT v.partial THEN v.ref_id END)::uuid AS committed_dashboard_id,
    r.error, r.failure_code, r.requested_by_kind, r.requested_by_id, r.requested_by_name,
    COALESCE(CASE WHEN t.author_kind = r.requested_by_kind AND t.author_id = r.requested_by_id THEN t.author_email END,
        (SELECT u.email FROM users u WHERE r.requested_by_kind = 'user' AND u.id = r.requested_by_id))::text AS requested_by_email,
    r.created_at, r.started_at, r.finished_at,
    r.usage AS run_usage,
    (d.body -> 'draft')::jsonb AS draft,
    (s.body -> 'suggestion')::jsonb AS suggestion,
    r.cancel_requested_at,
    (c.by ->> 'kind')::text AS canceled_by_kind,
    (c.by ->> 'id')::uuid AS canceled_by_id,
    (c.by ->> 'name')::text AS canceled_by_name,
    r.conclude_requested_at, r.continues_id,
    (CASE WHEN r.input ? 'retry' THEN r.rerun_of END)::uuid AS retries_id,
    (CASE
        WHEN r.rerun_of IS NULL THEN NULL
        WHEN NOT r.input ? 'retry' THEN r.rerun_of
        ELSE (
            WITH RECURSIVE up (rerun_of, retry, depth) AS (
                SELECT x.rerun_of, x.input ? 'retry', 1 FROM runs x WHERE x.id = r.rerun_of
                UNION ALL
                SELECT x.rerun_of, x.input ? 'retry', up.depth + 1 FROM up JOIN runs x ON x.id = up.rerun_of WHERE up.retry AND up.depth < 100
            )
            SELECT up.rerun_of FROM up WHERE NOT up.retry ORDER BY up.depth LIMIT 1)
    END)::uuid AS rerun_of,
    (CASE WHEN r.applies_run_id IS NOT NULL THEN COALESCE(
        (SELECT x.id FROM findings x WHERE x.agent_request_id = r.applies_run_id ORDER BY x.created_at, x.id LIMIT 1),
        (SELECT x.id FROM findings x WHERE x.id = r.applies_run_id AND x.agent_request_id IS NULL)) END)::uuid AS applies_finding_id,
    r.title,
    pin.pinned_at,
    archive.archived_at,
    (CASE r.origin
        WHEN 'mention' THEN 'mention'
        WHEN 'agent' THEN COALESCE((SELECT CASE fr.trigger_kind WHEN 'schedule' THEN 'schedule' WHEN 'event' THEN 'event' WHEN 'rule' THEN 'rule' WHEN 'webhook' THEN 'webhook' END
            FROM agent_trigger_firings fr WHERE fr.run_id = r.id ORDER BY fr.fired_at DESC, fr.id LIMIT 1), 'person')
        ELSE 'person'
    END)::text AS trigger,
    (CASE WHEN a.grant_id IS NOT NULL THEN 'grant' WHEN a.service_account_id IS NOT NULL THEN 'service_account' ELSE 'builtin' END)::text AS assigned_kind,
    COALESCE(a.grant_id, a.service_account_id)::uuid AS assigned_id,
    r.claim_epoch,
    b.ref_id AS observation_id,
    (SELECT x.id FROM thread_messages x WHERE x.id = (r.input ->> 'thread_message_id')::uuid)::uuid AS thread_message_id,
    (r.input ->> 'thread_context')::text AS thread_context,
    (CASE WHEN r.input ? 'thread_message_id' THEN (SELECT min(m.created_at) FROM thread_messages m WHERE m.run_id = r.id) END)::timestamptz AS thread_replied_at,
    (CASE WHEN r.input ? 'thread_message_id' THEN (SELECT min(e.at) FROM run_events e
        WHERE e.run_id = r.id AND e.kind = 'note' AND e.data ->> 'thread_reply' = 'abandoned') END)::timestamptz AS thread_reply_abandoned_at,
    (CASE WHEN cv.visibility = 'private' THEN r.conversation_id END)::uuid AS chat_id,
    (CASE WHEN cv.visibility = 'private' AND t.author_kind = r.requested_by_kind AND t.author_id = r.requested_by_id THEN t.client_id END)::uuid AS client_id,
    r.intent,
    (CASE WHEN r.kind IN ('ask', 'investigate') THEN 'investigate' ELSE 'build' END)::text AS kind,
    (r.kind = 'investigate')::boolean AS investigation,
    r.read_restricted, r.model, r.effort,
    r.input,
    COALESCE(r.input ->> 'prompt', t.body, '')::text AS prompt,
    r.conversation_id, r.message_id, r.agent_id, r.applies_run_id,
    r.kind AS run_kind,
    r.origin AS run_origin,
    (SELECT x.id FROM observations x WHERE x.id = (r.input ->> 'subject_observation_id')::uuid)::uuid AS subject_observation_id,
    (r.input ->> 'base_version')::integer AS base_version,
    (r.input -> 'anchor')::jsonb AS anchor,
    (f.id IS NOT NULL)::boolean AS has_finding
FROM runs r
LEFT JOIN conversations cv ON cv.id = r.conversation_id
LEFT JOIN messages t ON t.id = r.message_id
LEFT JOIN agents a ON a.id = r.agent_id
LEFT JOIN person_state pin ON r.requested_by_kind = 'user' AND pin.user_id = r.requested_by_id AND pin.kind = 'pin' AND pin.target_kind = 'run' AND pin.target_id = r.id
LEFT JOIN person_state archive ON r.requested_by_kind = 'user' AND archive.user_id = r.requested_by_id AND archive.kind = 'archive' AND archive.target_kind = 'run' AND archive.target_id = r.id
LEFT JOIN LATERAL (
    SELECT COALESCE(
        (SELECT x.id FROM findings x WHERE x.agent_request_id = r.id ORDER BY x.created_at, x.id LIMIT 1),
        (SELECT x.id FROM findings x WHERE x.id = r.id AND x.agent_request_id IS NULL)) AS id
) f ON true
LEFT JOIN LATERAL (
    SELECT o.ref_id, o.ref_version, COALESCE((o.body ->> 'partial')::boolean, false) AS partial,
        COALESCE((o.body ->> 'saved_at')::timestamptz, o.created_at) AS saved_at
    FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'version' ORDER BY o.seq DESC LIMIT 1
) v ON true
LEFT JOIN LATERAL (SELECT o.ref_id FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'proposal' AND o.ref_kind = 'proposal' ORDER BY o.seq DESC LIMIT 1) p ON true
LEFT JOIN LATERAL (SELECT o.body FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'proposal' AND o.ref_kind = 'dashboard' ORDER BY o.seq DESC LIMIT 1) s ON true
LEFT JOIN LATERAL (SELECT o.body FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'draft') d ON true
LEFT JOIN LATERAL (SELECT o.ref_id FROM run_outputs o JOIN observations x ON x.id = o.ref_id WHERE o.run_id = r.id AND o.kind = 'block' ORDER BY o.seq LIMIT 1) b ON true
LEFT JOIN LATERAL (
    SELECT e.data -> 'by' AS by FROM run_events e
    WHERE r.cancel_requested_at IS NOT NULL AND e.run_id = r.id AND e.kind = 'state' AND e.data ? 'by'
    ORDER BY e.seq LIMIT 1
) c ON true;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION run_answer_kept_with_admins(run uuid, holders uuid[]) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT r.read_restricted
    OR EXISTS (SELECT 1 FROM dashboards d JOIN folders f ON f.id = d.folder_id WHERE d.id = r.dashboard_id AND NOT d.id = ANY(array_remove(holders, NULL)) AND f.admins_only)
    OR EXISTS (SELECT 1 FROM observations o JOIN folders f ON f.id = o.folder_id
      WHERE (o.id = (r.input ->> 'subject_observation_id')::uuid OR o.id IN (SELECT b.ref_id FROM run_outputs b WHERE b.run_id = r.id AND b.kind = 'block'))
        AND (o.run_id IS DISTINCT FROM r.id OR r.kind = 'investigate') AND NOT o.id = ANY(array_remove(holders, NULL)) AND f.admins_only)
  FROM runs r WHERE r.id = run
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION dashboard_has_run_in_flight(dashboard uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM runs r WHERE r.dashboard_id = dashboard AND r.state IN ('queued', 'running', 'canceling'))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION observation_has_run_in_flight(observation uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM runs r WHERE r.input ? 'subject_observation_id' AND r.input ->> 'subject_observation_id' = observation::text AND r.state IN ('queued', 'running', 'canceling'))
    OR EXISTS (SELECT 1 FROM run_outputs b JOIN runs r ON r.id = b.run_id
      WHERE b.kind = 'block' AND b.ref_kind = 'observation' AND b.ref_id = observation AND r.state IN ('queued', 'running', 'canceling'))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION dashboard_holds_restricted_run(dashboard uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM runs r WHERE r.dashboard_id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION observation_holds_restricted_run(observation uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM runs r WHERE r.input ? 'subject_observation_id' AND r.input ->> 'subject_observation_id' = observation::text
      AND run_answer_kept_with_admins(r.id, ARRAY[observation]))
    OR EXISTS (SELECT 1 FROM run_outputs b WHERE b.kind = 'block' AND b.ref_kind = 'observation' AND b.ref_id = observation
      AND run_answer_kept_with_admins(b.run_id, ARRAY[observation]))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION dashboard_holds_restricted_answer(dashboard uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM dashboard_versions v JOIN runs r ON r.id = v.run_id WHERE v.dashboard_id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
    OR EXISTS (SELECT 1 FROM dashboards d WHERE d.id = dashboard AND d.copied_restricted_answer)
    OR EXISTS (SELECT 1 FROM annotations n WHERE n.dashboard_id = dashboard AND n.copied_restricted_answer)
    OR EXISTS (SELECT 1 FROM dashboards d JOIN runs r ON r.id = d.created_run_id WHERE d.id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
    OR EXISTS (SELECT 1 FROM findings f JOIN runs r ON r.id = f.agent_request_id WHERE f.dashboard_id = dashboard AND f.annotation_id IS NOT NULL AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
    OR EXISTS (SELECT 1 FROM proposals p JOIN runs r ON r.id = p.run_id WHERE p.dashboard_id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
    OR EXISTS (SELECT 1 FROM threads t JOIN thread_messages m ON m.thread_id = t.id JOIN runs r ON r.id = m.run_id WHERE t.dashboard_id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
    OR EXISTS (SELECT 1 FROM annotations n JOIN threads t ON t.annotation_id = n.id JOIN thread_messages m ON m.thread_id = t.id JOIN runs r ON r.id = m.run_id WHERE n.dashboard_id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
    OR EXISTS (SELECT 1 FROM proposals p JOIN threads t ON t.proposal_id = p.id JOIN thread_messages m ON m.thread_id = t.id JOIN runs r ON r.id = m.run_id WHERE p.dashboard_id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION observation_holds_restricted_answer(observation uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM observations o WHERE o.id = observation AND o.copied_restricted_answer)
    OR EXISTS (SELECT 1 FROM observation_blocks b JOIN runs r ON r.id = b.run_id WHERE b.observation_id = observation AND run_answer_kept_with_admins(r.id, ARRAY[observation]))
    OR EXISTS (SELECT 1 FROM findings f JOIN runs r ON r.id = f.agent_request_id WHERE f.observation_id = observation AND run_answer_kept_with_admins(r.id, ARRAY[observation]))
    OR EXISTS (SELECT 1 FROM threads t JOIN thread_messages m ON m.thread_id = t.id JOIN runs r ON r.id = m.run_id WHERE t.observation_id = observation AND run_answer_kept_with_admins(r.id, ARRAY[observation]))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION keep_copies_of_run(run uuid) RETURNS void
    LANGUAGE sql
    AS $$
  UPDATE dashboards x SET copied_restricted_answer = true
  WHERE NOT x.copied_restricted_answer
    AND (x.created_run_id = run
      OR x.id IN (SELECT v.dashboard_id FROM dashboard_versions v WHERE v.run_id = run)
      OR x.id IN (SELECT f.dashboard_id FROM findings f WHERE f.agent_request_id = run AND f.annotation_id IS NOT NULL)
      OR x.id IN (SELECT p.dashboard_id FROM proposals p WHERE p.run_id = run)
      OR x.id IN (SELECT t.dashboard_id FROM threads t JOIN thread_messages m ON m.thread_id = t.id WHERE m.run_id = run)
      OR x.id IN (SELECT n.dashboard_id FROM annotations n JOIN threads t ON t.annotation_id = n.id JOIN thread_messages m ON m.thread_id = t.id WHERE m.run_id = run)
      OR x.id IN (SELECT p.dashboard_id FROM proposals p JOIN threads t ON t.proposal_id = p.id JOIN thread_messages m ON m.thread_id = t.id WHERE m.run_id = run))
    AND run_answer_kept_with_admins(run, ARRAY[x.id]);
  UPDATE observations x SET copied_restricted_answer = true
  WHERE NOT x.copied_restricted_answer
    AND (x.id IN (SELECT b.observation_id FROM observation_blocks b WHERE b.run_id = run)
      OR x.id IN (SELECT f.observation_id FROM findings f WHERE f.agent_request_id = run)
      OR x.id IN (SELECT t.observation_id FROM threads t JOIN thread_messages m ON m.thread_id = t.id WHERE m.run_id = run))
    AND run_answer_kept_with_admins(run, ARRAY[x.id]);
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_dashboard_findings() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  DELETE FROM findings WHERE dashboard_id = OLD.id AND observation_id IS NULL;
  DELETE FROM findings f USING runs r
  WHERE r.dashboard_id = OLD.id AND f.agent_request_id = r.id AND f.observation_id IS NULL;
  RETURN OLD;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION mark_runs_kept_by_deleted_subject() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  UPDATE runs r SET read_restricted = true
  FROM (
    SELECT x.id, ARRAY[x.dashboard_id, (x.input ->> 'subject_observation_id')::uuid]
        || ARRAY(SELECT b.ref_id FROM run_outputs b WHERE b.run_id = x.id AND b.kind = 'block') AS subjects
    FROM runs x
    WHERE x.dashboard_id = OLD.id
      OR (x.input ? 'subject_observation_id' AND x.input ->> 'subject_observation_id' = OLD.id::text)
      OR x.id IN (SELECT b.run_id FROM run_outputs b WHERE b.kind = 'block' AND b.ref_kind = 'observation' AND b.ref_id = OLD.id)
  ) s
  WHERE r.id = s.id AND NOT r.read_restricted
    AND run_answer_kept_with_admins(r.id, array_remove(s.subjects, OLD.id));
  RETURN OLD;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION inbox_superseded(a activity, reader uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT a.type = 'thread.replied' AND (
    EXISTS (
      SELECT 1 FROM activity m
      WHERE m.xid = a.xid AND m.type = 'thread.mentioned' AND m.target_id = a.target_id
        AND m.data->>'message_id' = a.data->>'message_id'
        AND m.data->'mentioned'->>'kind' = 'user' AND m.data->'mentioned'->>'id' = reader::text
    )
    OR EXISTS (
      SELECT 1 FROM thread_messages m
      JOIN runs r ON r.id = m.run_id
      WHERE m.id = (a.data->>'message_id')::uuid AND m.run_failed
        AND r.state = 'failed' AND r.requested_by_kind = 'user' AND r.requested_by_id = reader
        AND NOT EXISTS (SELECT 1 FROM runs c WHERE c.continues_id = r.id)
    )
  )
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION inbox_reason(a activity, reader uuid, editable uuid[], repair_prefix text) RETURNS text
    LANGUAGE sql STABLE
    AS $$
  SELECT CASE
    WHEN a.type = 'proposal.opened' AND a.folder_id = ANY(editable) AND EXISTS (
      SELECT 1 FROM proposals p
      WHERE p.id = a.target_id AND p.state = 'open' AND CASE WHEN p.awaits = 'requester'
        THEN p.author_kind = 'user' AND p.author_id = reader
        ELSE NOT (p.author_kind = 'user' AND p.author_id = reader) END
    ) THEN 'proposal'
    WHEN a.type = 'observation.block_added' AND a.data->>'state' = 'requested'
      AND NOT (a.actor_kind = 'user' AND a.actor_id = reader) AND EXISTS (
      SELECT 1 FROM observations o
      JOIN observation_blocks b ON b.observation_id = o.id
      WHERE o.id = a.target_id AND b.id = (a.data->>'block_id')::uuid AND b.state = 'requested'
        AND o.created_by_kind = 'user' AND o.created_by_id = reader AND o.folder_id = ANY(editable)
    ) THEN 'requested_block'
    WHEN a.type = 'thread.mentioned' AND NOT (a.actor_kind = 'user' AND a.actor_id = reader)
      AND a.data->'mentioned'->>'kind' = 'user' AND a.data->'mentioned'->>'id' = reader::text
    THEN 'mention'
    WHEN a.type = 'thread.replied' AND (
      (NOT (a.actor_kind = 'user' AND a.actor_id = reader) AND EXISTS (
        SELECT 1 FROM thread_messages reply
        JOIN thread_messages earlier ON earlier.thread_id = reply.thread_id AND earlier.created_at < reply.created_at
        WHERE reply.id = (a.data->>'message_id')::uuid AND reply.thread_id = a.target_id
          AND earlier.author_kind = 'user' AND earlier.author_id = reader
      ))
      OR (a.run_id IS NOT NULL AND EXISTS (
        SELECT 1 FROM runs r
        WHERE r.id = a.run_id AND r.requested_by_kind = 'user' AND r.requested_by_id = reader
      ))
    ) THEN 'reply'
    WHEN a.type = 'run.failed' AND EXISTS (
      SELECT 1 FROM runs r
      WHERE r.id = a.target_id AND r.requested_by_kind = 'user' AND r.requested_by_id = reader AND r.state = 'failed'
        AND NOT EXISTS (SELECT 1 FROM runs c WHERE c.continues_id = r.id)
    ) THEN 'run_failed'
    WHEN a.type = 'run.succeeded' AND EXISTS (
      SELECT 1 FROM runs r
      LEFT JOIN messages t ON t.id = r.message_id
      WHERE r.id = a.target_id AND r.requested_by_kind = 'user' AND r.requested_by_id = reader
        AND r.intent = 'apply' AND r.input ? 'base_version' AND starts_with(COALESCE(r.input ->> 'prompt', t.body, ''), repair_prefix)
        AND EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'version')
    ) THEN 'repaired'
    WHEN a.type IN ('proposal.merged', 'proposal.discarded')
      AND NOT (a.actor_kind = 'user' AND a.actor_id = reader) AND EXISTS (
      SELECT 1 FROM proposals p
      WHERE p.id = a.target_id AND p.author_kind = 'user' AND p.author_id = reader
    ) THEN 'proposal_closed'
    WHEN a.type = 'access_request.opened' AND EXISTS (
      SELECT 1 FROM access_requests r
      WHERE r.id = a.target_id AND reader = ANY(r.granters) AND (access_request_open(r) OR (r.granted_at IS NULL AND EXISTS (
        SELECT 1 FROM person_state s WHERE s.kind = 'inbox_item' AND s.seq = a.seq AND s.user_id = reader AND s.done
      )))
    ) THEN 'access_request'
    WHEN a.type = 'datasource_access.requested' AND EXISTS (
      SELECT 1 FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE m.user_id = reader AND m.workspace_id = a.workspace_id AND m.role = 'admin' AND u.deactivated_at IS NULL
    ) AND EXISTS (
      SELECT 1 FROM datasource_access_requests r
      WHERE r.id = a.target_id AND (datasource_access_request_open(r) OR EXISTS (
        SELECT 1 FROM person_state s WHERE s.kind = 'inbox_item' AND s.seq = a.seq AND s.user_id = reader AND s.done
      ))
    ) THEN 'datasource_access'
    WHEN a.type IN ('saved_agent.woke', 'saved_agent.wake_refused') AND a.data->'notify' @> to_jsonb(reader::text)
    THEN 'saved_agent_wake'
  END
$$;
-- +goose StatementEnd

DROP TRIGGER agent_requests_keep_copies ON agent_requests;
DROP TRIGGER agent_requests_unsaved_findings ON agent_requests;
CREATE TRIGGER runs_keep_copies BEFORE DELETE ON runs FOR EACH ROW EXECUTE FUNCTION keep_copies_of_deleted_run();
CREATE TRIGGER runs_unsaved_findings BEFORE DELETE ON runs FOR EACH ROW EXECUTE FUNCTION delete_unsaved_findings();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION schema_problems() RETURNS SETOF text
    LANGUAGE sql STABLE
    AS $$
    WITH tally (rule, side, workspace_id, n) AS (
        SELECT 'observation_links pin rows and observation_pins', 'new', workspace_id, count(*) FROM observation_links WHERE kind = 'pin' GROUP BY workspace_id
        UNION ALL SELECT 'observation_links pin rows and observation_pins', 'old', workspace_id, count(*) FROM observation_pins GROUP BY workspace_id
        UNION ALL SELECT 'observation_links link rows and observation_dashboards', 'new', workspace_id, count(*) FROM observation_links WHERE kind = 'link' GROUP BY workspace_id
        UNION ALL SELECT 'observation_links link rows and observation_dashboards', 'old', workspace_id, count(*) FROM observation_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'datasource access requests in access_requests and datasource_access_requests', 'new', workspace_id, count(*) FROM access_requests WHERE target_kind = 'datasource' GROUP BY workspace_id
        UNION ALL SELECT 'datasource access requests in access_requests and datasource_access_requests', 'old', workspace_id, count(*) FROM datasource_access_requests GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind tools and mcp_sources', 'new', workspace_id, count(*) FROM datasources WHERE kind = 'tools' GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind tools and mcp_sources', 'old', workspace_id, count(*) FROM mcp_sources GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind import and grafana_connections', 'new', workspace_id, count(*) FROM datasources WHERE kind = 'import' GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind import and grafana_connections', 'old', workspace_id, count(*) FROM grafana_connections GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'new', workspace_id, count(*) FROM provisioned_files GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'old', workspace_id, count(*) FROM provisioned_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'old', workspace_id, count(*) FROM applied_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'old', workspace_id, count(*) FROM provision_errors GROUP BY workspace_id
        UNION ALL SELECT 'mcp_source_tools with a datasource_id and all mcp_source_tools', 'new', workspace_id, count(*) FROM mcp_source_tools WHERE datasource_id IS NOT NULL GROUP BY workspace_id
        UNION ALL SELECT 'mcp_source_tools with a datasource_id and all mcp_source_tools', 'old', workspace_id, count(*) FROM mcp_source_tools GROUP BY workspace_id
        UNION ALL SELECT 'grafana_syncs with a datasource_id and all grafana_syncs', 'new', workspace_id, count(*) FROM grafana_syncs WHERE datasource_id IS NOT NULL GROUP BY workspace_id
        UNION ALL SELECT 'grafana_syncs with a datasource_id and all grafana_syncs', 'old', workspace_id, count(*) FROM grafana_syncs GROUP BY workspace_id
        UNION ALL SELECT 'thread_id_map rows and threads', 'new', workspace_id, count(*) FROM thread_id_map GROUP BY workspace_id
        UNION ALL SELECT 'thread_id_map rows and threads', 'old', workspace_id, count(*) FROM threads GROUP BY workspace_id
    ),
    broken (workspace_id, what) AS (
        SELECT c.workspace_id, 'chats with no private conversation of the same id, owner and subject'
        FROM chats c
        WHERE NOT (c.owner_kind = 'service_account' AND NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = c.workspace_id AND a.service_account_id = c.owner_id))
          AND NOT EXISTS (
              SELECT 1 FROM conversations v
              WHERE v.workspace_id = c.workspace_id AND v.id = c.id AND v.visibility = 'private'
                AND v.owner_kind = CASE c.owner_kind WHEN 'user' THEN 'person' ELSE 'agent' END
                AND v.owner_id IS NOT DISTINCT FROM CASE c.owner_kind WHEN 'user' THEN c.owner_id
                    ELSE (SELECT a.id FROM agents a WHERE a.workspace_id = c.workspace_id AND a.service_account_id = c.owner_id) END
                AND v.dashboard_id IS NOT DISTINCT FROM c.dashboard_id AND v.observation_id IS NOT DISTINCT FROM c.observation_id)
        UNION ALL
        SELECT v.workspace_id, 'private conversations with no chats row'
        FROM conversations v
        WHERE v.visibility = 'private' AND NOT EXISTS (SELECT 1 FROM chats c WHERE c.workspace_id = v.workspace_id AND c.id = v.id)
        UNION ALL
        SELECT tm.workspace_id, 'thread_messages with no message of the same id, body and creation time in their thread conversation'
        FROM thread_messages tm
        LEFT JOIN thread_id_map mp ON mp.workspace_id = tm.workspace_id AND mp.thread_id = tm.thread_id
        WHERE NOT EXISTS (
            SELECT 1 FROM messages m
            WHERE m.workspace_id = tm.workspace_id AND m.id = tm.id AND m.body = tm.body AND m.created_at = tm.created_at AND m.conversation_id = mp.conversation_id)
        UNION ALL
        SELECT t.workspace_id, 'threads whose map row or messages do not put their first message at the root of the others'
        FROM threads t
        JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id
        CROSS JOIN LATERAL (SELECT (t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL) AS page,
            (SELECT x.id FROM thread_messages x WHERE x.thread_id = t.id ORDER BY x.created_at, x.id LIMIT 1) AS root_id) s
        WHERE mp.message_id IS DISTINCT FROM CASE WHEN s.page THEN NULL ELSE s.root_id END
           OR EXISTS (
               SELECT 1 FROM thread_messages x JOIN messages m ON m.workspace_id = x.workspace_id AND m.id = x.id
               WHERE x.thread_id = t.id AND m.thread_id IS DISTINCT FROM CASE WHEN s.page OR x.id = s.root_id THEN NULL ELSE s.root_id END)
        UNION ALL
        SELECT t.workspace_id, 'annotation and finding threads whose first message does not carry the anchor that names them'
        FROM threads t
        JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id AND mp.message_id IS NOT NULL
        JOIN messages m ON m.workspace_id = t.workspace_id AND m.id = mp.message_id
        WHERE (t.finding_id IS NOT NULL AND m.refs #>> '{anchor,finding_id}' IS DISTINCT FROM t.finding_id::text)
           OR (t.finding_id IS NULL AND t.annotation_id IS NOT NULL AND m.refs #>> '{anchor,annotation_id}' IS DISTINCT FROM t.annotation_id::text)
        UNION ALL
        SELECT n.workspace_id, 'runs in a conversation with no message that started them'
        FROM runs n
        WHERE n.conversation_id IS NOT NULL AND n.message_id IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM agent_requests r JOIN thread_id_map mp ON mp.workspace_id = r.workspace_id AND mp.thread_id = r.comment_id AND mp.message_id IS NULL
              WHERE r.id = n.id)
        UNION ALL
        SELECT m.workspace_id, 'runs with more than one run message'
        FROM messages m
        WHERE m.kind = 'run'
        GROUP BY m.workspace_id, m.run_id
        HAVING count(*) > 1
        UNION ALL
        SELECT m.workspace_id, 'run messages outside the thread of the message that started their run'
        FROM messages m
        JOIN runs n ON n.workspace_id = m.workspace_id AND n.id = m.run_id
        JOIN messages x ON x.workspace_id = n.workspace_id AND x.id = n.message_id
        WHERE m.kind = 'run'
          AND m.thread_id IS DISTINCT FROM CASE
              WHEN EXISTS (SELECT 1 FROM thread_messages tm JOIN threads t ON t.id = tm.thread_id WHERE tm.id = x.id AND t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL) THEN NULL
              ELSE COALESCE(x.thread_id, x.id) END
        UNION ALL
        SELECT v.workspace_id, 'dashboard_versions made by a run that lack the run_id or the version output'
        FROM dashboard_versions v
        WHERE v.agent_request_id IS NOT NULL AND EXISTS (SELECT 1 FROM runs n WHERE n.id = v.agent_request_id)
          AND (v.run_id IS DISTINCT FROM v.agent_request_id
               OR NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = v.agent_request_id AND o.kind = 'version' AND o.ref_id = v.dashboard_id AND o.ref_version = v.version))
        UNION ALL
        SELECT p.workspace_id, 'proposals made by a run that lack the proposal output'
        FROM proposals p
        WHERE p.run_id IS NOT NULL AND EXISTS (SELECT 1 FROM runs n WHERE n.id = p.run_id)
          AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = p.run_id AND o.kind = 'proposal' AND o.ref_id = p.id)
        UNION ALL
        SELECT f.workspace_id, 'findings whose answer_id is not the run they were saved by'
        FROM findings f
        WHERE f.agent_request_id IS NOT NULL AND f.answer_id <> f.agent_request_id
        UNION ALL
        SELECT n.workspace_id, 'runs whose last_output_seq is below the seq of one of their outputs'
        FROM runs n
        WHERE n.last_output_seq < (SELECT max(o.seq) FROM run_outputs o WHERE o.run_id = n.id)
        UNION ALL
        SELECT tr.workspace_id, 'thread_reads with no read row in person_state'
        FROM thread_reads tr
        JOIN thread_id_map mp ON mp.workspace_id = tr.workspace_id AND mp.thread_id = tr.thread_id
        WHERE NOT EXISTS (
            SELECT 1 FROM person_state p
            WHERE p.workspace_id = tr.workspace_id AND p.user_id = tr.user_id AND p.kind = 'read'
              AND p.target_kind = CASE WHEN mp.message_id IS NULL THEN 'conversation' ELSE 'message' END
              AND p.target_id = COALESCE(mp.message_id, mp.conversation_id))
        UNION ALL
        SELECT d.workspace_id, 'dashboards with a dashboard_health row but no health'
        FROM dashboards d
        JOIN dashboard_health h ON h.workspace_id = d.workspace_id AND h.dashboard_id = d.id
        WHERE d.health IS NULL
        UNION ALL
        SELECT d.workspace_id, 'dashboards with an imports row but no import'
        FROM dashboards d
        JOIN imports i ON i.workspace_id = d.workspace_id AND i.dashboard_id = d.id
        WHERE d.import IS NULL
        UNION ALL
        SELECT d.workspace_id, 'dashboards of the starter content that are not created_via starter'
        FROM dashboards d
        WHERE d.created_via <> 'starter'
          AND (d.id IN (SELECT s.ref FROM starter_content s WHERE s.workspace_id = d.workspace_id AND s.key LIKE 'audit/dashboards/%')
            OR (d.created_by_kind = 'service_account' AND d.created_by_id = '6f1e0c52-7072-4f76-8973-696f6e696e67'
                AND EXISTS (SELECT 1 FROM folders f
                    WHERE f.workspace_id = d.workspace_id AND f.id = d.folder_id AND f.admins_only
                      AND f.created_by_kind = 'service_account' AND f.created_by_id = '6f1e0c52-7072-4f76-8973-696f6e696e67')))
        UNION ALL
        SELECT m.workspace_id, 'messages whose mentions differ from their thread_mentions rows'
        FROM messages m
        JOIN (SELECT workspace_id, message_id, count(*) AS n FROM thread_mentions GROUP BY workspace_id, message_id) x ON x.workspace_id = m.workspace_id AND x.message_id = m.id
        WHERE COALESCE(jsonb_array_length(m.refs -> 'mentions'), 0) <> x.n
        UNION ALL
        SELECT w.id, 'workspaces without exactly one Observer agent'
        FROM workspaces w
        WHERE (NULLIF(current_setting('slashobserve.workspace_id', true), '') IS NULL OR w.id = NULLIF(current_setting('slashobserve.workspace_id', true), '')::uuid)
          AND (SELECT count(*) FROM agents a WHERE a.workspace_id = w.id AND a.builtin AND a.owner_id IS NULL) <> 1
        UNION ALL
        SELECT u.workspace_id, 'grants and service accounts that requests, threads or chats use with no agent row'
        FROM (
            WITH used AS (
                SELECT workspace_id, 'grant' AS kind, assigned_id AS id FROM agent_requests WHERE assigned_kind = 'grant'
                UNION SELECT workspace_id, 'grant', agent_id FROM threads WHERE agent_kind = 'grant'
                UNION SELECT workspace_id, 'service_account', assigned_id FROM agent_requests WHERE assigned_kind = 'service_account'
                UNION SELECT workspace_id, 'service_account', agent_id FROM threads WHERE agent_kind = 'service_account'
                UNION SELECT workspace_id, 'service_account', owner_id FROM chats WHERE owner_kind = 'service_account'
            )
            SELECT g.workspace_id FROM oauth_grants g
            JOIN used x ON x.kind = 'grant' AND x.workspace_id = g.workspace_id AND x.id = g.id
            WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = g.workspace_id AND a.grant_id = g.id)
            UNION ALL
            SELECT s.workspace_id FROM service_accounts s
            JOIN used x ON x.kind = 'service_account' AND x.workspace_id = s.workspace_id AND x.id = s.id
            WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = s.workspace_id AND a.service_account_id = s.id)
        ) u
        UNION ALL
        SELECT t.workspace_id, 'run_tokens whose run_id is not their agent_request_id'
        FROM run_tokens t
        WHERE t.run_id IS DISTINCT FROM t.agent_request_id AND EXISTS (SELECT 1 FROM runs n WHERE n.id = t.agent_request_id)
    )
    SELECT format('%s differ in workspace %s: %s in the new table, %s in the old one',
                  rule, workspace_id, COALESCE(sum(n) FILTER (WHERE side = 'new'), 0), COALESCE(sum(n) FILTER (WHERE side = 'old'), 0))
    FROM tally
    GROUP BY rule, workspace_id
    HAVING COALESCE(sum(n) FILTER (WHERE side = 'new'), 0) <> COALESCE(sum(n) FILTER (WHERE side = 'old'), 0)
    UNION ALL
    SELECT format('workspace %s holds %s access requests of a dashboard or observation without their target_kind and target_id', workspace_id, count(*))
    FROM access_requests
    WHERE (dashboard_id IS NOT NULL OR observation_id IS NOT NULL)
      AND (target_kind IS NULL OR target_id IS DISTINCT FROM COALESCE(dashboard_id, observation_id))
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s access requests with no decision that are no longer open', workspace_id, count(*))
    FROM access_requests r
    WHERE (dashboard_id IS NOT NULL OR observation_id IS NOT NULL) AND decision IS NULL
      AND NOT (r.granted_at IS NULL
           AND r.created_at >= COALESCE((SELECT tstamp FROM slashobserve_migrations WHERE version_id = 65 AND is_applied ORDER BY id DESC LIMIT 1), now()) - interval '30 days'
           AND NOT EXISTS (SELECT 1 FROM person_state s WHERE s.kind = 'inbox_item' AND s.seq = r.activity_seq AND s.done AND s.user_id = ANY(r.granters)))
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s dashboard_views rows without day, views or last_viewed_at', workspace_id, count(*))
    FROM dashboard_views
    WHERE day IS NULL OR views IS NULL OR last_viewed_at IS NULL
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s mcp_source_tools or grafana_syncs that point at a datasource other than their source or connection', workspace_id, count(*))
    FROM (
        SELECT workspace_id FROM mcp_source_tools WHERE datasource_id IS NOT NULL AND datasource_id <> source_id
        UNION ALL
        SELECT workspace_id FROM grafana_syncs WHERE datasource_id IS NOT NULL AND datasource_id <> connection_id
    ) pointing_elsewhere
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s grafana_syncs whose items differ in number from their grafana_sync_items rows', s.workspace_id, count(*))
    FROM grafana_syncs s
    LEFT JOIN (SELECT workspace_id, sync_id, count(*) AS n FROM grafana_sync_items GROUP BY workspace_id, sync_id) i
        ON i.workspace_id = s.workspace_id AND i.sync_id = s.id
    WHERE jsonb_array_length(s.items) <> COALESCE(i.n, 0)
    GROUP BY s.workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s model_provider_lists rows that their provider does not show a copy of', l.workspace_id, count(*))
    FROM model_provider_lists l
    JOIN model_providers p ON p.workspace_id = l.workspace_id AND p.uid = l.provider
    WHERE (l.fetched_at IS NOT NULL OR l.failure IS NOT NULL OR l.models <> '[]'::jsonb OR cardinality(l.hidden) > 0)
      AND p.listed_at IS NULL AND p.list_failure IS NULL AND p.listed_models = '[]'::jsonb AND cardinality(p.hidden_models) = 0
    GROUP BY l.workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s %s', workspace_id, count(*), what)
    FROM broken
    GROUP BY workspace_id, what
    UNION ALL
    SELECT 'the audit export job state is behind audit_export_cursor'
    FROM audit_export_cursor c
    WHERE NOT EXISTS (
        SELECT 1 FROM jobs j
        WHERE j.name = 'audit_export' AND j.state ? 'xid' AND j.state ? 'seq'
          AND ((j.state ->> 'xid')::xid8, (j.state ->> 'seq')::bigint) >= (c.xid, c.seq)
    )
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
CREATE OR REPLACE FUNCTION schema_problems() RETURNS SETOF text
    LANGUAGE sql STABLE
    AS $$
    WITH tally (rule, side, workspace_id, n) AS (
        SELECT 'person_state star rows and dashboard_stars', 'new', workspace_id, count(*) FROM person_state WHERE kind = 'star' GROUP BY workspace_id
        UNION ALL SELECT 'person_state star rows and dashboard_stars', 'old', workspace_id, count(*) FROM dashboard_stars GROUP BY workspace_id
        UNION ALL SELECT 'person_state home rows and home_dashboards', 'new', workspace_id, count(*) FROM person_state WHERE kind = 'home' GROUP BY workspace_id
        UNION ALL SELECT 'person_state home rows and home_dashboards', 'old', workspace_id, count(*) FROM home_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'person_state inbox_item rows and inbox_item_states', 'new', workspace_id, count(*) FROM person_state WHERE kind = 'inbox_item' GROUP BY workspace_id
        UNION ALL SELECT 'person_state inbox_item rows and inbox_item_states', 'old', workspace_id, count(*) FROM inbox_item_states GROUP BY workspace_id
        UNION ALL SELECT 'person_state inbox_cursor rows and inbox_cursors', 'new', workspace_id, count(*) FROM person_state WHERE kind = 'inbox_cursor' GROUP BY workspace_id
        UNION ALL SELECT 'person_state inbox_cursor rows and inbox_cursors', 'old', workspace_id, count(*) FROM inbox_cursors GROUP BY workspace_id
        UNION ALL SELECT 'observation_links pin rows and observation_pins', 'new', workspace_id, count(*) FROM observation_links WHERE kind = 'pin' GROUP BY workspace_id
        UNION ALL SELECT 'observation_links pin rows and observation_pins', 'old', workspace_id, count(*) FROM observation_pins GROUP BY workspace_id
        UNION ALL SELECT 'observation_links link rows and observation_dashboards', 'new', workspace_id, count(*) FROM observation_links WHERE kind = 'link' GROUP BY workspace_id
        UNION ALL SELECT 'observation_links link rows and observation_dashboards', 'old', workspace_id, count(*) FROM observation_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'datasource access requests in access_requests and datasource_access_requests', 'new', workspace_id, count(*) FROM access_requests WHERE target_kind = 'datasource' GROUP BY workspace_id
        UNION ALL SELECT 'datasource access requests in access_requests and datasource_access_requests', 'old', workspace_id, count(*) FROM datasource_access_requests GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind tools and mcp_sources', 'new', workspace_id, count(*) FROM datasources WHERE kind = 'tools' GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind tools and mcp_sources', 'old', workspace_id, count(*) FROM mcp_sources GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind import and grafana_connections', 'new', workspace_id, count(*) FROM datasources WHERE kind = 'import' GROUP BY workspace_id
        UNION ALL SELECT 'datasources of kind import and grafana_connections', 'old', workspace_id, count(*) FROM grafana_connections GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'new', workspace_id, count(*) FROM provisioned_files GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'old', workspace_id, count(*) FROM provisioned_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'old', workspace_id, count(*) FROM applied_dashboards GROUP BY workspace_id
        UNION ALL SELECT 'provisioned_files and provisioned_dashboards, applied_dashboards and provision_errors', 'old', workspace_id, count(*) FROM provision_errors GROUP BY workspace_id
        UNION ALL SELECT 'mcp_source_tools with a datasource_id and all mcp_source_tools', 'new', workspace_id, count(*) FROM mcp_source_tools WHERE datasource_id IS NOT NULL GROUP BY workspace_id
        UNION ALL SELECT 'mcp_source_tools with a datasource_id and all mcp_source_tools', 'old', workspace_id, count(*) FROM mcp_source_tools GROUP BY workspace_id
        UNION ALL SELECT 'grafana_syncs with a datasource_id and all grafana_syncs', 'new', workspace_id, count(*) FROM grafana_syncs WHERE datasource_id IS NOT NULL GROUP BY workspace_id
        UNION ALL SELECT 'grafana_syncs with a datasource_id and all grafana_syncs', 'old', workspace_id, count(*) FROM grafana_syncs GROUP BY workspace_id
        UNION ALL SELECT 'runs and agent_requests plus findings with no run', 'new', workspace_id, count(*) FROM runs GROUP BY workspace_id
        UNION ALL SELECT 'runs and agent_requests plus findings with no run', 'old', workspace_id, count(*) FROM agent_requests GROUP BY workspace_id
        UNION ALL SELECT 'runs and agent_requests plus findings with no run', 'old', workspace_id, count(*) FROM findings WHERE agent_request_id IS NULL GROUP BY workspace_id
        UNION ALL SELECT 'thread_id_map rows and threads', 'new', workspace_id, count(*) FROM thread_id_map GROUP BY workspace_id
        UNION ALL SELECT 'thread_id_map rows and threads', 'old', workspace_id, count(*) FROM threads GROUP BY workspace_id
        UNION ALL SELECT 'answer outputs and findings', 'new', workspace_id, count(*) FROM run_outputs WHERE kind = 'answer' GROUP BY workspace_id
        UNION ALL SELECT 'answer outputs and findings', 'old', workspace_id, count(*) FROM findings GROUP BY workspace_id
    ),
    broken (workspace_id, what) AS (
        SELECT c.workspace_id, 'chats with no private conversation of the same id, owner and subject'
        FROM chats c
        WHERE NOT (c.owner_kind = 'service_account' AND NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = c.workspace_id AND a.service_account_id = c.owner_id))
          AND NOT EXISTS (
              SELECT 1 FROM conversations v
              WHERE v.workspace_id = c.workspace_id AND v.id = c.id AND v.visibility = 'private'
                AND v.owner_kind = CASE c.owner_kind WHEN 'user' THEN 'person' ELSE 'agent' END
                AND v.owner_id IS NOT DISTINCT FROM CASE c.owner_kind WHEN 'user' THEN c.owner_id
                    ELSE (SELECT a.id FROM agents a WHERE a.workspace_id = c.workspace_id AND a.service_account_id = c.owner_id) END
                AND v.dashboard_id IS NOT DISTINCT FROM c.dashboard_id AND v.observation_id IS NOT DISTINCT FROM c.observation_id)
        UNION ALL
        SELECT v.workspace_id, 'private conversations with no chats row'
        FROM conversations v
        WHERE v.visibility = 'private' AND NOT EXISTS (SELECT 1 FROM chats c WHERE c.workspace_id = v.workspace_id AND c.id = v.id)
        UNION ALL
        SELECT r.workspace_id, 'agent_requests with no run of the same id'
        FROM agent_requests r
        WHERE NOT EXISTS (SELECT 1 FROM runs n WHERE n.id = r.id)
        UNION ALL
        SELECT n.workspace_id, 'runs that are neither an agent request nor the system run of a finding with no run'
        FROM runs n
        WHERE NOT EXISTS (SELECT 1 FROM agent_requests r WHERE r.id = n.id)
          AND NOT (n.origin = 'system' AND EXISTS (SELECT 1 FROM findings f WHERE f.id = n.id AND f.agent_request_id IS NULL))
        UNION ALL
        SELECT n.workspace_id, 'runs whose event count differs from their steps, check failures and cancel request'
        FROM runs n
        JOIN agent_requests r ON r.workspace_id = n.workspace_id AND r.id = n.id
        CROSS JOIN LATERAL (SELECT COALESCE(jsonb_array_length(r.steps), 0) + (r.check_failures > 0)::int + (r.cancel_requested_at IS NOT NULL)::int AS expected) e
        WHERE n.last_event_seq <> e.expected OR (SELECT count(*) FROM run_events x WHERE x.run_id = n.id) <> e.expected
        UNION ALL
        SELECT tm.workspace_id, 'thread_messages with no message of the same id, body and creation time in their thread conversation'
        FROM thread_messages tm
        LEFT JOIN thread_id_map mp ON mp.workspace_id = tm.workspace_id AND mp.thread_id = tm.thread_id
        WHERE NOT EXISTS (
            SELECT 1 FROM messages m
            WHERE m.workspace_id = tm.workspace_id AND m.id = tm.id AND m.body = tm.body AND m.created_at = tm.created_at AND m.conversation_id = mp.conversation_id)
        UNION ALL
        SELECT t.workspace_id, 'threads whose map row or messages do not put their first message at the root of the others'
        FROM threads t
        JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id
        CROSS JOIN LATERAL (SELECT (t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL) AS page,
            (SELECT x.id FROM thread_messages x WHERE x.thread_id = t.id ORDER BY x.created_at, x.id LIMIT 1) AS root_id) s
        WHERE mp.message_id IS DISTINCT FROM CASE WHEN s.page THEN NULL ELSE s.root_id END
           OR EXISTS (
               SELECT 1 FROM thread_messages x JOIN messages m ON m.workspace_id = x.workspace_id AND m.id = x.id
               WHERE x.thread_id = t.id AND m.thread_id IS DISTINCT FROM CASE WHEN s.page OR x.id = s.root_id THEN NULL ELSE s.root_id END)
        UNION ALL
        SELECT t.workspace_id, 'annotation and finding threads whose first message does not carry the anchor that names them'
        FROM threads t
        JOIN thread_id_map mp ON mp.workspace_id = t.workspace_id AND mp.thread_id = t.id AND mp.message_id IS NOT NULL
        JOIN messages m ON m.workspace_id = t.workspace_id AND m.id = mp.message_id
        WHERE (t.finding_id IS NOT NULL AND m.refs #>> '{anchor,finding_id}' IS DISTINCT FROM t.finding_id::text)
           OR (t.finding_id IS NULL AND t.annotation_id IS NOT NULL AND m.refs #>> '{anchor,annotation_id}' IS DISTINCT FROM t.annotation_id::text)
        UNION ALL
        SELECT n.workspace_id, 'runs of a copied chat that are not a message of their own in that chat with the prompt as the body'
        FROM agent_requests r
        JOIN runs n ON n.workspace_id = r.workspace_id AND n.id = r.id
        JOIN conversations v ON v.workspace_id = r.workspace_id AND v.id = r.chat_id
        WHERE NOT (NOT n.read_restricted AND EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = n.workspace_id AND a.id::text = n.input #>> '{scope,agent,id}' AND a.owner_id IS NOT NULL))
          AND (n.message_id IS DISTINCT FROM n.id OR n.conversation_id IS DISTINCT FROM r.chat_id
               OR NOT EXISTS (SELECT 1 FROM messages m WHERE m.workspace_id = n.workspace_id AND m.id = n.id AND m.body = r.prompt))
        UNION ALL
        SELECT n.workspace_id, 'runs in a conversation with no message that started them'
        FROM runs n
        WHERE n.conversation_id IS NOT NULL AND n.message_id IS NULL
          AND NOT EXISTS (
              SELECT 1 FROM agent_requests r JOIN thread_id_map mp ON mp.workspace_id = r.workspace_id AND mp.thread_id = r.comment_id AND mp.message_id IS NULL
              WHERE r.id = n.id)
        UNION ALL
        SELECT m.workspace_id, 'runs with more than one run message'
        FROM messages m
        WHERE m.kind = 'run'
        GROUP BY m.workspace_id, m.run_id
        HAVING count(*) > 1
        UNION ALL
        SELECT m.workspace_id, 'run messages outside the thread of the message that started their run'
        FROM messages m
        JOIN runs n ON n.workspace_id = m.workspace_id AND n.id = m.run_id
        JOIN messages x ON x.workspace_id = n.workspace_id AND x.id = n.message_id
        WHERE m.kind = 'run'
          AND m.thread_id IS DISTINCT FROM CASE
              WHEN EXISTS (SELECT 1 FROM thread_messages tm JOIN threads t ON t.id = tm.thread_id WHERE tm.id = x.id AND t.observation_id IS NOT NULL AND t.anchor IS NULL AND t.block_id IS NULL) THEN NULL
              ELSE COALESCE(x.thread_id, x.id) END
        UNION ALL
        SELECT q.workspace_id, 'queued chat turns without exactly one queued message carrying their client id'
        FROM chat_queued_turns q
        JOIN conversations v ON v.workspace_id = q.workspace_id AND v.id = q.chat_id
        WHERE NOT (EXISTS (SELECT 1 FROM messages m WHERE m.workspace_id = q.workspace_id AND m.conversation_id = q.chat_id AND m.state <> 'queued' AND m.client_id = q.client_id::text)
            OR EXISTS (SELECT 1 FROM agent_requests r WHERE r.workspace_id = q.workspace_id AND r.chat_id = q.chat_id AND r.client_id = q.client_id))
          AND (SELECT count(*) FROM messages m WHERE m.workspace_id = q.workspace_id AND m.conversation_id = q.chat_id AND m.state = 'queued' AND m.client_id = q.client_id::text) <> 1
        UNION ALL
        SELECT n.workspace_id, 'saved agent runs outside their agent conversation or not started from a top-level wake or system message'
        FROM runs n
        JOIN agents a ON a.workspace_id = n.workspace_id AND a.id::text = n.input #>> '{scope,agent,id}' AND a.builtin AND a.owner_id IS NOT NULL
        WHERE NOT n.read_restricted
          AND NOT (
              EXISTS (SELECT 1 FROM conversations c WHERE c.workspace_id = a.workspace_id AND c.id = n.conversation_id AND c.visibility = 'shared' AND c.subject_kind = 'agent' AND c.agent_id = a.id)
              AND EXISTS (SELECT 1 FROM messages m WHERE m.workspace_id = n.workspace_id AND m.id = n.message_id AND m.conversation_id = n.conversation_id AND m.kind IN ('wake', 'system') AND m.thread_id IS NULL))
        UNION ALL
        SELECT f.workspace_id, 'trigger firings of a saved agent run that do not name the message of that run'
        FROM agent_trigger_firings f
        JOIN runs n ON n.workspace_id = f.workspace_id AND n.id = f.run_id
        JOIN agents a ON a.workspace_id = n.workspace_id AND a.id::text = n.input #>> '{scope,agent,id}' AND a.builtin AND a.owner_id IS NOT NULL
        WHERE NOT n.read_restricted AND f.message_id IS DISTINCT FROM n.message_id
        UNION ALL
        SELECT f.workspace_id, 'findings that are not exactly one answer on their run with their title, markdown and evidence'
        FROM findings f
        WHERE (SELECT count(*) FROM run_outputs o
               WHERE o.workspace_id = f.workspace_id AND o.run_id = COALESCE(f.agent_request_id, f.id) AND o.kind = 'answer' AND o.body ->> 'finding_id' = f.id::text
                 AND o.body ->> 'title' IS NOT DISTINCT FROM f.title AND o.body ->> 'markdown' IS NOT DISTINCT FROM f.markdown AND o.body -> 'evidence' IS NOT DISTINCT FROM f.evidence) <> 1
        UNION ALL
        SELECT x.workspace_id, 'activity rows on a finding that has no answer output'
        FROM activity x
        JOIN findings f ON f.workspace_id = x.workspace_id AND f.id = x.finding_id
        WHERE NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.workspace_id = f.workspace_id AND o.kind = 'answer' AND o.body ->> 'finding_id' = f.id::text)
        UNION ALL
        SELECT t.workspace_id, 'threads on a finding that has no answer output'
        FROM threads t
        JOIN findings f ON f.workspace_id = t.workspace_id AND f.id = t.finding_id
        WHERE NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.workspace_id = f.workspace_id AND o.kind = 'answer' AND o.body ->> 'finding_id' = f.id::text)
        UNION ALL
        SELECT r.workspace_id, 'agent_requests that apply a finding whose run is not the applies_run_id of their run'
        FROM agent_requests r
        JOIN findings f ON f.workspace_id = r.workspace_id AND f.id = r.applies_finding_id
        JOIN runs n ON n.workspace_id = r.workspace_id AND n.id = r.id
        WHERE n.applies_run_id IS DISTINCT FROM COALESCE(f.agent_request_id, f.id)
        UNION ALL
        SELECT v.workspace_id, 'dashboard_versions made by a run that lack the run_id or the version output'
        FROM dashboard_versions v
        WHERE v.agent_request_id IS NOT NULL AND EXISTS (SELECT 1 FROM runs n WHERE n.id = v.agent_request_id)
          AND (v.run_id IS DISTINCT FROM v.agent_request_id
               OR NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = v.agent_request_id AND o.kind = 'version' AND o.ref_id = v.dashboard_id AND o.ref_version = v.version))
        UNION ALL
        SELECT p.workspace_id, 'proposals made by a run that lack the proposal output'
        FROM proposals p
        WHERE p.run_id IS NOT NULL AND EXISTS (SELECT 1 FROM runs n WHERE n.id = p.run_id)
          AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = p.run_id AND o.kind = 'proposal' AND o.ref_id = p.id)
        UNION ALL
        SELECT r.workspace_id, 'suggestions that lack the proposal output on a dashboard'
        FROM agent_requests r
        WHERE r.suggestion IS NOT NULL AND EXISTS (SELECT 1 FROM runs n WHERE n.id = r.id)
          AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = r.id AND o.kind = 'proposal' AND o.ref_kind = 'dashboard')
        UNION ALL
        SELECT b.workspace_id, 'agent_request_builds that lack the draft output'
        FROM agent_request_builds b
        WHERE EXISTS (SELECT 1 FROM runs n WHERE n.id = b.agent_request_id)
          AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = b.agent_request_id AND o.kind = 'draft')
        UNION ALL
        SELECT p.workspace_id, 'evidence_pins that lack the placement output'
        FROM evidence_pins p
        WHERE EXISTS (SELECT 1 FROM runs n WHERE n.id = p.agent_request_id)
          AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = p.agent_request_id AND o.kind = 'placement' AND o.body ->> 'pin_id' = p.id::text)
        UNION ALL
        SELECT s.workspace_id, 'kept findings, observation runs and run blocks of an observation that lack the block output'
        FROM (
            SELECT f.workspace_id, COALESCE(f.agent_request_id, f.id) AS run_id, f.observation_id FROM findings f WHERE f.kept_at IS NOT NULL AND f.observation_id IS NOT NULL
            UNION
            SELECT r.workspace_id, r.id, r.observation_id FROM agent_requests r WHERE r.observation_id IS NOT NULL
            UNION
            SELECT k.workspace_id, COALESCE(k.run_id, (k.body ->> 'run_id')::uuid), k.observation_id FROM observation_blocks k
            WHERE k.kind = 'run' AND (k.run_id IS NOT NULL OR k.body ? 'run_id')
        ) s
        WHERE EXISTS (SELECT 1 FROM runs n WHERE n.id = s.run_id)
          AND NOT EXISTS (SELECT 1 FROM run_outputs o WHERE o.run_id = s.run_id AND o.kind = 'block' AND o.ref_id = s.observation_id)
        UNION ALL
        SELECT c.workspace_id, 'pinned or archived chats with no pin or archive for their owner'
        FROM chats c
        JOIN conversations v ON v.workspace_id = c.workspace_id AND v.id = c.id
        CROSS JOIN LATERAL (VALUES ('pin', c.pinned_at), ('archive', c.archived_at)) s(kind, at)
        WHERE c.owner_kind = 'user' AND s.at IS NOT NULL AND EXISTS (SELECT 1 FROM users u WHERE u.id = c.owner_id)
          AND NOT EXISTS (SELECT 1 FROM person_state p WHERE p.workspace_id = c.workspace_id AND p.user_id = c.owner_id AND p.kind = s.kind AND p.target_kind = 'conversation' AND p.target_id = c.id)
        UNION ALL
        SELECT r.workspace_id, 'pinned or archived agent_requests with no pin or archive for their requester'
        FROM agent_requests r
        JOIN runs n ON n.workspace_id = r.workspace_id AND n.id = r.id
        CROSS JOIN LATERAL (VALUES ('pin', r.pinned_at), ('archive', r.archived_at)) s(kind, at)
        WHERE r.requested_by_kind = 'user' AND s.at IS NOT NULL AND EXISTS (SELECT 1 FROM users u WHERE u.id = r.requested_by_id)
          AND NOT EXISTS (SELECT 1 FROM person_state p WHERE p.workspace_id = r.workspace_id AND p.user_id = r.requested_by_id AND p.kind = s.kind AND p.target_kind = 'run' AND p.target_id = r.id)
        UNION ALL
        SELECT tr.workspace_id, 'thread_reads with no read row in person_state'
        FROM thread_reads tr
        JOIN thread_id_map mp ON mp.workspace_id = tr.workspace_id AND mp.thread_id = tr.thread_id
        WHERE NOT EXISTS (
            SELECT 1 FROM person_state p
            WHERE p.workspace_id = tr.workspace_id AND p.user_id = tr.user_id AND p.kind = 'read'
              AND p.target_kind = CASE WHEN mp.message_id IS NULL THEN 'conversation' ELSE 'message' END
              AND p.target_id = COALESCE(mp.message_id, mp.conversation_id))
        UNION ALL
        SELECT d.workspace_id, 'dashboards with a dashboard_health row but no health'
        FROM dashboards d
        JOIN dashboard_health h ON h.workspace_id = d.workspace_id AND h.dashboard_id = d.id
        WHERE d.health IS NULL
        UNION ALL
        SELECT d.workspace_id, 'dashboards with an imports row but no import'
        FROM dashboards d
        JOIN imports i ON i.workspace_id = d.workspace_id AND i.dashboard_id = d.id
        WHERE d.import IS NULL
        UNION ALL
        SELECT d.workspace_id, 'dashboards of the starter content that are not created_via starter'
        FROM dashboards d
        WHERE d.created_via <> 'starter'
          AND (d.id IN (SELECT s.ref FROM starter_content s WHERE s.workspace_id = d.workspace_id AND s.key LIKE 'audit/dashboards/%')
            OR (d.created_by_kind = 'service_account' AND d.created_by_id = '6f1e0c52-7072-4f76-8973-696f6e696e67'
                AND EXISTS (SELECT 1 FROM folders f
                    WHERE f.workspace_id = d.workspace_id AND f.id = d.folder_id AND f.admins_only
                      AND f.created_by_kind = 'service_account' AND f.created_by_id = '6f1e0c52-7072-4f76-8973-696f6e696e67')))
        UNION ALL
        SELECT m.workspace_id, 'messages whose mentions differ from their thread_mentions rows'
        FROM messages m
        JOIN (SELECT workspace_id, message_id, count(*) AS n FROM thread_mentions GROUP BY workspace_id, message_id) x ON x.workspace_id = m.workspace_id AND x.message_id = m.id
        WHERE COALESCE(jsonb_array_length(m.refs -> 'mentions'), 0) <> x.n
        UNION ALL
        SELECT n.workspace_id, 'runs whose session is not the state of the latest run_sessions row of their request'
        FROM runs n
        WHERE EXISTS (SELECT 1 FROM run_sessions s WHERE s.agent_request_id = n.id)
          AND n.session IS DISTINCT FROM (SELECT s.state FROM run_sessions s WHERE s.agent_request_id = n.id ORDER BY s.attempt DESC LIMIT 1)
        UNION ALL
        SELECT w.id, 'workspaces without exactly one Observer agent'
        FROM workspaces w
        WHERE (NULLIF(current_setting('slashobserve.workspace_id', true), '') IS NULL OR w.id = NULLIF(current_setting('slashobserve.workspace_id', true), '')::uuid)
          AND (SELECT count(*) FROM agents a WHERE a.workspace_id = w.id AND a.builtin AND a.owner_id IS NULL) <> 1
        UNION ALL
        SELECT u.workspace_id, 'grants and service accounts that requests, mentions, threads or chats use with no agent row'
        FROM (
            WITH used AS (
                SELECT workspace_id, 'grant' AS kind, assigned_id AS id FROM agent_requests WHERE assigned_kind = 'grant'
                UNION SELECT workspace_id, 'grant', agent_grant_id FROM thread_mentions WHERE agent_grant_id IS NOT NULL
                UNION SELECT workspace_id, 'grant', agent_id FROM threads WHERE agent_kind = 'grant'
                UNION SELECT workspace_id, 'service_account', assigned_id FROM agent_requests WHERE assigned_kind = 'service_account'
                UNION SELECT workspace_id, 'service_account', agent_service_account_id FROM thread_mentions WHERE agent_service_account_id IS NOT NULL
                UNION SELECT workspace_id, 'service_account', agent_id FROM threads WHERE agent_kind = 'service_account'
                UNION SELECT workspace_id, 'service_account', owner_id FROM chats WHERE owner_kind = 'service_account'
                UNION SELECT workspace_id, 'service_account', id FROM service_accounts WHERE takes_runs
            )
            SELECT g.workspace_id FROM oauth_grants g
            JOIN used x ON x.kind = 'grant' AND x.workspace_id = g.workspace_id AND x.id = g.id
            WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = g.workspace_id AND a.grant_id = g.id)
            UNION ALL
            SELECT s.workspace_id FROM service_accounts s
            JOIN used x ON x.kind = 'service_account' AND x.workspace_id = s.workspace_id AND x.id = s.id
            WHERE NOT EXISTS (SELECT 1 FROM agents a WHERE a.workspace_id = s.workspace_id AND a.service_account_id = s.id)
        ) u
        UNION ALL
        SELECT t.workspace_id, 'run_tokens whose run_id is not their agent_request_id'
        FROM run_tokens t
        WHERE t.run_id IS DISTINCT FROM t.agent_request_id AND EXISTS (SELECT 1 FROM runs n WHERE n.id = t.agent_request_id)
    )
    SELECT format('%s differ in workspace %s: %s in the new table, %s in the old one',
                  rule, workspace_id, COALESCE(sum(n) FILTER (WHERE side = 'new'), 0), COALESCE(sum(n) FILTER (WHERE side = 'old'), 0))
    FROM tally
    GROUP BY rule, workspace_id
    HAVING COALESCE(sum(n) FILTER (WHERE side = 'new'), 0) <> COALESCE(sum(n) FILTER (WHERE side = 'old'), 0)
    UNION ALL
    SELECT format('workspace %s holds %s access requests of a dashboard or observation without their target_kind and target_id', workspace_id, count(*))
    FROM access_requests
    WHERE (dashboard_id IS NOT NULL OR observation_id IS NOT NULL)
      AND (target_kind IS NULL OR target_id IS DISTINCT FROM COALESCE(dashboard_id, observation_id))
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s access requests with no decision that are no longer open', workspace_id, count(*))
    FROM access_requests r
    WHERE (dashboard_id IS NOT NULL OR observation_id IS NOT NULL) AND decision IS NULL
      AND NOT (r.granted_at IS NULL
           AND r.created_at >= COALESCE((SELECT tstamp FROM slashobserve_migrations WHERE version_id = 65 AND is_applied ORDER BY id DESC LIMIT 1), now()) - interval '30 days'
           AND NOT EXISTS (SELECT 1 FROM inbox_item_states s WHERE s.seq = r.activity_seq AND s.done AND s.user_id = ANY(r.granters)))
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s dashboard_views rows without day, views or last_viewed_at', workspace_id, count(*))
    FROM dashboard_views
    WHERE day IS NULL OR views IS NULL OR last_viewed_at IS NULL
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s mcp_source_tools or grafana_syncs that point at a datasource other than their source or connection', workspace_id, count(*))
    FROM (
        SELECT workspace_id FROM mcp_source_tools WHERE datasource_id IS NOT NULL AND datasource_id <> source_id
        UNION ALL
        SELECT workspace_id FROM grafana_syncs WHERE datasource_id IS NOT NULL AND datasource_id <> connection_id
    ) pointing_elsewhere
    GROUP BY workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s grafana_syncs whose items differ in number from their grafana_sync_items rows', s.workspace_id, count(*))
    FROM grafana_syncs s
    LEFT JOIN (SELECT workspace_id, sync_id, count(*) AS n FROM grafana_sync_items GROUP BY workspace_id, sync_id) i
        ON i.workspace_id = s.workspace_id AND i.sync_id = s.id
    WHERE jsonb_array_length(s.items) <> COALESCE(i.n, 0)
    GROUP BY s.workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s model_provider_lists rows that their provider does not show a copy of', l.workspace_id, count(*))
    FROM model_provider_lists l
    JOIN model_providers p ON p.workspace_id = l.workspace_id AND p.uid = l.provider
    WHERE (l.fetched_at IS NOT NULL OR l.failure IS NOT NULL OR l.models <> '[]'::jsonb OR cardinality(l.hidden) > 0)
      AND p.listed_at IS NULL AND p.list_failure IS NULL AND p.listed_models = '[]'::jsonb AND cardinality(p.hidden_models) = 0
    GROUP BY l.workspace_id
    UNION ALL
    SELECT format('workspace %s holds %s %s', workspace_id, count(*), what)
    FROM broken
    GROUP BY workspace_id, what
    UNION ALL
    SELECT 'the audit export job state is behind audit_export_cursor'
    FROM audit_export_cursor c
    WHERE NOT EXISTS (
        SELECT 1 FROM jobs j
        WHERE j.name = 'audit_export' AND j.state ? 'xid' AND j.state ? 'seq'
          AND ((j.state ->> 'xid')::xid8, (j.state ->> 'seq')::bigint) >= (c.xid, c.seq)
    )
$$;
-- +goose StatementEnd

DROP TRIGGER runs_unsaved_findings ON runs;
DROP TRIGGER runs_keep_copies ON runs;
CREATE TRIGGER agent_requests_unsaved_findings BEFORE DELETE ON agent_requests FOR EACH ROW EXECUTE FUNCTION delete_unsaved_findings();
CREATE TRIGGER agent_requests_keep_copies BEFORE DELETE ON agent_requests FOR EACH ROW EXECUTE FUNCTION keep_copies_of_deleted_run();

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION inbox_reason(a activity, reader uuid, editable uuid[], repair_prefix text) RETURNS text
    LANGUAGE sql STABLE
    AS $$
  SELECT CASE
    WHEN a.type = 'proposal.opened' AND a.folder_id = ANY(editable) AND EXISTS (
      SELECT 1 FROM proposals p
      WHERE p.id = a.target_id AND p.state = 'open' AND CASE WHEN p.awaits = 'requester'
        THEN p.author_kind = 'user' AND p.author_id = reader
        ELSE NOT (p.author_kind = 'user' AND p.author_id = reader) END
    ) THEN 'proposal'
    WHEN a.type = 'observation.block_added' AND a.data->>'state' = 'requested'
      AND NOT (a.actor_kind = 'user' AND a.actor_id = reader) AND EXISTS (
      SELECT 1 FROM observations o
      JOIN observation_blocks b ON b.observation_id = o.id
      WHERE o.id = a.target_id AND b.id = (a.data->>'block_id')::uuid AND b.state = 'requested'
        AND o.created_by_kind = 'user' AND o.created_by_id = reader AND o.folder_id = ANY(editable)
    ) THEN 'requested_block'
    WHEN a.type = 'thread.mentioned' AND NOT (a.actor_kind = 'user' AND a.actor_id = reader)
      AND a.data->'mentioned'->>'kind' = 'user' AND a.data->'mentioned'->>'id' = reader::text
    THEN 'mention'
    WHEN a.type = 'thread.replied' AND (
      (NOT (a.actor_kind = 'user' AND a.actor_id = reader) AND EXISTS (
        SELECT 1 FROM thread_messages reply
        JOIN thread_messages earlier ON earlier.thread_id = reply.thread_id AND earlier.created_at < reply.created_at
        WHERE reply.id = (a.data->>'message_id')::uuid AND reply.thread_id = a.target_id
          AND earlier.author_kind = 'user' AND earlier.author_id = reader
      ))
      OR (a.run_id IS NOT NULL AND EXISTS (
        SELECT 1 FROM agent_requests r
        WHERE r.id = a.run_id AND r.requested_by_kind = 'user' AND r.requested_by_id = reader
      ))
    ) THEN 'reply'
    WHEN a.type = 'run.failed' AND EXISTS (
      SELECT 1 FROM agent_requests r
      WHERE r.id = a.target_id AND r.requested_by_kind = 'user' AND r.requested_by_id = reader AND r.state = 'failed'
        AND NOT EXISTS (SELECT 1 FROM agent_requests c WHERE c.continues_id = r.id)
    ) THEN 'run_failed'
    WHEN a.type = 'run.succeeded' AND EXISTS (
      SELECT 1 FROM agent_requests r
      WHERE r.id = a.target_id AND r.requested_by_kind = 'user' AND r.requested_by_id = reader
        AND r.intent = 'apply' AND r.base_version IS NOT NULL AND starts_with(r.prompt, repair_prefix) AND r.result_version IS NOT NULL
    ) THEN 'repaired'
    WHEN a.type IN ('proposal.merged', 'proposal.discarded')
      AND NOT (a.actor_kind = 'user' AND a.actor_id = reader) AND EXISTS (
      SELECT 1 FROM proposals p
      WHERE p.id = a.target_id AND p.author_kind = 'user' AND p.author_id = reader
    ) THEN 'proposal_closed'
    WHEN a.type = 'access_request.opened' AND EXISTS (
      SELECT 1 FROM access_requests r
      WHERE r.id = a.target_id AND reader = ANY(r.granters) AND (access_request_open(r) OR (r.granted_at IS NULL AND EXISTS (
        SELECT 1 FROM person_state s WHERE s.kind = 'inbox_item' AND s.seq = a.seq AND s.user_id = reader AND s.done
      )))
    ) THEN 'access_request'
    WHEN a.type = 'datasource_access.requested' AND EXISTS (
      SELECT 1 FROM workspace_members m JOIN users u ON u.id = m.user_id WHERE m.user_id = reader AND m.workspace_id = a.workspace_id AND m.role = 'admin' AND u.deactivated_at IS NULL
    ) AND EXISTS (
      SELECT 1 FROM datasource_access_requests r
      WHERE r.id = a.target_id AND (datasource_access_request_open(r) OR EXISTS (
        SELECT 1 FROM person_state s WHERE s.kind = 'inbox_item' AND s.seq = a.seq AND s.user_id = reader AND s.done
      ))
    ) THEN 'datasource_access'
    WHEN a.type IN ('saved_agent.woke', 'saved_agent.wake_refused') AND a.data->'notify' @> to_jsonb(reader::text)
    THEN 'saved_agent_wake'
  END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION run_answer_kept_with_admins(run uuid, holders uuid[]) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT r.read_restricted
    OR EXISTS (SELECT 1 FROM dashboards d JOIN folders f ON f.id = d.folder_id WHERE d.id = r.dashboard_id AND NOT d.id = ANY(array_remove(holders, NULL)) AND f.admins_only)
    OR EXISTS (SELECT 1 FROM observations o JOIN folders f ON f.id = o.folder_id WHERE o.id IN (r.observation_id, r.subject_observation_id) AND (o.run_id IS DISTINCT FROM r.id OR r.investigation) AND NOT o.id = ANY(array_remove(holders, NULL)) AND f.admins_only)
  FROM agent_requests r WHERE r.id = run
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION dashboard_has_run_in_flight(dashboard uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM agent_requests r WHERE r.dashboard_id = dashboard AND r.state IN ('queued', 'running', 'canceling'))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION observation_has_run_in_flight(observation uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM agent_requests r WHERE (r.observation_id = observation OR r.subject_observation_id = observation) AND r.state IN ('queued', 'running', 'canceling'))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION dashboard_holds_restricted_run(dashboard uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM agent_requests r WHERE r.dashboard_id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION observation_holds_restricted_run(observation uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM agent_requests r WHERE (r.observation_id = observation OR r.subject_observation_id = observation) AND run_answer_kept_with_admins(r.id, ARRAY[observation]))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION dashboard_holds_restricted_answer(dashboard uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM dashboard_versions v JOIN agent_requests r ON r.id = v.agent_request_id WHERE v.dashboard_id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
    OR EXISTS (SELECT 1 FROM dashboards d WHERE d.id = dashboard AND d.copied_restricted_answer)
    OR EXISTS (SELECT 1 FROM annotations n WHERE n.dashboard_id = dashboard AND n.copied_restricted_answer)
    OR EXISTS (SELECT 1 FROM dashboards d JOIN agent_requests r ON r.id = d.created_run_id WHERE d.id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
    OR EXISTS (SELECT 1 FROM findings f JOIN agent_requests r ON r.id = f.agent_request_id WHERE f.dashboard_id = dashboard AND f.annotation_id IS NOT NULL AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
    OR EXISTS (SELECT 1 FROM proposals p JOIN agent_requests r ON r.id = p.run_id WHERE p.dashboard_id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
    OR EXISTS (SELECT 1 FROM threads t JOIN thread_messages m ON m.thread_id = t.id JOIN agent_requests r ON r.id = m.run_id WHERE t.dashboard_id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
    OR EXISTS (SELECT 1 FROM annotations n JOIN threads t ON t.annotation_id = n.id JOIN thread_messages m ON m.thread_id = t.id JOIN agent_requests r ON r.id = m.run_id WHERE n.dashboard_id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
    OR EXISTS (SELECT 1 FROM proposals p JOIN threads t ON t.proposal_id = p.id JOIN thread_messages m ON m.thread_id = t.id JOIN agent_requests r ON r.id = m.run_id WHERE p.dashboard_id = dashboard AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION observation_holds_restricted_answer(observation uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM observations o WHERE o.id = observation AND o.copied_restricted_answer)
    OR EXISTS (SELECT 1 FROM observation_blocks b JOIN agent_requests r ON r.id = b.run_id WHERE b.observation_id = observation AND run_answer_kept_with_admins(r.id, ARRAY[observation]))
    OR EXISTS (SELECT 1 FROM findings f JOIN agent_requests r ON r.id = f.agent_request_id WHERE f.observation_id = observation AND run_answer_kept_with_admins(r.id, ARRAY[observation]))
    OR EXISTS (SELECT 1 FROM threads t JOIN thread_messages m ON m.thread_id = t.id JOIN agent_requests r ON r.id = m.run_id WHERE t.observation_id = observation AND run_answer_kept_with_admins(r.id, ARRAY[observation]))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION keep_copies_of_run(run uuid) RETURNS void
    LANGUAGE sql
    AS $$
  UPDATE dashboards x SET copied_restricted_answer = true
  WHERE NOT x.copied_restricted_answer
    AND (x.created_run_id = run
      OR x.id IN (SELECT v.dashboard_id FROM dashboard_versions v WHERE v.agent_request_id = run)
      OR x.id IN (SELECT f.dashboard_id FROM findings f WHERE f.agent_request_id = run AND f.annotation_id IS NOT NULL)
      OR x.id IN (SELECT p.dashboard_id FROM proposals p WHERE p.run_id = run)
      OR x.id IN (SELECT t.dashboard_id FROM threads t JOIN thread_messages m ON m.thread_id = t.id WHERE m.run_id = run)
      OR x.id IN (SELECT n.dashboard_id FROM annotations n JOIN threads t ON t.annotation_id = n.id JOIN thread_messages m ON m.thread_id = t.id WHERE m.run_id = run)
      OR x.id IN (SELECT p.dashboard_id FROM proposals p JOIN threads t ON t.proposal_id = p.id JOIN thread_messages m ON m.thread_id = t.id WHERE m.run_id = run))
    AND run_answer_kept_with_admins(run, ARRAY[x.id]);
  UPDATE observations x SET copied_restricted_answer = true
  WHERE NOT x.copied_restricted_answer
    AND (x.id IN (SELECT b.observation_id FROM observation_blocks b WHERE b.run_id = run)
      OR x.id IN (SELECT f.observation_id FROM findings f WHERE f.agent_request_id = run)
      OR x.id IN (SELECT t.observation_id FROM threads t JOIN thread_messages m ON m.thread_id = t.id WHERE m.run_id = run))
    AND run_answer_kept_with_admins(run, ARRAY[x.id]);
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_dashboard_findings() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  DELETE FROM findings WHERE dashboard_id = OLD.id AND observation_id IS NULL;
  DELETE FROM findings f USING agent_requests r
  WHERE r.dashboard_id = OLD.id AND f.agent_request_id = r.id AND f.observation_id IS NULL;
  RETURN OLD;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION mark_runs_kept_by_deleted_subject() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  UPDATE agent_requests r SET read_restricted = true
  WHERE OLD.id IN (r.dashboard_id, r.observation_id, r.subject_observation_id) AND NOT r.read_restricted
    AND run_answer_kept_with_admins(r.id, array_remove(ARRAY[r.dashboard_id, r.observation_id, r.subject_observation_id], OLD.id));
  RETURN OLD;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION inbox_superseded(a activity, reader uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT a.type = 'thread.replied' AND (
    EXISTS (
      SELECT 1 FROM activity m
      WHERE m.xid = a.xid AND m.type = 'thread.mentioned' AND m.target_id = a.target_id
        AND m.data->>'message_id' = a.data->>'message_id'
        AND m.data->'mentioned'->>'kind' = 'user' AND m.data->'mentioned'->>'id' = reader::text
    )
    OR EXISTS (
      SELECT 1 FROM thread_messages m
      JOIN agent_requests r ON r.id = m.run_id
      WHERE m.id = (a.data->>'message_id')::uuid AND m.run_failed
        AND r.state = 'failed' AND r.requested_by_kind = 'user' AND r.requested_by_id = reader
        AND NOT EXISTS (SELECT 1 FROM agent_requests c WHERE c.continues_id = r.id)
    )
  )
$$;
-- +goose StatementEnd

DROP VIEW run_rows;
DROP VIEW chat_rows;
DROP FUNCTION run_saved(uuid);
ALTER TABLE findings ALTER COLUMN answer_id DROP NOT NULL;

ALTER INDEX runs_running_dashboard_key RENAME TO runs_running_change_key;
CREATE UNIQUE INDEX runs_running_dashboard_key ON runs USING btree (workspace_id, dashboard_id)
    WHERE state = ANY (ARRAY['running'::text, 'canceling'::text]) AND kind = ANY (ARRAY['revise'::text, 'build'::text]);

DELETE FROM run_tokens WHERE agent_request_id IS NULL;
ALTER TABLE run_tokens ALTER COLUMN agent_request_id SET NOT NULL,
    ADD CONSTRAINT run_tokens_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES agent_requests (workspace_id, id) ON DELETE CASCADE;

ALTER TABLE findings DROP CONSTRAINT findings_agent_request_id_fkey,
    ADD CONSTRAINT findings_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (agent_request_id) NOT VALID;
ALTER TABLE thread_messages DROP CONSTRAINT thread_messages_run_id_fkey,
    ADD CONSTRAINT thread_messages_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (run_id) NOT VALID;
ALTER TABLE proposals DROP CONSTRAINT proposals_run_id_fkey,
    ADD CONSTRAINT proposals_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (run_id) NOT VALID;
ALTER TABLE observations DROP CONSTRAINT observations_run_id_fkey,
    ADD CONSTRAINT observations_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (run_id) NOT VALID;
ALTER TABLE observation_blocks DROP CONSTRAINT observation_blocks_run_id_fkey,
    ADD CONSTRAINT observation_blocks_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (run_id) NOT VALID;
ALTER TABLE observation_rcas DROP CONSTRAINT observation_rcas_run_id_fkey,
    ADD CONSTRAINT observation_rcas_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (run_id) NOT VALID;
ALTER TABLE snapshots DROP CONSTRAINT snapshots_run_id_fkey,
    ADD CONSTRAINT snapshots_run_id_fkey FOREIGN KEY (workspace_id, run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (run_id) NOT VALID;
ALTER TABLE dashboards DROP CONSTRAINT dashboards_created_run_id_fkey,
    ADD CONSTRAINT dashboards_created_run_id_fkey FOREIGN KEY (workspace_id, created_run_id) REFERENCES agent_requests (workspace_id, id) ON DELETE SET NULL (created_run_id) NOT VALID;
ALTER TABLE run_sessions DROP CONSTRAINT run_sessions_agent_request_id_fkey,
    ADD CONSTRAINT run_sessions_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES agent_requests (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE agent_request_builds DROP CONSTRAINT agent_request_builds_agent_request_id_fkey,
    ADD CONSTRAINT agent_request_builds_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES agent_requests (workspace_id, id) ON DELETE CASCADE NOT VALID;
ALTER TABLE evidence_pins DROP CONSTRAINT evidence_pins_agent_request_id_fkey,
    ADD CONSTRAINT evidence_pins_agent_request_id_fkey FOREIGN KEY (workspace_id, agent_request_id) REFERENCES agent_requests (workspace_id, id) ON DELETE CASCADE NOT VALID;
