-- Revert: make deliveries.next_attempt_at NOT NULL again.
-- First, backfill any NULL values with NOW() so the constraint can be added.
-- Then restore the NOT NULL constraint (the DEFAULT NOW() remains).

UPDATE deliveries
    SET next_attempt_at = NOW()
    WHERE next_attempt_at IS NULL;

ALTER TABLE deliveries
    ALTER COLUMN next_attempt_at SET NOT NULL;