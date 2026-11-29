-- Tenant attempt windows and endpoint joins.
CREATE INDEX delivery_attempts_tenant_id_created_at_idx
    ON delivery_attempts (tenant_id, created_at DESC);

-- Operator attempts_last_5m (no tenant filter).
CREATE INDEX delivery_attempts_created_at_idx
    ON delivery_attempts (created_at DESC);

-- Operator in-flight leases.
CREATE INDEX deliveries_lease_until_idx
    ON deliveries (lease_until)
    WHERE lease_until IS NOT NULL;

-- Operator failed_last_24h and status counts by completion time.
CREATE INDEX deliveries_status_completed_at_idx
    ON deliveries (status, completed_at DESC)
    WHERE completed_at IS NOT NULL;

-- Operator top due backlog per tenant.
CREATE INDEX deliveries_status_tenant_id_next_attempt_at_idx
    ON deliveries (status, tenant_id, next_attempt_at)
    WHERE status = 'pending';
