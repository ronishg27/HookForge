-- Make deliveries.next_attempt_at nullable.
-- The original schema declared it NOT NULL DEFAULT NOW(), but the column must
-- be NULL for terminal deliveries (delivered/failed) where no further attempt is scheduled.
-- The DEFAULT NOW() is retained so new pending deliveries get a value automatically.

ALTER TABLE deliveries
    ALTER COLUMN next_attempt_at DROP NOT NULL;