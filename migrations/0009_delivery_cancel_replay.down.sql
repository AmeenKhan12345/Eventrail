DROP INDEX events_tenant_id_created_at_id_idx;

CREATE INDEX events_tenant_id_created_at_idx
    ON events (tenant_id, created_at DESC);

DROP INDEX deliveries_endpoint_id_created_at_id_idx;
DROP INDEX deliveries_tenant_id_status_created_at_id_idx;
DROP INDEX deliveries_tenant_id_created_at_id_idx;

ALTER TABLE deliveries
    DROP COLUMN attempts_base;

ALTER TABLE deliveries
    DROP CONSTRAINT deliveries_status_check;

ALTER TABLE deliveries
    ADD CONSTRAINT deliveries_status_check
    CHECK (status IN ('pending', 'succeeded', 'failed'));
