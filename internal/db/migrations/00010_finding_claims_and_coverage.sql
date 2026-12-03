-- +goose Up
ALTER TABLE findings ADD COLUMN claims jsonb;
ALTER TABLE findings ADD CONSTRAINT findings_claims_check CHECK (claims IS NULL OR (jsonb_typeof(claims) = 'array' AND jsonb_array_length(claims) <= 8));

-- +goose Down
ALTER TABLE findings DROP COLUMN claims;
