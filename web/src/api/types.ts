/** GET /v1/me — matches account.meResponse */
export type MeUser = {
  id: string
  email: string
  role: string
  is_operator: boolean
}

export type MeTenant = {
  id: string
  name: string
  created_at: string
  updated_at: string
}

export type MeResponse = {
  auth: string
  is_operator: boolean
  tenant: MeTenant
  user: MeUser | null
}

/** POST /v1/auth/signup — matches account.signupRequest */
export type SignupRequest = {
  email: string
  password: string
  tenant_name: string
}

/** POST /v1/auth/login — matches account.loginRequest */
export type LoginRequest = {
  email: string
  password: string
}

export type ApiErrorBody = {
  error: {
    code: string
    message: string
  }
}

/** Matches stats.Window */
export type StatsWindow = '1h' | '24h' | '7d' | '30d'

/** Matches stats.Bucket */
export type StatsBucket = 'hour' | 'day'

/** GET /v1/stats/summary — matches stats.Summary */
export type StatsSummary = {
  window: StatsWindow
  events_received: number
  deliveries_by_status: Record<string, number>
  delivery_success_rate: number | null
  endpoints_active: number
  endpoints_disabled: number
  pending_backlog: number
}

/** One point in GET /v1/stats/deliveries — matches stats.DeliveryBucket */
export type DeliveryBucket = {
  bucket: string
  attempts: number
  successes: number
  p50_latency_ms: number
  p95_latency_ms: number
  failure_kinds: Record<string, number>
}

/** GET /v1/stats/deliveries — matches stats.DeliverySeries */
export type DeliverySeries = {
  window: StatsWindow
  bucket: StatsBucket
  buckets: DeliveryBucket[]
}

/** Matches endpoints.disabled_reason check constraint */
export type EndpointDisabledReason = 'manual' | 'auto_disabled' | 'endpoint_gone'

/** GET/PATCH /v1/endpoints — matches endpoint.endpointResponse */
export type Endpoint = {
  id: string
  tenant_id: string
  url: string
  description: string
  is_active: boolean
  disabled_reason: EndpointDisabledReason | null
  disabled_at: string | null
  failing_since: string | null
  consecutive_failures: number
  event_types: string[]
  created_at: string
  updated_at: string
}

/** GET /v1/endpoints — matches endpoint.listResponse */
export type EndpointListResponse = {
  data: Endpoint[]
}

/** POST /v1/endpoints — matches endpoint.createRequest */
export type CreateEndpointRequest = {
  url: string
  description: string
  event_types: string[]
}

/** PATCH /v1/endpoints/{id} — matches endpoint.updateRequest */
export type UpdateEndpointRequest = {
  url?: string
  description?: string
  is_active?: boolean
  event_types?: string[]
}

/** Create/rotate secret response — matches endpoint.secretResponse */
export type EndpointSecretResponse = Endpoint & {
  secret: string
  warning: string
}

/** POST /v1/endpoints/{id}/replay-failed — matches endpoint.replayFailedResponse */
export type ReplayFailedResponse = {
  replayed: number
  has_more: boolean
}

/** One row in GET /v1/stats/endpoints — matches stats.EndpointStat */
export type EndpointStat = {
  endpoint_id: string
  url: string
  is_active: boolean
  disabled_reason: EndpointDisabledReason | null
  failing_since: string | null
  consecutive_failures: number
  attempts: number
  successes: number
  success_rate: number | null
  last_success_at: string | null
  last_failure_at: string | null
  p95_latency_ms: number
}

/** GET /v1/stats/endpoints — matches stats.EndpointStats */
export type EndpointStatsResponse = {
  window: StatsWindow
  endpoints: EndpointStat[]
}

/** GET /v1/api-keys — matches apikey.keyResponse */
export type ApiKey = {
  id: string
  name: string
  key_prefix: string
  created_at: string
  revoked_at: string | null
}

/** GET /v1/api-keys — matches apikey.listResponse */
export type ApiKeyListResponse = {
  data: ApiKey[]
}

/** POST /v1/api-keys — matches apikey.createRequest */
export type CreateApiKeyRequest = {
  name: string
}

/** POST /v1/api-keys — matches apikey.createResponse */
export type CreateApiKeyResponse = ApiKey & {
  api_key: string
  warning: string
}

/** Delivery status values from deliveries.status check */
export type DeliveryStatus = 'pending' | 'succeeded' | 'failed' | 'cancelled'

/** GET /v1/deliveries item — matches delivery.deliveryResponse */
export type Delivery = {
  id: string
  event_id: string
  endpoint_id: string
  status: DeliveryStatus
  attempt_count: number
  attempts_base: number
  next_attempt_at: string
  created_at: string
  updated_at: string
  completed_at?: string | null
  event_type: string
  endpoint_url: string
  endpoint_is_active: boolean
  endpoint_deleted: boolean
}

/** GET /v1/deliveries/{id} attempt — matches delivery.attemptResponse */
export type DeliveryAttempt = {
  attempt_number: number
  status_code: number | null
  latency_ms: number
  failure_kind: string
  error_text: string
  response_excerpt: string
  created_at: string
}

/** GET /v1/deliveries/{id} — matches delivery.deliveryDetailResponse */
export type DeliveryDetail = Delivery & {
  attempts: DeliveryAttempt[]
}

/** GET /v1/deliveries — matches delivery.listResponse */
export type DeliveryListResponse = {
  data: Delivery[]
  next_cursor?: string
}

/** GET /v1/events item — matches event.eventResponse */
export type EventRecord = {
  id: string
  type: string
  created_at: string
  data: unknown
}

/** Delivery row on event detail — matches event.deliverySummaryResponse */
export type EventDeliverySummary = {
  id: string
  endpoint_id: string
  status: DeliveryStatus
  attempt_count: number
  next_attempt_at: string
  completed_at?: string | null
}

/** GET /v1/events/{id} — matches event.eventDetailResponse */
export type EventDetail = EventRecord & {
  deliveries: EventDeliverySummary[]
}

/** GET /v1/events — matches event.listResponse */
export type EventListResponse = {
  data: EventRecord[]
  next_cursor?: string
}

/** POST /v1/events — matches event.ingestRequest */
export type IngestEventRequest = {
  type: string
  payload: Record<string, unknown>
}

/** POST /v1/events — matches event.ingestResponse */
export type IngestEventResponse = {
  id: string
  type: string
  created_at: string
  deliveries_created: number
}

/** One entry in operator queue top list — matches stats.TenantBacklog */
export type TenantBacklog = {
  tenant_id: string
  due_count: number
}

/** GET /v1/operator/stats/queue — matches stats.QueueStats */
export type QueueStats = {
  pending_due: number
  in_flight: number
  pending_scheduled: number
  oldest_due_age_seconds: number | null
  failed_last_24h: number
  attempts_last_5m: number
  top_tenants_by_due: TenantBacklog[]
}

/** GET /v1/operator/stats/summary — matches stats.OperatorSummary */
export type OperatorSummary = {
  window: StatsWindow
  tenant_count: number
  events_received: number
  deliveries_by_status: Record<string, number>
  delivery_success_rate: number | null
}

/** GET /v1/tenants item — matches tenant.tenantResponse (operator list; no secrets) */
export type OperatorTenant = {
  id: string
  name: string
  created_at: string
  updated_at: string
}

/** GET /v1/tenants — matches tenant.listResponse */
export type OperatorTenantListResponse = {
  data: OperatorTenant[]
}
