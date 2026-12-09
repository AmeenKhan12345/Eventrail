-- Speeds keyset list pages filtered by event_id (tenant-scoped, newest first).
CREATE INDEX deliveries_tenant_id_event_id_created_at_id_idx
    ON deliveries (tenant_id, event_id, created_at DESC, id DESC);
