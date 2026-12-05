-- Keep all legacy configuration and reward versions. New sign-ins read the
-- selected version directly, independent of the business date or weekly reset.
ALTER TABLE check_in_activity_control
    ADD COLUMN active_config_version BIGINT REFERENCES check_in_activity_configs (id);

-- Use the last saved rules (including any pending change). Keep the current
-- version when the only differences are obsolete scheduling or switch fields.
WITH latest AS (
    SELECT id, rules - ARRAY['enabled', 'start_date', 'end_date'] AS rules
    FROM check_in_activity_configs
    ORDER BY effective_date DESC, id DESC
    LIMIT 1
), current_rule AS (
    SELECT id, rules - ARRAY['enabled', 'start_date', 'end_date'] AS rules
    FROM check_in_activity_configs
    WHERE effective_date <= CURRENT_DATE
    ORDER BY effective_date DESC, id DESC
    LIMIT 1
)
UPDATE check_in_activity_control AS control
SET active_config_version = CASE WHEN current_rule.rules = latest.rules THEN current_rule.id ELSE latest.id END
FROM latest LEFT JOIN current_rule ON TRUE
WHERE control.id = 1;
