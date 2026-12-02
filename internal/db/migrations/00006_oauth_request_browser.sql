-- +goose Up
DELETE FROM oauth_requests;

ALTER TABLE oauth_requests ADD COLUMN browser_hash bytea NOT NULL
    CONSTRAINT oauth_requests_browser_hash_check CHECK (length(browser_hash) = 32);

-- +goose Down
ALTER TABLE oauth_requests DROP COLUMN browser_hash;
