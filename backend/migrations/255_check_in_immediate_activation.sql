-- A legacy first activation could be pending until next Monday. Snapshot
-- those rules for this week, when no legacy sign-ins could have used them.
-- Keep the scheduled revision, historical versions, and switch unchanged.
WITH legacy_pending AS (
    SELECT first_effective_date, CURRENT_DATE AS business_date
    FROM check_in_activity_control
    WHERE id = 1 AND first_effective_date > CURRENT_DATE
    FOR UPDATE
)
INSERT INTO check_in_activity_configs (effective_date, rules)
SELECT date_trunc('week', pending.business_date::timestamp)::date, scheduled.rules
FROM legacy_pending AS pending
CROSS JOIN LATERAL (
    SELECT rules
    FROM check_in_activity_configs
    WHERE effective_date = pending.first_effective_date
    ORDER BY id DESC
    LIMIT 1
) AS scheduled;
