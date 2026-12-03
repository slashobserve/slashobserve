-- +goose Up
ALTER TABLE findings ADD COLUMN claims jsonb;
ALTER TABLE findings ADD CONSTRAINT findings_claims_check CHECK (claims IS NULL OR (jsonb_typeof(claims) = 'array' AND jsonb_array_length(claims) <= 8));

ALTER TABLE findings ADD COLUMN evidence_windows jsonb;
ALTER TABLE findings ADD CONSTRAINT findings_evidence_windows_check CHECK (evidence_windows IS NULL OR jsonb_typeof(evidence_windows) = 'object');
ALTER TABLE findings DROP CONSTRAINT findings_evidence_check;
ALTER TABLE findings ADD CONSTRAINT findings_evidence_check CHECK (
CASE
    WHEN (jsonb_typeof(evidence) = 'array'::text) THEN (jsonb_array_length(evidence) <= 8)
    ELSE false
END);

ALTER TABLE findings ADD COLUMN coverage jsonb;
ALTER TABLE findings ADD CONSTRAINT findings_coverage_check CHECK (coverage IS NULL OR jsonb_typeof(coverage) = 'object');

ALTER TABLE findings ADD COLUMN hypotheses jsonb;
ALTER TABLE findings ADD CONSTRAINT findings_hypotheses_check CHECK (hypotheses IS NULL OR (jsonb_typeof(hypotheses) = 'array' AND jsonb_array_length(hypotheses) <= 6));

-- +goose Down
ALTER TABLE findings DROP COLUMN hypotheses;
ALTER TABLE findings DROP COLUMN coverage;
ALTER TABLE findings DROP CONSTRAINT findings_evidence_check;
ALTER TABLE findings ADD CONSTRAINT findings_evidence_check CHECK (
CASE
    WHEN (jsonb_typeof(evidence) = 'array'::text) THEN (jsonb_array_length(evidence) <= 4)
    ELSE false
END) NOT VALID;
ALTER TABLE findings DROP COLUMN evidence_windows;
ALTER TABLE findings DROP COLUMN claims;
