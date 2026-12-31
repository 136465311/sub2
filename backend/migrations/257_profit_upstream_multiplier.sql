-- Correcting the upstream accounting multiplier is local historical cost
-- accounting only. Never overwrite the upstream declaration or account config.
ALTER TABLE usage_profit_costs
    ADD COLUMN IF NOT EXISTS upstream_multiplier NUMERIC(20,6)
    CHECK (upstream_multiplier >= 0 AND upstream_multiplier <= 1000000);

ALTER TABLE profit_recalculation_items
    ADD COLUMN IF NOT EXISTS upstream_base_cost NUMERIC,
    ADD COLUMN IF NOT EXISTS old_upstream_multiplier NUMERIC,
    ADD COLUMN IF NOT EXISTS old_override_upstream_multiplier NUMERIC(20,6),
    ADD COLUMN IF NOT EXISTS new_upstream_multiplier NUMERIC(20,6);
