CREATE TABLE tenants (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(150) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    name VARCHAR(100) NOT NULL,
    key_prefix VARCHAR(16) NOT NULL,
    key_hash TEXT NOT NULL UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ
);


CREATE TABLE webhook_endpoints(
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
  url TEXT NOT NULL,
  description VARCHAR(255),
  signing_secret_encrypted BYTEA NOT NULL,
  is_active BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),



  UNIQUE (tenant_id, id)   -- tables such as endpoint_subscriptions and deliveries will reference both tenant_id and endpoint_id through a composite foreign key.
);


CREATE TABLE endpoint_subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    endpoint_id UUID NOT NULL,
    event_type VARCHAR(150) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT fk_subscription_endpoint
        FOREIGN KEY (tenant_id, endpoint_id)
        REFERENCES webhook_endpoints (tenant_id, id)
        ON DELETE CASCADE,

    CONSTRAINT uq_endpoint_event
        UNIQUE (endpoint_id, event_type),

    CONSTRAINT chk_subscription_event_type
        CHECK (LENGTH(TRIM(event_type)) > 0)
);

CREATE INDEX idx_subscriptions_tenant_event
    ON endpoint_subscriptions (tenant_id, event_type);


CREATE TABLE events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL REFERENCES tenants(id) ON DELETE CASCADE,
    event_type VARCHAR(150) NOT NULL,
    payload JSONB NOT NULL,
    idempotency_key VARCHAR(255),
    request_hash BYTEA,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (tenant_id, id),

    CONSTRAINT chk_event_type
        CHECK (LENGTH(TRIM(event_type)) > 0),

    CONSTRAINT chk_event_payload_object
        CHECK (jsonb_typeof(payload) = 'object'),

    CONSTRAINT chk_idempotency_fields
        CHECK (
            (idempotency_key IS NULL AND request_hash IS NULL)
            OR
            (idempotency_key IS NOT NULL AND request_hash IS NOT NULL)
        )
);

CREATE UNIQUE INDEX uq_events_tenant_idempotency
    ON events (tenant_id, idempotency_key)
    WHERE idempotency_key IS NOT NULL;

CREATE INDEX idx_events_tenant_created
    ON events (tenant_id, created_at DESC);

CREATE INDEX idx_events_tenant_type
    ON events (tenant_id, event_type);




CREATE TABLE deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id UUID NOT NULL,
    event_id UUID NOT NULL,
    endpoint_id UUID NOT NULL,

    status VARCHAR(30) NOT NULL DEFAULT 'pending',
    attempt_count INTEGER NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    lease_token UUID,
    lease_expires_at TIMESTAMPTZ,

    completed_at TIMESTAMPTZ,
    replay_of_delivery_id UUID,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (tenant_id, id),

    CONSTRAINT fk_delivery_event
        FOREIGN KEY (tenant_id, event_id)
        REFERENCES events (tenant_id, id),

    CONSTRAINT fk_delivery_endpoint
        FOREIGN KEY (tenant_id, endpoint_id)
        REFERENCES webhook_endpoints (tenant_id, id),

    CONSTRAINT fk_delivery_replay
        FOREIGN KEY (tenant_id, replay_of_delivery_id)
        REFERENCES deliveries (tenant_id, id),

    CONSTRAINT chk_delivery_status
        CHECK (status IN (
            'pending',
            'processing',
            'retry_scheduled',
            'delivered',
            'failed'
        )),

    CONSTRAINT chk_delivery_attempt_count
        CHECK (attempt_count >= 0),

    CONSTRAINT chk_delivery_lease
        CHECK (
            (status = 'processing'
                AND lease_token IS NOT NULL
                AND lease_expires_at IS NOT NULL)
            OR
            (status <> 'processing'
                AND lease_token IS NULL
                AND lease_expires_at IS NULL)
        ),

    CONSTRAINT chk_delivery_completion
        CHECK (
            (status IN ('delivered', 'failed') AND completed_at IS NOT NULL)
            OR
            (status NOT IN ('delivered', 'failed') AND completed_at IS NULL)
        ),

    CONSTRAINT chk_delivery_not_own_replay
        CHECK (
            replay_of_delivery_id IS NULL
            OR replay_of_delivery_id <> id
        )
);

-- Find deliveries ready for processing.
CREATE INDEX idx_deliveries_queue
    ON deliveries (next_attempt_at, created_at)
    WHERE status IN ('pending', 'retry_scheduled');

-- Find deliveries whose worker leases have expired.
CREATE INDEX idx_deliveries_expired_leases
    ON deliveries (lease_expires_at)
    WHERE status = 'processing';

-- Tenant delivery history.
CREATE INDEX idx_deliveries_tenant_created
    ON deliveries (tenant_id, created_at DESC);

-- Endpoint delivery history.
CREATE INDEX idx_deliveries_endpoint_created
    ON deliveries (endpoint_id, created_at DESC);

-- Find deliveries belonging to an event.
CREATE INDEX idx_deliveries_event
    ON deliveries (event_id);

-- Find replays of a particular delivery.
CREATE INDEX idx_deliveries_replay_source
    ON deliveries (replay_of_delivery_id)
    WHERE replay_of_delivery_id IS NOT NULL;
    

-- Record individual HTTP delivery attempts.
CREATE TABLE delivery_attempts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    delivery_id UUID NOT NULL REFERENCES deliveries(id) ON DELETE CASCADE,

    attempt_number INTEGER NOT NULL,
    response_status INTEGER,
    response_body TEXT,
    error_message TEXT,
    duration_ms BIGINT,

    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,

    CONSTRAINT uq_delivery_attempt_number
        UNIQUE (delivery_id, attempt_number),

    CONSTRAINT chk_attempt_number
        CHECK (attempt_number > 0),

    CONSTRAINT chk_attempt_duration
        CHECK (duration_ms IS NULL OR duration_ms >= 0),

    CONSTRAINT chk_response_status
        CHECK (
            response_status IS NULL
            OR response_status BETWEEN 100 AND 599
        ),

    CONSTRAINT chk_response_body_size
        CHECK (
            response_body IS NULL
            OR OCTET_LENGTH(response_body) <= 65536
        ),

    CONSTRAINT chk_attempt_completion
        CHECK (
            completed_at IS NULL
            OR completed_at >= started_at
        )
);

CREATE INDEX idx_attempts_delivery
    ON delivery_attempts (delivery_id, attempt_number);


