-- An immutable receipt of the original grant, not a second spendable balance.
-- Keep receipts even when the account or the original source row is deleted.
CREATE TABLE activity_balance_grants (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL CHECK (user_id > 0),
    cause TEXT NOT NULL CHECK (cause ~ '^[a-z][a-z0-9_]{0,63}$'),
    source_no TEXT NOT NULL CHECK (source_no ~ '^[A-Za-z0-9._:/-]{1,128}$'),
    amount NUMERIC(26,8) NOT NULL CHECK (amount > 0 AND amount <> 'NaN'::numeric),
    balance_type TEXT NOT NULL CHECK (balance_type IN ('activity', 'ordinary')),
    granted_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ,
    CHECK ((balance_type = 'activity' AND expires_at IS NOT NULL AND expires_at > granted_at)
        OR (balance_type = 'ordinary' AND expires_at IS NULL)),
    UNIQUE (cause, source_no)
);
CREATE INDEX activity_balance_grants_time_idx ON activity_balance_grants (granted_at DESC, id DESC);
CREATE INDEX activity_balance_grants_user_time_idx ON activity_balance_grants (user_id, granted_at DESC, id DESC);
CREATE INDEX activity_balance_grants_cause_time_idx ON activity_balance_grants (cause, granted_at DESC, id DESC);
CREATE INDEX activity_balance_grants_source_idx ON activity_balance_grants (source_no);

-- The same source can be replayed but cannot change beneficiary, value, or
-- expiry. Preserve the first receipt's grant timestamp on replay.
CREATE FUNCTION record_activity_balance_grant(
    grant_user_id BIGINT, grant_cause TEXT, grant_source_no TEXT, grant_amount NUMERIC,
    grant_balance_type TEXT, grant_time TIMESTAMPTZ, grant_expiry TIMESTAMPTZ
) RETURNS BOOLEAN LANGUAGE plpgsql AS $$
DECLARE
    receipt activity_balance_grants%ROWTYPE;
BEGIN
    IF grant_amount <> round(grant_amount, 8) THEN
        RAISE EXCEPTION 'activity balance grant amount exceeds eight decimal places' USING ERRCODE = '22023';
    END IF;
    SELECT * INTO receipt FROM activity_balance_grants WHERE cause = grant_cause AND source_no = grant_source_no;
    IF NOT FOUND THEN
        INSERT INTO activity_balance_grants (user_id, cause, source_no, amount, balance_type, granted_at, expires_at)
        VALUES (grant_user_id, grant_cause, grant_source_no, grant_amount, grant_balance_type, grant_time, grant_expiry)
        ON CONFLICT (cause, source_no) DO NOTHING;
        IF FOUND THEN
            RETURN true;
        END IF;
        -- Another transaction inserted the same source before we could.
        SELECT * INTO STRICT receipt FROM activity_balance_grants WHERE cause = grant_cause AND source_no = grant_source_no;
    END IF;
    IF receipt.user_id = grant_user_id AND receipt.amount = grant_amount
        AND receipt.balance_type = grant_balance_type AND receipt.expires_at IS NOT DISTINCT FROM grant_expiry THEN
        RETURN false;
    END IF;
    RAISE EXCEPTION 'activity balance grant source conflicts with its original receipt' USING ERRCODE = '23505';
END;
$$;

-- These triggers share the source transactions, including when an older
-- binary is still running during a rollout. None changes a user's balance.
CREATE FUNCTION track_check_in_balance_grant() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    PERFORM record_activity_balance_grant(NEW.user_id, 'check_in_' || NEW.kind,
        NEW.user_id::text || ':' || to_char(NEW.business_date, 'YYYY-MM-DD'),
        NEW.amount, 'activity', NEW.granted_at, NEW.expires_at);
    RETURN NULL;
END;
$$;
CREATE TRIGGER track_check_in_balance_grant AFTER INSERT ON check_in_activity_credits
    FOR EACH ROW EXECUTE FUNCTION track_check_in_balance_grant();

CREATE FUNCTION track_promo_code_balance_grant() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    PERFORM record_activity_balance_grant(NEW.user_id, 'promo_code', NEW.id::text,
        NEW.bonus_amount, 'ordinary', NEW.used_at, NULL);
    RETURN NULL;
END;
$$;
CREATE TRIGGER track_promo_code_balance_grant AFTER INSERT ON promo_code_usages
    FOR EACH ROW WHEN (NEW.bonus_amount > 0 AND NEW.bonus_amount <> 'NaN'::numeric)
    EXECUTE FUNCTION track_promo_code_balance_grant();

CREATE INDEX activity_balance_grants_payment_source_idx ON payment_orders (recharge_code)
    WHERE order_type = 'balance' AND bonus_amount > 0 AND bonus_amount <> 'NaN'::numeric AND recharge_code <> '';

-- Balance fulfillment redeems the code in the same transaction as the balance
-- update; completed_at can be later (e.g. fulfillment is retried after credit).
CREATE FUNCTION track_recharge_bonus_balance_grant() RETURNS TRIGGER LANGUAGE plpgsql AS $$
BEGIN
    PERFORM record_activity_balance_grant(p.user_id, 'recharge_bonus', p.id::text,
        p.bonus_amount, 'ordinary', NEW.used_at, NULL)
    FROM payment_orders p
    WHERE p.recharge_code = NEW.code AND p.recharge_code <> '' AND p.user_id = NEW.used_by
        AND p.order_type = 'balance' AND p.bonus_amount > 0 AND p.bonus_amount <> 'NaN'::numeric
        AND p.amount = NEW.value AND (p.paid_at IS NOT NULL OR p.completed_at IS NOT NULL);
    RETURN NULL;
END;
$$;
CREATE TRIGGER track_recharge_bonus_balance_grant AFTER UPDATE OF status ON redeem_codes
    FOR EACH ROW WHEN (OLD.status = 'unused' AND NEW.status = 'used' AND NEW.type = 'balance'
        AND NEW.used_by IS NOT NULL AND NEW.used_at IS NOT NULL)
    EXECUTE FUNCTION track_recharge_bonus_balance_grant();

-- Historical records are copied, never paid again. Triggers are installed
-- before the copy so already-running transactions cannot leave a gap.
INSERT INTO activity_balance_grants (user_id, cause, source_no, amount, balance_type, granted_at, expires_at)
SELECT c.user_id, 'check_in_' || c.kind, c.user_id::text || ':' || to_char(c.business_date, 'YYYY-MM-DD'),
    c.amount, 'activity', c.granted_at, c.expires_at
FROM check_in_activity_credits c WHERE c.amount <> 'NaN'::numeric;

INSERT INTO activity_balance_grants (user_id, cause, source_no, amount, balance_type, granted_at)
SELECT u.user_id, 'promo_code', u.id::text, u.bonus_amount, 'ordinary', u.used_at
FROM promo_code_usages u WHERE u.bonus_amount > 0 AND u.bonus_amount <> 'NaN'::numeric;

INSERT INTO activity_balance_grants (user_id, cause, source_no, amount, balance_type, granted_at)
SELECT p.user_id, 'recharge_bonus', p.id::text, p.bonus_amount, 'ordinary', COALESCE(r.used_at, p.completed_at)
FROM payment_orders p
LEFT JOIN redeem_codes r ON r.code = p.recharge_code AND r.status = 'used' AND r.type = 'balance'
    AND r.used_by = p.user_id AND r.value = p.amount AND r.used_at IS NOT NULL AND p.recharge_code <> ''
WHERE p.order_type = 'balance' AND p.bonus_amount > 0 AND p.bonus_amount <> 'NaN'::numeric
    AND (p.completed_at IS NOT NULL OR (p.paid_at IS NOT NULL AND r.used_at IS NOT NULL));
