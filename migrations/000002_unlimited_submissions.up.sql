-- ADR 009: anonymous sessions and unlimited distinct submissions per UTC week.
-- Run atomically after 000001. This migration intentionally does not rewrite or
-- retain the removed participant/week identity data.
DROP TABLE self.weekly_rate_limits;

ALTER TABLE self.sessions
    DROP CONSTRAINT sessions_weekly_pseudonym_length,
    DROP CONSTRAINT sessions_week_monday,
    DROP COLUMN weekly_pseudonym,
    DROP COLUMN week_start;

-- Reassert the runtime API role boundary after the table is removed. The API
-- retains submission/session access only; no participant/week quota remains.
REVOKE ALL ON self.submissions, self.sessions FROM agora_api;
GRANT SELECT, INSERT ON self.submissions TO agora_api;
GRANT SELECT, INSERT, DELETE ON self.sessions TO agora_api;
