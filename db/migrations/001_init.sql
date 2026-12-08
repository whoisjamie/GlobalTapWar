-- 1) Users
CREATE TABLE users (
    id BIGSERIAL PRIMARY KEY,
    telegram_user_id BIGINT NOT NULL UNIQUE,
    username TEXT,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    is_banned BOOLEAN NOT NULL DEFAULT false,
    suspicion_score INT NOT NULL DEFAULT 0
);

-- 2) Entitlements
CREATE TABLE entitlements (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    type TEXT NOT NULL,
    expires_at TIMESTAMPTZ,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_entitlements_user_id ON entitlements(user_id);
CREATE INDEX idx_entitlements_type ON entitlements(type);
CREATE INDEX idx_entitlements_expires_at ON entitlements(expires_at);

-- 3) Wars
CREATE TABLE wars (
    id BIGSERIAL PRIMARY KEY,
    type TEXT NOT NULL CHECK (type IN ('global', 'group')),
    status TEXT NOT NULL CHECK (status IN ('scheduled', 'active', 'ended')),
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    created_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    group_chat_id BIGINT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at)
);
CREATE INDEX idx_wars_type_status_starts_at ON wars(type, status, starts_at);
CREATE INDEX idx_wars_group_chat_id ON wars(group_chat_id);

-- 4) War Entries
CREATE TABLE war_entries (
    id BIGSERIAL PRIMARY KEY,
    war_id BIGINT NOT NULL REFERENCES wars(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    entry_type TEXT NOT NULL CHECK (entry_type IN ('free', 'paid', 'pass')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(war_id, user_id)
);
CREATE INDEX idx_war_entries_war_id ON war_entries(war_id);
CREATE INDEX idx_war_entries_user_id ON war_entries(user_id);

-- 5) War Results
CREATE TABLE war_results (
    id BIGSERIAL PRIMARY KEY,
    war_id BIGINT NOT NULL REFERENCES wars(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    taps INT NOT NULL CHECK (taps >= 0),
    rank INT,
    percentile NUMERIC(5,2),
    is_valid BOOLEAN NOT NULL DEFAULT true,
    suspicious_score INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(war_id, user_id)
);
CREATE INDEX idx_war_results_war_id_taps_desc ON war_results(war_id, taps DESC);
CREATE INDEX idx_war_results_user_id_created_at_desc ON war_results(user_id, created_at DESC);

-- 6) Payments
CREATE TABLE payments (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    provider_charge_id TEXT NOT NULL,
    amount INT NOT NULL CHECK (amount >= 0),
    currency TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('pending', 'paid', 'failed', 'refunded')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(provider, provider_charge_id)
);
CREATE INDEX idx_payments_user_id_created_at_desc ON payments(user_id, created_at DESC);
CREATE INDEX idx_payments_status ON payments(status);

---- create above / drop below ----

DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS war_results;
DROP TABLE IF EXISTS war_entries;
DROP TABLE IF EXISTS wars;
DROP TABLE IF EXISTS entitlements;
DROP TABLE IF EXISTS users;
