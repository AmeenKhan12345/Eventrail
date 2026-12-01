ALTER TABLE endpoints
    DROP CONSTRAINT endpoints_consecutive_failures_check,
    DROP CONSTRAINT endpoints_disabled_reason_check;

ALTER TABLE endpoints
    DROP COLUMN disabled_at,
    DROP COLUMN disabled_reason,
    DROP COLUMN consecutive_failures,
    DROP COLUMN failing_since;
