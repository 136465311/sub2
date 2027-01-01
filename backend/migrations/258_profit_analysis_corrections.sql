-- Profit-analysis corrections are immutable scoped multiplier rules. They never
-- update usage_logs, customer charges, account settings or per-request prices.
CREATE TABLE IF NOT EXISTS profit_analysis_correction_batches (
    id UUID PRIMARY KEY,
    created_by BIGINT NOT NULL,
    payload_hash TEXT NOT NULL,
    result JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS profit_analysis_corrections (
    id BIGSERIAL PRIMARY KEY,
    batch_id UUID NOT NULL REFERENCES profit_analysis_correction_batches(id),
    user_id BIGINT NOT NULL,
    group_id BIGINT,
    start_time TIMESTAMPTZ NOT NULL,
    end_time TIMESTAMPTZ NOT NULL,
    snapshot_max_id BIGINT NOT NULL CHECK (snapshot_max_id > 0),
    multiplier NUMERIC(20,6) NOT NULL CHECK (multiplier >= 0 AND multiplier <= 1000000),
    request_count BIGINT NOT NULL CHECK (request_count > 0),
    revenue NUMERIC NOT NULL CHECK (revenue >= 0),
    base_cost NUMERIC NOT NULL CHECK (base_cost >= 0),
    old_cost NUMERIC NOT NULL CHECK (old_cost >= 0),
    new_cost NUMERIC NOT NULL CHECK (new_cost >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (start_time < end_time)
);

CREATE INDEX IF NOT EXISTS idx_profit_analysis_corrections_pair_latest
    ON profit_analysis_corrections (user_id, group_id, id DESC)
    INCLUDE (start_time, end_time, snapshot_max_id, multiplier);
CREATE INDEX IF NOT EXISTS idx_profit_analysis_correction_batches_actor_date
    ON profit_analysis_correction_batches (created_by, created_at DESC);
