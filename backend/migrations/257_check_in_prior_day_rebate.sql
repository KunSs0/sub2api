-- The reward still belongs to the sign-in day. New incentives settle the
-- previous business day's spend; a NULL spend_date denotes a legacy claim for
-- the same day as its sign-in, including claims created by a rollback binary.
ALTER TABLE check_in_activity_rewards
    ADD COLUMN spend_date DATE,
    ADD CONSTRAINT check_in_activity_reward_spend_date_check CHECK (
        spend_date IS NULL OR (
            kind = 'incentive' AND spend_date = business_date - 1 AND status IN ('paid', 'not_qualified')
        )
    );

CREATE UNIQUE INDEX check_in_activity_incentive_spend_date_uidx
    ON check_in_activity_rewards (user_id, (COALESCE(spend_date, business_date)))
    WHERE kind = 'incentive';
