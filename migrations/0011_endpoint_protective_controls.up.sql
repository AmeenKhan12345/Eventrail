ALTER TABLE endpoints
    ADD COLUMN failing_since timestamptz,
    ADD COLUMN consecutive_failures int NOT NULL DEFAULT 0,
    ADD COLUMN disabled_reason text,
    ADD COLUMN disabled_at timestamptz;

ALTER TABLE endpoints
    ADD CONSTRAINT endpoints_disabled_reason_check
    CHECK (disabled_reason IS NULL OR disabled_reason IN ('manual', 'auto_disabled', 'endpoint_gone'));

ALTER TABLE endpoints
    ADD CONSTRAINT endpoints_consecutive_failures_check
    CHECK (consecutive_failures >= 0);
