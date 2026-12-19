-- Independent 8K image pricing; NULL preserves existing group configuration.
ALTER TABLE groups ADD COLUMN IF NOT EXISTS image_price_8k DECIMAL(20,8);
COMMENT ON COLUMN groups.image_price_8k IS '8K image generation unit price (USD); independent from legacy tiers';
