-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION backfill_cut_text(s text, most integer) RETURNS text
    LANGUAGE plpgsql IMMUTABLE
    AS $$
DECLARE
    b bytea := convert_to(s, 'UTF8');
    stop integer;
BEGIN
    IF octet_length(b) <= most THEN
        RETURN s;
    END IF;
    stop := most - 3;
    WHILE stop > 0 AND (get_byte(b, stop) & 192) = 128 LOOP
        stop := stop - 1;
    END LOOP;
    RETURN convert_from(substring(b FROM 1 FOR stop), 'UTF8') || '…';
END
$$;
-- +goose StatementEnd

WITH latest AS (
    SELECT DISTINCT ON (r.thread_id) r.thread_id AS root, rr.id AS run_id, rr.state, rr.result_kind, rr.result_version, rr.dashboard_id
    FROM runs r
    JOIN run_rows rr ON rr.id = r.id
    WHERE r.conversation_id IS NOT NULL AND r.thread_id IS NOT NULL AND rr.state IN ('succeeded', 'failed', 'canceled')
    ORDER BY r.thread_id, r.finished_at DESC NULLS LAST, r.created_at DESC, r.id DESC
), facts AS (
    SELECT m.id, m.body, m.refs, m.resolved_at, l.run_id, l.state, l.result_kind, l.result_version, l.dashboard_id,
        a.id AS answer_id, a.title AS answer_title, a.root_cause_summary AS answer_cause,
        run_answer_kept_with_admins(l.run_id, '{}') AS hidden,
        (SELECT p.title FROM proposals p WHERE p.run_id = l.run_id ORDER BY p.created_at DESC, p.id LIMIT 1) AS proposal_title
    FROM latest l
    JOIN messages m ON m.id = l.root AND m.thread_id IS NULL AND m.digest IS NULL
    LEFT JOIN LATERAL (
        SELECT x.id, x.title, x.root_cause_summary FROM run_answers x WHERE x.run_id = l.run_id AND x.agent_request_id IS NOT NULL LIMIT 1
    ) a ON true
)
UPDATE messages SET digest =
    jsonb_build_object('v', 1, 'root', backfill_cut_text(f.body, 200),
        'run', jsonb_build_object('id', f.run_id::text, 'state', f.state, 'result_kind', f.result_kind))
    || CASE
        WHEN f.answer_id IS NOT NULL AND f.hidden THEN jsonb_build_object('answer', '{}'::jsonb)
        WHEN f.answer_id IS NOT NULL THEN jsonb_build_object('answer', jsonb_strip_nulls(jsonb_build_object(
            'title', NULLIF(backfill_cut_text(f.answer_title, 200), ''),
            'leading_cause', NULLIF(backfill_cut_text(COALESCE(f.answer_cause, ''), 200), ''))))
        WHEN f.result_kind = 'proposal' AND f.proposal_title IS NOT NULL THEN jsonb_build_object('proposal', jsonb_build_object('title', backfill_cut_text(f.proposal_title, 200)))
        ELSE '{}'::jsonb
    END
    || COALESCE((SELECT jsonb_build_object('refs', jsonb_agg(jsonb_build_object('kind', COALESCE(e.v ->> 'kind', ''), 'id', COALESCE(e.v ->> 'id', ''))
            || CASE WHEN COALESCE(e.v ->> 'parent_id', '') <> '' THEN jsonb_build_object('parent', e.v ->> 'parent_id') ELSE '{}'::jsonb END ORDER BY e.ord))
        FROM jsonb_array_elements(CASE WHEN jsonb_typeof(f.refs -> 'objects') = 'array' THEN f.refs -> 'objects' ELSE '[]'::jsonb END) WITH ORDINALITY e(v, ord)
        WHERE e.ord <= 20 HAVING count(*) > 0), '{}'::jsonb)
    || COALESCE((SELECT jsonb_build_object('links', jsonb_agg(v.link ORDER BY v.ord))
        FROM (VALUES
            (1, CASE WHEN f.answer_id IS NOT NULL AND NOT f.hidden THEN jsonb_build_object('kind', 'answer', 'id', f.answer_id::text) END),
            (2, CASE WHEN f.result_version IS NOT NULL AND f.dashboard_id IS NOT NULL THEN jsonb_build_object('kind', 'dashboard', 'id', f.dashboard_id::text) END)
        ) v(ord, link)
        WHERE v.link IS NOT NULL HAVING count(*) > 0), '{}'::jsonb)
    || CASE WHEN f.resolved_at IS NOT NULL THEN '{"resolved": true}'::jsonb ELSE '{}'::jsonb END
FROM facts f
WHERE messages.id = f.id;

DROP FUNCTION backfill_cut_text(text, integer);

-- +goose Down
SELECT 1;
