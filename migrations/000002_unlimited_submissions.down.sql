-- MANUAL, DESTRUCTIVE, AND LOSSY. Do not run for ordinary rollback.
-- ADR 009 removed participant/week identity before this down migration was
-- requested. Recreated columns and weekly rows are placeholders only; applying
-- this SQL cannot restore pseudonyms, historical allowances, or former joins.
ALTER TABLE self.sessions
    ADD COLUMN weekly_pseudonym bytea,
    ADD COLUMN week_start date,
    ADD CONSTRAINT sessions_weekly_pseudonym_length CHECK (weekly_pseudonym IS NULL OR octet_length(weekly_pseudonym) = 32),
    ADD CONSTRAINT sessions_week_monday CHECK (week_start IS NULL OR EXTRACT(ISODOW FROM week_start) = 1);

-- Existing anonymous sessions cannot satisfy the legacy NOT NULL semantics.
-- Keep the reconstructed legacy columns nullable; a dedicated operational
-- conversion is required before any obsolete ADR-003 service could be used.
CREATE TABLE self.weekly_rate_limits (
    weekly_pseudonym bytea NOT NULL,
    week_start date NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (weekly_pseudonym, week_start),
    CONSTRAINT weekly_rate_limits_pseudonym_length CHECK (octet_length(weekly_pseudonym) = 32),
    CONSTRAINT weekly_rate_limits_week_monday CHECK (EXTRACT(ISODOW FROM week_start) = 1)
);
CREATE INDEX weekly_rate_limits_created_at_idx ON self.weekly_rate_limits (created_at);

GRANT SELECT, INSERT, DELETE ON self.weekly_rate_limits TO agora_api;
