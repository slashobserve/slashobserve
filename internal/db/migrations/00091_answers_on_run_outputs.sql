-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
  INSERT INTO runs (id, workspace_id, kind, intent, title, agent_id, requested_by_kind, requested_by_id, requested_by_name, origin, state,
      dashboard_id, input, created_at, started_at, finished_at)
  SELECT f.id, f.workspace_id, 'ask', 'ask', left(f.title, 120),
      (SELECT a.id FROM agents a WHERE a.workspace_id = f.workspace_id AND a.builtin AND a.owner_id IS NULL),
      f.created_by_kind, f.created_by_id, f.created_by_name, 'system', 'succeeded', f.dashboard_id,
      jsonb_strip_nulls(jsonb_build_object(
          'anchor', CASE WHEN f.annotation_id IS NOT NULL THEN jsonb_build_object('annotation_id', f.annotation_id) END,
          'ask_dashboard_id', f.ask_dashboard_id,
          'subject_observation_id', f.observation_id,
          'origin', f.origin,
          'origin_client', f.origin_client)),
      f.created_at, f.created_at, f.created_at
  FROM findings f
  WHERE f.agent_request_id IS NULL
  ON CONFLICT (id) DO NOTHING;

  DELETE FROM run_outputs o
  WHERE o.kind = 'answer'
    AND NOT EXISTS (SELECT 1 FROM findings f WHERE f.workspace_id = o.workspace_id AND f.id::text = o.body ->> 'finding_id'
        AND COALESCE(f.agent_request_id, f.id) = o.run_id);

  CREATE TEMP TABLE answer_bodies ON COMMIT DROP AS
  SELECT f.workspace_id, COALESCE(f.agent_request_id, f.id) AS run_id, f.observation_id, f.created_at,
      (SELECT jsonb_object_agg(key, value) FROM jsonb_each(to_jsonb(f) - ARRAY['id', 'agent_request_id', 'workspace_id', 'observation_id', 'created_at'])
       WHERE value <> 'null'::jsonb) || jsonb_build_object('finding_id', f.id) AS body
  FROM findings f;

  UPDATE run_outputs o
  SET body = b.body, ref_kind = CASE WHEN b.observation_id IS NOT NULL THEN 'observation' END, ref_id = b.observation_id, ref_version = NULL,
      created_at = b.created_at
  FROM answer_bodies b
  WHERE o.workspace_id = b.workspace_id AND o.run_id = b.run_id AND o.kind = 'answer';

  INSERT INTO run_outputs (workspace_id, run_id, seq, kind, ref_kind, ref_id, body, created_at, updated_at)
  SELECT b.workspace_id, b.run_id, COALESCE((SELECT max(x.seq) FROM run_outputs x WHERE x.run_id = b.run_id), 0) + 1,
      'answer', CASE WHEN b.observation_id IS NOT NULL THEN 'observation' END, b.observation_id, b.body, b.created_at, b.created_at
  FROM answer_bodies b
  WHERE EXISTS (SELECT 1 FROM runs n WHERE n.workspace_id = b.workspace_id AND n.id = b.run_id)
    AND NOT EXISTS (SELECT 1 FROM run_outputs x WHERE x.run_id = b.run_id AND x.kind = 'answer');

  UPDATE runs n SET last_output_seq = m.seq
  FROM (SELECT x.run_id, max(x.seq) AS seq FROM run_outputs x GROUP BY x.run_id) m
  WHERE n.id = m.run_id AND n.last_output_seq < m.seq;
END
$$;
-- +goose StatementEnd

CREATE VIEW run_answers WITH (security_invoker = true) AS
SELECT (o.body ->> 'finding_id')::uuid AS id,
    (CASE WHEN o.run_id <> (o.body ->> 'finding_id')::uuid THEN o.run_id END)::uuid AS agent_request_id,
    (o.body ->> 'dashboard_id')::uuid AS dashboard_id,
    COALESCE(o.body ->> 'title', '')::text AS title,
    COALESCE(o.body ->> 'markdown', '')::text AS markdown,
    COALESCE(o.body -> 'evidence', '[]'::jsonb)::jsonb AS evidence,
    (o.body ->> 'time_from')::timestamptz AS time_from,
    (o.body ->> 'time_to')::timestamptz AS time_to,
    COALESCE(o.body ->> 'created_by_kind', '')::text AS created_by_kind,
    (o.body ->> 'created_by_id')::uuid AS created_by_id,
    COALESCE(o.body ->> 'created_by_name', '')::text AS created_by_name,
    (SELECT n.id FROM annotations n WHERE n.id = (o.body ->> 'annotation_id')::uuid)::uuid AS annotation_id,
    o.created_at,
    (o.body ->> 'origin')::text AS origin,
    (o.body ->> 'origin_client')::text AS origin_client,
    o.ref_id AS observation_id,
    (SELECT d.id FROM dashboards d WHERE d.id = (o.body ->> 'ask_dashboard_id')::uuid)::uuid AS ask_dashboard_id,
    (o.body ->> 'suggested_change')::text AS suggested_change,
    COALESCE((o.body ->> 'observe_worthy')::boolean, false)::boolean AS observe_worthy,
    (o.body ->> 'as_of')::timestamptz AS as_of,
    (o.body ->> 'root_cause_component')::text AS root_cause_component,
    (o.body ->> 'root_cause_kind')::text AS root_cause_kind,
    (o.body ->> 'root_cause_summary')::text AS root_cause_summary,
    (o.body ->> 'onset')::timestamptz AS onset,
    (o.body ->> 'impact')::text AS impact,
    (o.body ->> 'confidence')::text AS confidence,
    (CASE WHEN o.body ? 'ruled_out' THEN ARRAY(SELECT e.x FROM jsonb_array_elements_text(o.body -> 'ruled_out') WITH ORDINALITY e(x, n) ORDER BY e.n) END)::text[] AS ruled_out,
    (CASE WHEN o.body ? 'next_steps' THEN ARRAY(SELECT e.x FROM jsonb_array_elements_text(o.body -> 'next_steps') WITH ORDINALITY e(x, n) ORDER BY e.n) END)::text[] AS next_steps,
    (o.body ->> 'no_incident')::boolean AS no_incident,
    (o.body -> 'unverified')::jsonb AS unverified,
    (o.body -> 'causes')::jsonb AS causes,
    (o.body ->> 'kept_at')::timestamptz AS kept_at,
    (o.body -> 'claims')::jsonb AS claims,
    (o.body -> 'evidence_windows')::jsonb AS evidence_windows,
    (o.body -> 'coverage')::jsonb AS coverage,
    (o.body -> 'hypotheses')::jsonb AS hypotheses,
    (o.body -> 'existing')::jsonb AS existing,
    o.workspace_id,
    (o.body ->> 'answer_id')::uuid AS answer_id,
    o.run_id
FROM run_outputs o
WHERE o.kind = 'answer';

CREATE OR REPLACE VIEW run_rows WITH (security_invoker = true) AS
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
    (SELECT x.id FROM run_answers x WHERE x.run_id = r.applies_run_id)::uuid AS applies_finding_id,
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
    (f.id IS NOT NULL)::boolean AS has_finding,
    r.thread_id
FROM runs r
LEFT JOIN conversations cv ON cv.id = r.conversation_id
LEFT JOIN messages t ON t.id = r.message_id
LEFT JOIN agents a ON a.id = r.agent_id
LEFT JOIN person_state pin ON r.requested_by_kind = 'user' AND pin.user_id = r.requested_by_id AND pin.kind = 'pin' AND pin.target_kind = 'run' AND pin.target_id = r.id
LEFT JOIN person_state archive ON r.requested_by_kind = 'user' AND archive.user_id = r.requested_by_id AND archive.kind = 'archive' AND archive.target_kind = 'run' AND archive.target_id = r.id
LEFT JOIN LATERAL (SELECT x.id FROM run_answers x WHERE x.run_id = r.id) f ON true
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
CREATE OR REPLACE FUNCTION run_saved(run uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM dashboard_versions v WHERE v.run_id = run)
    OR EXISTS (SELECT 1 FROM run_answers f WHERE f.run_id = run AND f.agent_request_id IS NOT NULL)
    OR EXISTS (SELECT 1 FROM proposals p WHERE p.run_id = run)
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
    OR EXISTS (SELECT 1 FROM run_answers f JOIN runs r ON r.id = f.run_id WHERE f.agent_request_id IS NOT NULL AND f.dashboard_id = dashboard AND f.annotation_id IS NOT NULL AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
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
    OR EXISTS (SELECT 1 FROM run_answers f JOIN runs r ON r.id = f.run_id WHERE f.observation_id = observation AND f.agent_request_id IS NOT NULL AND run_answer_kept_with_admins(r.id, ARRAY[observation]))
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
      OR x.id IN (SELECT f.dashboard_id FROM run_answers f WHERE f.run_id = run AND f.agent_request_id IS NOT NULL AND f.annotation_id IS NOT NULL)
      OR x.id IN (SELECT p.dashboard_id FROM proposals p WHERE p.run_id = run)
      OR x.id IN (SELECT t.dashboard_id FROM threads t JOIN thread_messages m ON m.thread_id = t.id WHERE m.run_id = run)
      OR x.id IN (SELECT n.dashboard_id FROM annotations n JOIN threads t ON t.annotation_id = n.id JOIN thread_messages m ON m.thread_id = t.id WHERE m.run_id = run)
      OR x.id IN (SELECT p.dashboard_id FROM proposals p JOIN threads t ON t.proposal_id = p.id JOIN thread_messages m ON m.thread_id = t.id WHERE m.run_id = run))
    AND run_answer_kept_with_admins(run, ARRAY[x.id]);
  UPDATE observations x SET copied_restricted_answer = true
  WHERE NOT x.copied_restricted_answer
    AND (x.id IN (SELECT b.observation_id FROM observation_blocks b WHERE b.run_id = run)
      OR x.id IN (SELECT f.observation_id FROM run_answers f WHERE f.run_id = run AND f.agent_request_id IS NOT NULL)
      OR x.id IN (SELECT t.observation_id FROM threads t JOIN thread_messages m ON m.thread_id = t.id WHERE m.run_id = run))
    AND run_answer_kept_with_admins(run, ARRAY[x.id]);
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_dashboard_findings() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  DELETE FROM run_outputs o WHERE o.kind = 'answer' AND (o.body ->> 'dashboard_id')::uuid = OLD.id;
  DELETE FROM run_outputs o USING runs r
  WHERE r.dashboard_id = OLD.id AND o.run_id = r.id AND o.kind = 'answer' AND o.ref_id IS NULL;
  DELETE FROM findings WHERE dashboard_id = OLD.id AND observation_id IS NULL;
  DELETE FROM findings f USING runs r
  WHERE r.dashboard_id = OLD.id AND f.agent_request_id = r.id AND f.observation_id IS NULL;
  RETURN OLD;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_unsaved_findings() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  DELETE FROM findings WHERE agent_request_id = OLD.id AND observation_id IS NULL;
  INSERT INTO runs (id, workspace_id, kind, intent, title, agent_id, requested_by_kind, requested_by_id, requested_by_name, origin, state,
      dashboard_id, input, created_at, started_at, finished_at, last_output_seq)
  SELECT (o.body ->> 'finding_id')::uuid, o.workspace_id, 'ask', 'ask', left(o.body ->> 'title', 120),
      (SELECT a.id FROM agents a WHERE a.workspace_id = o.workspace_id AND a.builtin AND a.owner_id IS NULL),
      o.body ->> 'created_by_kind', (o.body ->> 'created_by_id')::uuid, o.body ->> 'created_by_name', 'system', 'succeeded',
      (SELECT d.id FROM dashboards d WHERE d.id = (o.body ->> 'dashboard_id')::uuid),
      jsonb_strip_nulls(jsonb_build_object(
          'anchor', (SELECT jsonb_build_object('annotation_id', n.id) FROM annotations n WHERE n.id = (o.body ->> 'annotation_id')::uuid),
          'ask_dashboard_id', (SELECT d.id FROM dashboards d WHERE d.id = (o.body ->> 'ask_dashboard_id')::uuid),
          'subject_observation_id', o.ref_id,
          'origin', o.body -> 'origin',
          'origin_client', o.body -> 'origin_client')),
      o.created_at, o.created_at, o.created_at, 1
  FROM run_outputs o
  WHERE o.run_id = OLD.id AND o.kind = 'answer' AND o.ref_id IS NOT NULL AND o.run_id <> (o.body ->> 'finding_id')::uuid;
  UPDATE observation_blocks b SET run_id = (o.body ->> 'finding_id')::uuid, body = b.body || jsonb_build_object('run_id', o.body ->> 'finding_id')
  FROM run_outputs o
  WHERE o.run_id = OLD.id AND o.kind = 'answer' AND o.ref_id IS NOT NULL AND o.run_id <> (o.body ->> 'finding_id')::uuid
    AND b.observation_id = o.ref_id AND b.run_id = OLD.id AND b.kind = 'run';
  UPDATE run_outputs o SET run_id = (o.body ->> 'finding_id')::uuid, seq = 1
  WHERE o.run_id = OLD.id AND o.kind = 'answer' AND o.ref_id IS NOT NULL AND o.run_id <> (o.body ->> 'finding_id')::uuid;
  RETURN OLD;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_personal_folder_contents() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
  gone uuid[];
BEGIN
  DELETE FROM saved_searches s USING folders f WHERE s.folder_id = f.id AND f.owner_id = OLD.id;
  DELETE FROM findings x USING folders f WHERE x.folder_id = f.id AND f.owner_id = OLD.id;
  DELETE FROM run_outputs x USING folders f WHERE x.kind = 'answer' AND x.body ->> 'folder_id' = f.id::text AND f.owner_id = OLD.id;
  DELETE FROM observations o USING folders f WHERE o.folder_id = f.id AND f.owner_id = OLD.id;
  WITH removed AS (
    DELETE FROM dashboards d USING folders f WHERE d.folder_id = f.id AND f.owner_id = OLD.id RETURNING d.id
  ) SELECT coalesce(array_agg(id), '{}') INTO gone FROM removed;
  DELETE FROM person_state WHERE kind = 'star' AND target_kind = 'dashboard' AND target_id = ANY(gone);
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
  IF TG_TABLE_NAME = 'observations' THEN
    DELETE FROM run_outputs o WHERE o.kind = 'answer' AND o.ref_id = OLD.id;
  END IF;
  RETURN OLD;
END
$$;
-- +goose StatementEnd

-- +goose Down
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
CREATE OR REPLACE FUNCTION delete_personal_folder_contents() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
  gone uuid[];
BEGIN
  DELETE FROM saved_searches s USING folders f WHERE s.folder_id = f.id AND f.owner_id = OLD.id;
  DELETE FROM findings x USING folders f WHERE x.folder_id = f.id AND f.owner_id = OLD.id;
  DELETE FROM observations o USING folders f WHERE o.folder_id = f.id AND f.owner_id = OLD.id;
  WITH removed AS (
    DELETE FROM dashboards d USING folders f WHERE d.folder_id = f.id AND f.owner_id = OLD.id RETURNING d.id
  ) SELECT coalesce(array_agg(id), '{}') INTO gone FROM removed;
  DELETE FROM person_state WHERE kind = 'star' AND target_kind = 'dashboard' AND target_id = ANY(gone);
  RETURN OLD;
END
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION delete_unsaved_findings() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
  DELETE FROM findings WHERE agent_request_id = OLD.id AND observation_id IS NULL;
  RETURN OLD;
END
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
CREATE OR REPLACE FUNCTION run_saved(run uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM dashboard_versions v WHERE v.run_id = run)
    OR EXISTS (SELECT 1 FROM findings f WHERE f.agent_request_id = run)
    OR EXISTS (SELECT 1 FROM proposals p WHERE p.run_id = run)
$$;
-- +goose StatementEnd

CREATE OR REPLACE VIEW run_rows WITH (security_invoker = true) AS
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
    (f.id IS NOT NULL)::boolean AS has_finding,
    r.thread_id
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

DROP VIEW run_answers;
