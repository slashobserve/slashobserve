-- +goose Up
-- +goose StatementBegin
CREATE FUNCTION any_words_query(words text[], weights text) RETURNS tsquery
    LANGUAGE sql IMMUTABLE PARALLEL SAFE
    AS $$
WITH cleaned AS (
  SELECT DISTINCT lower(regexp_replace(w, '[^[:alnum:]]', '', 'g')) AS word FROM unnest(words) AS w
), spelled AS (
  SELECT string_agg(word || ':' || weights, ' | ') AS q FROM cleaned WHERE word <> ''
)
SELECT CASE WHEN q IS NULL THEN NULL ELSE to_tsquery('simple', q) || to_tsquery('english', q) END FROM spelled
$$;
-- +goose StatementEnd

-- +goose Down
DROP FUNCTION any_words_query(text[], text);
