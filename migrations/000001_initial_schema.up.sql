BEGIN;

REVOKE CREATE ON SCHEMA public FROM PUBLIC;
REVOKE USAGE ON SCHEMA public FROM PUBLIC;

CREATE SCHEMA IF NOT EXISTS self;
CREATE SCHEMA IF NOT EXISTS town;

REVOKE CREATE ON SCHEMA self FROM PUBLIC;
REVOKE USAGE ON SCHEMA self FROM PUBLIC;
REVOKE CREATE ON SCHEMA town FROM PUBLIC;
REVOKE USAGE ON SCHEMA town FROM PUBLIC;

CREATE TABLE IF NOT EXISTS self.submissions (
    id uuid PRIMARY KEY,
    week_start date NOT NULL,
    region_code char(2) NOT NULL,
    region_catalog_version integer NOT NULL,
    scrubbed_text text NOT NULL,
    payload_hmac bytea NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    last_aggregated_at timestamptz NULL,
    processing_state text NOT NULL,
    retry_count integer NOT NULL DEFAULT 0,
    safe_error_code text NULL,
    CONSTRAINT submissions_week_monday CHECK (EXTRACT(ISODOW FROM week_start) = 1),
    CONSTRAINT submissions_region_upper CHECK (region_code ~ '^[A-Z]{2}$'),
    CONSTRAINT submissions_catalog_positive CHECK (region_catalog_version > 0),
    CONSTRAINT submissions_text_length CHECK (char_length(scrubbed_text) BETWEEN 1 AND 8000),
    CONSTRAINT submissions_payload_hmac_length CHECK (octet_length(payload_hmac) = 32),
    CONSTRAINT submissions_processing_state CHECK (processing_state IN ('accepted', 'aggregated', 'failed')),
    CONSTRAINT submissions_retry_count CHECK (retry_count >= 0),
    CONSTRAINT submissions_safe_error_code_length CHECK (safe_error_code IS NULL OR char_length(safe_error_code) <= 64)
);
CREATE INDEX IF NOT EXISTS submissions_region_week_created_idx ON self.submissions (region_code, week_start, created_at);
CREATE INDEX IF NOT EXISTS submissions_created_at_idx ON self.submissions (created_at);

CREATE TABLE IF NOT EXISTS self.sessions (
    token_hash bytea PRIMARY KEY,
    weekly_pseudonym bytea NOT NULL,
    week_start date NOT NULL,
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL,
    CONSTRAINT sessions_token_hash_length CHECK (octet_length(token_hash) = 32),
    CONSTRAINT sessions_weekly_pseudonym_length CHECK (octet_length(weekly_pseudonym) = 32),
    CONSTRAINT sessions_week_monday CHECK (EXTRACT(ISODOW FROM week_start) = 1),
    CONSTRAINT sessions_expiry_after_creation CHECK (expires_at > created_at)
);
CREATE INDEX IF NOT EXISTS sessions_expires_at_idx ON self.sessions (expires_at);

CREATE TABLE IF NOT EXISTS self.weekly_rate_limits (
    weekly_pseudonym bytea NOT NULL,
    week_start date NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (weekly_pseudonym, week_start),
    CONSTRAINT weekly_rate_limits_pseudonym_length CHECK (octet_length(weekly_pseudonym) = 32),
    CONSTRAINT weekly_rate_limits_week_monday CHECK (EXTRACT(ISODOW FROM week_start) = 1)
);
CREATE INDEX IF NOT EXISTS weekly_rate_limits_created_at_idx ON self.weekly_rate_limits (created_at);

CREATE TABLE IF NOT EXISTS self.aggregation_runs (
    id uuid PRIMARY KEY,
    region_code char(2),
    week_start date,
    state text,
    input_count integer,
    output_theme_count integer,
    safe_error_code text,
    started_at timestamptz,
    finished_at timestamptz,
    CONSTRAINT aggregation_runs_region_upper CHECK (region_code IS NULL OR region_code ~ '^[A-Z]{2}$'),
    CONSTRAINT aggregation_runs_week_monday CHECK (week_start IS NULL OR EXTRACT(ISODOW FROM week_start) = 1),
    CONSTRAINT aggregation_runs_state CHECK (state IS NULL OR state IN ('running', 'succeeded', 'failed')),
    CONSTRAINT aggregation_runs_input_count CHECK (input_count IS NULL OR input_count >= 0),
    CONSTRAINT aggregation_runs_output_theme_count CHECK (output_theme_count IS NULL OR output_theme_count >= 0),
    CONSTRAINT aggregation_runs_safe_error_code_length CHECK (safe_error_code IS NULL OR char_length(safe_error_code) <= 64)
);
CREATE INDEX IF NOT EXISTS aggregation_runs_region_week_started_idx ON self.aggregation_runs (region_code, week_start, started_at DESC);

CREATE TABLE IF NOT EXISTS town.weekly_snapshots (
    region_code char(2) NOT NULL,
    week_start date NOT NULL,
    state text NOT NULL,
    total_submissions integer NOT NULL,
    region_sentiment_label text,
    region_sentiment_score numeric,
    generated_at timestamptz,
    input_through timestamptz,
    schema_version integer,
    PRIMARY KEY (region_code, week_start),
    CONSTRAINT snapshots_region_upper CHECK (region_code ~ '^[A-Z]{2}$'),
    CONSTRAINT snapshots_week_monday CHECK (EXTRACT(ISODOW FROM week_start) = 1),
    CONSTRAINT snapshots_state CHECK (state IN ('partial', 'final', 'suppressed_partial', 'suppressed_final')),
    CONSTRAINT snapshots_total_submissions CHECK (total_submissions >= 0),
    CONSTRAINT snapshots_sentiment_label CHECK (region_sentiment_label IS NULL OR region_sentiment_label IN ('positive', 'negative', 'neutral', 'mixed')),
    CONSTRAINT snapshots_sentiment_score CHECK (region_sentiment_score IS NULL OR (region_sentiment_score BETWEEN -1 AND 1)),
    CONSTRAINT snapshots_schema_version CHECK (schema_version IS NULL OR schema_version > 0)
);
CREATE INDEX IF NOT EXISTS snapshots_week_region_idx ON town.weekly_snapshots (week_start, region_code);

CREATE TABLE IF NOT EXISTS town.weekly_themes (
    region_code char(2) NOT NULL,
    week_start date NOT NULL,
    theme_key text NOT NULL,
    label text NOT NULL,
    summary text NOT NULL,
    submission_count integer NOT NULL,
    sentiment_label text NOT NULL,
    sentiment_score numeric NOT NULL,
    volume_change_pct numeric,
    generated_at timestamptz,
    PRIMARY KEY (region_code, week_start, theme_key),
    CONSTRAINT themes_region_upper CHECK (region_code ~ '^[A-Z]{2}$'),
    CONSTRAINT themes_week_monday CHECK (EXTRACT(ISODOW FROM week_start) = 1),
    CONSTRAINT themes_key CHECK (char_length(theme_key) <= 64 AND theme_key ~ '^[a-z0-9-]+$'),
    CONSTRAINT themes_label_length CHECK (char_length(label) BETWEEN 1 AND 60),
    CONSTRAINT themes_summary_length CHECK (char_length(summary) BETWEEN 1 AND 280),
    CONSTRAINT themes_submission_count CHECK (submission_count >= 0),
    CONSTRAINT themes_sentiment_label CHECK (sentiment_label IN ('positive', 'negative', 'neutral', 'mixed')),
    CONSTRAINT themes_sentiment_score CHECK (sentiment_score BETWEEN -1 AND 1),
    CONSTRAINT themes_snapshot_fk FOREIGN KEY (region_code, week_start) REFERENCES town.weekly_snapshots(region_code, week_start)
);

DO $migration$
DECLARE
    api_password text := NULLIF(current_setting('agora.api_password', true), '');
    worker_password text := NULLIF(current_setting('agora.worker_password', true), '');
BEGIN
    IF api_password IS NOT NULL THEN
        EXECUTE format('ALTER ROLE agora_api WITH LOGIN PASSWORD %L', api_password);
    END IF;
    IF worker_password IS NOT NULL THEN
        EXECUTE format('ALTER ROLE agora_worker WITH LOGIN PASSWORD %L', worker_password);
    END IF;
END
$migration$;

REVOKE ALL ON SCHEMA self FROM PUBLIC;
REVOKE ALL ON SCHEMA town FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA self FROM PUBLIC;
REVOKE ALL ON ALL TABLES IN SCHEMA town FROM PUBLIC;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA self FROM PUBLIC;
REVOKE ALL ON ALL SEQUENCES IN SCHEMA town FROM PUBLIC;

GRANT USAGE ON SCHEMA self, town TO agora_api, agora_worker;

GRANT SELECT, INSERT ON self.submissions TO agora_api;
GRANT SELECT, INSERT, DELETE ON self.sessions TO agora_api;
GRANT SELECT, INSERT, DELETE ON self.weekly_rate_limits TO agora_api;
GRANT SELECT ON town.weekly_snapshots, town.weekly_themes TO agora_api;

GRANT SELECT (
    id, week_start, region_code, region_catalog_version, scrubbed_text, created_at, updated_at,
    last_aggregated_at, processing_state, retry_count, safe_error_code
) ON self.submissions TO agora_worker;
GRANT UPDATE (
    updated_at, last_aggregated_at, processing_state, retry_count, safe_error_code
) ON self.submissions TO agora_worker;
GRANT DELETE ON self.submissions TO agora_worker;
GRANT SELECT, INSERT, UPDATE ON self.aggregation_runs TO agora_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON town.weekly_snapshots TO agora_worker;
GRANT SELECT, INSERT, UPDATE, DELETE ON town.weekly_themes TO agora_worker;

COMMIT;
