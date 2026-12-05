CREATE TABLE check_in_activity_control (
    id SMALLINT PRIMARY KEY CHECK (id = 1),
    enabled BOOLEAN NOT NULL DEFAULT false,
    first_effective_date DATE
);
INSERT INTO check_in_activity_control (id) VALUES (1);

-- Revisions are append-only. If a pending date is edited again, its newest
-- revision wins; settled and already signed records retain their version ID.
CREATE TABLE check_in_activity_configs (
    id BIGSERIAL PRIMARY KEY,
    effective_date DATE NOT NULL CHECK (EXTRACT(ISODOW FROM effective_date) = 1),
    rules JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX check_in_activity_configs_effective_idx ON check_in_activity_configs (effective_date, id);

CREATE TABLE check_in_activity_weeks (
    user_id BIGINT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    week_start DATE NOT NULL CHECK (EXTRACT(ISODOW FROM week_start) = 1),
    config_version BIGINT NOT NULL REFERENCES check_in_activity_configs (id),
    amounts_cents BIGINT[] NOT NULL CHECK (cardinality(amounts_cents) = 7),
    signed_count SMALLINT NOT NULL DEFAULT 0 CHECK (signed_count BETWEEN 0 AND 7),
    PRIMARY KEY (user_id, week_start)
);

CREATE TABLE check_in_activity_signs (
    user_id BIGINT NOT NULL,
    business_date DATE NOT NULL,
    week_start DATE NOT NULL,
    ordinal SMALLINT NOT NULL CHECK (ordinal BETWEEN 1 AND 7),
    config_version BIGINT NOT NULL REFERENCES check_in_activity_configs (id),
    signed_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (user_id, business_date),
    UNIQUE (user_id, week_start, ordinal),
    CHECK (business_date BETWEEN week_start AND week_start + 6),
    FOREIGN KEY (user_id, week_start) REFERENCES check_in_activity_weeks (user_id, week_start) ON DELETE CASCADE
);

CREATE TABLE check_in_activity_rewards (
    user_id BIGINT NOT NULL,
    business_date DATE NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('fixed', 'incentive')),
    status TEXT NOT NULL CHECK (status IN ('pending', 'not_qualified', 'paid', 'retry')),
    amount_cents BIGINT NOT NULL DEFAULT 0 CHECK (amount_cents >= 0),
    ordinary_spent NUMERIC(20,8) NOT NULL DEFAULT 0,
    paid_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ,
    config_version BIGINT NOT NULL REFERENCES check_in_activity_configs (id),
    PRIMARY KEY (user_id, business_date, kind),
    FOREIGN KEY (user_id, business_date) REFERENCES check_in_activity_signs (user_id, business_date) ON DELETE CASCADE
);
CREATE INDEX check_in_activity_rewards_due_idx ON check_in_activity_rewards (business_date, user_id)
    WHERE kind = 'incentive' AND status IN ('pending', 'retry');
CREATE INDEX check_in_activity_rewards_history_idx ON check_in_activity_rewards (business_date DESC, user_id DESC, kind);

CREATE TABLE check_in_activity_usage_daily (
    user_id BIGINT NOT NULL,
    business_date DATE NOT NULL,
    ordinary_spent NUMERIC(20,8) NOT NULL DEFAULT 0,
    PRIMARY KEY (user_id, business_date)
);

CREATE TABLE check_in_activity_credits (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    business_date DATE NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('fixed', 'incentive')),
    amount NUMERIC(20,8) NOT NULL CHECK (amount > 0),
    remaining NUMERIC(20,8) NOT NULL CHECK (remaining >= 0 AND remaining <= amount),
    granted_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL CHECK (expires_at > granted_at),
    UNIQUE (user_id, business_date, kind)
);
CREATE INDEX check_in_activity_credits_available_idx ON check_in_activity_credits (user_id, expires_at, id)
    WHERE remaining > 0;

CREATE TABLE check_in_activity_billing_debits (
    request_id TEXT NOT NULL,
    api_key_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    business_date DATE NOT NULL,
    activity_spent NUMERIC(20,8) NOT NULL,
    ordinary_spent NUMERIC(20,8) NOT NULL,
    overdraft NUMERIC(20,8) NOT NULL,
    PRIMARY KEY (request_id, api_key_id)
);

CREATE TABLE check_in_activity_batch_holds (
    batch_id TEXT NOT NULL,
    api_key_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    cash_held NUMERIC(20,8) NOT NULL,
    credits JSONB NOT NULL,
    status TEXT NOT NULL,
    PRIMARY KEY (batch_id, api_key_id)
);
