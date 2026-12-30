-- Manual accounting entries do not affect usage logs or customer balances.
CREATE TABLE IF NOT EXISTS profit_adjustments (
    id BIGSERIAL PRIMARY KEY,
    adjustment_date DATE NOT NULL,
    amount NUMERIC(16,6) NOT NULL CHECK (amount <> 0 AND amount BETWEEN -1000000000 AND 1000000000),
    note VARCHAR(500) NOT NULL DEFAULT '',
    created_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_profit_adjustments_date ON profit_adjustments (adjustment_date, id);
