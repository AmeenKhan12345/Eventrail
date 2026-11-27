ALTER TABLE deliveries
    DROP CONSTRAINT deliveries_status_check;

ALTER TABLE deliveries
    ADD CONSTRAINT deliveries_status_check
    CHECK (status IN ('pending', 'succeeded', 'failed', 'cancelled'));

ALTER TABLE deliveries
    ADD COLUMN attempts_base int NOT NULL DEFAULT 0;

CREATE INDEX deliveries_tenant_id_created_at_id_idx
    ON deliveries (tenant_id, created_at DESC, id DESC);

CREATE INDEX deliveries_tenant_id_status_created_at_id_idx
    ON deliveries (tenant_id, status, created_at DESC, id DESC);

CREATE INDEX deliveries_endpoint_id_created_at_id_idx
    ON deliveries (endpoint_id, created_at DESC, id DESC);

DROP INDEX events_tenant_id_created_at_idx;

CREATE INDEX events_tenant_id_created_at_id_idx
    ON events (tenant_id, created_at DESC, id DESC);
