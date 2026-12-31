-- Confirmed profit accounting costs are independent of immutable customer charges.
-- Preview metadata never changes ledger costs until explicit confirmation.
CREATE TABLE IF NOT EXISTS profit_recalculations (
    id UUID PRIMARY KEY,
    created_by BIGINT NOT NULL REFERENCES users(id),
    scope JSONB NOT NULL,
    start_time TIMESTAMPTZ NOT NULL,
    end_time TIMESTAMPTZ NOT NULL,
    fingerprint TEXT NOT NULL,
    preview JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMPTZ NOT NULL,
    confirmed_at TIMESTAMPTZ,
    CHECK (start_time < end_time)
);

CREATE TABLE IF NOT EXISTS usage_profit_costs (
    usage_log_id BIGINT PRIMARY KEY,
    cost NUMERIC(20,6) NOT NULL CHECK (cost >= 0 AND cost <= 1000000000),
    batch_id UUID NOT NULL REFERENCES profit_recalculations(id),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- No FK to usage_logs: historical usage can be archived/partitioned independently;
-- audit rows retain the exact inputs and prior authoritative override.
CREATE TABLE IF NOT EXISTS profit_recalculation_items (
    batch_id UUID NOT NULL REFERENCES profit_recalculations(id),
    usage_log_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    group_id BIGINT,
    usage_created_at TIMESTAMPTZ NOT NULL,
    revenue NUMERIC(20,6) NOT NULL,
    old_cost NUMERIC(20,6) NOT NULL,
    old_cost_known BOOLEAN NOT NULL,
    old_override_cost NUMERIC(20,6),
    old_batch_id UUID,
    new_cost NUMERIC(20,6) NOT NULL,
    PRIMARY KEY (batch_id, usage_log_id)
);

CREATE INDEX IF NOT EXISTS idx_profit_recalculations_actor_date
    ON profit_recalculations (created_by, created_at DESC);
