-- +goose Up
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
    OR EXISTS (SELECT 1 FROM messages m JOIN conversations c ON c.id = m.conversation_id JOIN runs r ON r.id = m.run_id
               WHERE c.visibility = 'shared' AND (c.dashboard_id = dashboard OR c.proposal_id IN (SELECT p.id FROM proposals p WHERE p.dashboard_id = dashboard))
                 AND run_answer_kept_with_admins(r.id, ARRAY[dashboard]))
$$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION observation_holds_restricted_answer(observation uuid) RETURNS boolean
    LANGUAGE sql STABLE
    AS $$
  SELECT EXISTS (SELECT 1 FROM observations o WHERE o.id = observation AND o.copied_restricted_answer)
    OR EXISTS (SELECT 1 FROM observation_blocks b JOIN runs r ON r.id = b.run_id WHERE b.observation_id = observation AND run_answer_kept_with_admins(r.id, ARRAY[observation]))
    OR EXISTS (SELECT 1 FROM run_answers f JOIN runs r ON r.id = f.run_id WHERE f.observation_id = observation AND f.agent_request_id IS NOT NULL AND run_answer_kept_with_admins(r.id, ARRAY[observation]))
    OR EXISTS (SELECT 1 FROM messages m JOIN conversations c ON c.id = m.conversation_id JOIN runs r ON r.id = m.run_id
               WHERE c.visibility = 'shared' AND c.observation_id = observation AND run_answer_kept_with_admins(r.id, ARRAY[observation]))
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
      OR x.id IN (SELECT c.dashboard_id FROM messages m JOIN conversations c ON c.id = m.conversation_id WHERE m.run_id = run AND c.visibility = 'shared')
      OR x.id IN (SELECT p.dashboard_id FROM messages m JOIN conversations c ON c.id = m.conversation_id JOIN proposals p ON p.id = c.proposal_id WHERE m.run_id = run AND c.visibility = 'shared'))
    AND run_answer_kept_with_admins(run, ARRAY[x.id]);
  UPDATE observations x SET copied_restricted_answer = true
  WHERE NOT x.copied_restricted_answer
    AND (x.id IN (SELECT b.observation_id FROM observation_blocks b WHERE b.run_id = run)
      OR x.id IN (SELECT f.observation_id FROM run_answers f WHERE f.run_id = run AND f.agent_request_id IS NOT NULL)
      OR x.id IN (SELECT c.observation_id FROM messages m JOIN conversations c ON c.id = m.conversation_id WHERE m.run_id = run AND c.visibility = 'shared'))
    AND run_answer_kept_with_admins(run, ARRAY[x.id]);
$$;
-- +goose StatementEnd

-- +goose Down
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
