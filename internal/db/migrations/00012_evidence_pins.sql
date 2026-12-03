-- +goose Up
CREATE TABLE evidence_pins (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    chat_id uuid NOT NULL,
    agent_request_id uuid NOT NULL,
    evidence_id text NOT NULL,
    dashboard_id uuid,
    dashboard_version integer,
    observation_id uuid,
    block_id uuid,
    pinned_by_id uuid NOT NULL,
    pinned_at timestamp with time zone DEFAULT clock_timestamp() NOT NULL,
    CONSTRAINT evidence_pins_pkey PRIMARY KEY (id),
    CONSTRAINT evidence_pins_evidence_id_check CHECK (((length(evidence_id) >= 1) AND (length(evidence_id) <= 200))),
    CONSTRAINT evidence_pins_target_check CHECK ((
        ((dashboard_id IS NOT NULL) AND (dashboard_version IS NOT NULL) AND (observation_id IS NULL) AND (block_id IS NULL))
        OR ((dashboard_id IS NULL) AND (dashboard_version IS NULL) AND (observation_id IS NOT NULL) AND (block_id IS NOT NULL))
    )),
    CONSTRAINT evidence_pins_chat_id_fkey FOREIGN KEY (chat_id) REFERENCES chats(id) ON DELETE CASCADE,
    CONSTRAINT evidence_pins_agent_request_id_fkey FOREIGN KEY (agent_request_id) REFERENCES agent_requests(id) ON DELETE CASCADE,
    CONSTRAINT evidence_pins_dashboard_version_fkey FOREIGN KEY (dashboard_id, dashboard_version) REFERENCES dashboard_versions(dashboard_id, version) ON DELETE CASCADE,
    CONSTRAINT evidence_pins_observation_id_fkey FOREIGN KEY (observation_id) REFERENCES observations(id) ON DELETE CASCADE,
    CONSTRAINT evidence_pins_block_id_fkey FOREIGN KEY (block_id) REFERENCES observation_blocks(id) ON DELETE CASCADE,
    CONSTRAINT evidence_pins_pinned_by_id_fkey FOREIGN KEY (pinned_by_id) REFERENCES users(id) ON DELETE CASCADE
);

CREATE INDEX evidence_pins_chat_idx ON evidence_pins USING btree (chat_id, pinned_at, id);
CREATE INDEX evidence_pins_agent_request_idx ON evidence_pins USING btree (agent_request_id);
CREATE INDEX evidence_pins_dashboard_idx ON evidence_pins USING btree (dashboard_id, dashboard_version) WHERE (dashboard_id IS NOT NULL);
CREATE INDEX evidence_pins_observation_idx ON evidence_pins USING btree (observation_id) WHERE (observation_id IS NOT NULL);
CREATE INDEX evidence_pins_block_idx ON evidence_pins USING btree (block_id) WHERE (block_id IS NOT NULL);
CREATE INDEX evidence_pins_pinned_by_idx ON evidence_pins USING btree (pinned_by_id);

-- +goose Down
DROP TABLE evidence_pins;
