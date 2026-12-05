-- Check-in rewards now credit the ordinary balance instead of a separate
-- activity-credit bucket. Convert every unspent activity credit exactly once so
-- no reward can be spendable from two balances.
DO $$
DECLARE
    unspent RECORD;
BEGIN
    FOR unspent IN
        SELECT c.id, c.user_id, c.remaining FROM check_in_activity_credits c
        WHERE c.remaining > 0 ORDER BY c.user_id, c.id FOR UPDATE OF c
    LOOP
        -- Clearing the bucket before posting makes a partial rerun see nothing
        -- left, so the main balance receives this amount once.
        UPDATE check_in_activity_credits SET remaining = 0 WHERE id = unspent.id;
        UPDATE users SET balance = balance + unspent.remaining, updated_at = NOW() WHERE id = unspent.user_id;
    END LOOP;
END;
$$;
