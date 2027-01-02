-- New rules can begin at a precise instant and continue indefinitely. Existing
-- confirmed rules keep their original frozen historical-membership semantics.
ALTER TABLE profit_analysis_corrections
    ALTER COLUMN end_time DROP NOT NULL,
    ADD COLUMN IF NOT EXISTS applies_to_future BOOLEAN NOT NULL DEFAULT FALSE;

-- NULL end_time is reserved for new ongoing rules, never legacy snapshots.
ALTER TABLE profit_analysis_corrections
    ADD CONSTRAINT profit_correction_ongoing_requires_future
    CHECK (end_time IS NOT NULL OR applies_to_future);
