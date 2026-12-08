-- Production V1 foundations: catalog, payments, sessions, seasons, groups, admin audit.

ALTER TABLE payments
ADD COLUMN IF NOT EXISTS sku TEXT,
ADD COLUMN IF NOT EXISTS telegram_payment_charge_id TEXT,
ADD COLUMN IF NOT EXISTS provider_payment_charge_id TEXT,
ADD COLUMN IF NOT EXISTS raw_payload JSONB NOT NULL DEFAULT '{}'::jsonb,
ADD COLUMN IF NOT EXISTS paid_at TIMESTAMPTZ,
ADD COLUMN IF NOT EXISTS granted_at TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS idx_wars_global_start_unique
ON wars(type, starts_at)
WHERE type = 'global';

CREATE TABLE IF NOT EXISTS product_catalog (
    sku TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    description TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('ticket', 'pass', 'cosmetic')),
    price_xtr INT NOT NULL CHECK (price_xtr > 0),
    credits INT NOT NULL DEFAULT 0 CHECK (credits >= 0),
    duration_seconds INT,
    entitlement_type TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    active BOOLEAN NOT NULL DEFAULT true,
    sort_order INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO product_catalog (sku, title, description, kind, price_xtr, credits, duration_seconds, entitlement_type, metadata, sort_order)
VALUES
('ticket_1', 'Extra War Ticket', 'One extra entry after your daily free attempt.', 'ticket', 5, 1, NULL, NULL, '{}'::jsonb, 10),
('pass_24h', '24H Unlimited Pass', 'Unlimited war entries for 24 hours.', 'pass', 25, 0, 86400, 'pass_24h', '{"rank_protection":true}'::jsonb, 20),
('cosmetic_neon_pack', 'Neon Cosmetic Pack', 'Unlock neon arena profile cosmetics.', 'cosmetic', 50, 0, NULL, 'cosmetic_neon_pack', '{"theme":"neon"}'::jsonb, 30)
ON CONFLICT (sku) DO UPDATE
SET title = EXCLUDED.title,
    description = EXCLUDED.description,
    kind = EXCLUDED.kind,
    price_xtr = EXCLUDED.price_xtr,
    credits = EXCLUDED.credits,
    duration_seconds = EXCLUDED.duration_seconds,
    entitlement_type = EXCLUDED.entitlement_type,
    metadata = EXCLUDED.metadata,
    sort_order = EXCLUDED.sort_order,
    updated_at = now();

CREATE TABLE IF NOT EXISTS seasons (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('scheduled', 'active', 'ended')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at)
);
CREATE INDEX IF NOT EXISTS idx_seasons_status_starts_at ON seasons(status, starts_at);

CREATE TABLE IF NOT EXISTS user_reward_state (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    xp INT NOT NULL DEFAULT 0 CHECK (xp >= 0),
    streak_days INT NOT NULL DEFAULT 0 CHECK (streak_days >= 0),
    last_claim_date DATE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS telegram_groups (
    id BIGSERIAL PRIMARY KEY,
    telegram_chat_id BIGINT NOT NULL UNIQUE,
    title TEXT,
    registered_by_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS group_war_entries (
    war_id BIGINT NOT NULL REFERENCES wars(id) ON DELETE CASCADE,
    group_id BIGINT NOT NULL REFERENCES telegram_groups(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (war_id, group_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_group_war_entries_group_war ON group_war_entries(group_id, war_id);

CREATE TABLE IF NOT EXISTS war_sessions (
    id BIGSERIAL PRIMARY KEY,
    war_id BIGINT NOT NULL REFERENCES wars(id) ON DELETE CASCADE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    session_token TEXT NOT NULL UNIQUE,
    entry_type TEXT NOT NULL CHECK (entry_type IN ('free', 'paid', 'pass')),
    group_id BIGINT REFERENCES telegram_groups(id) ON DELETE SET NULL,
    tap_total INT NOT NULL DEFAULT 0 CHECK (tap_total >= 0),
    last_seq INT NOT NULL DEFAULT 0 CHECK (last_seq >= 0),
    last_client_elapsed_ms INT NOT NULL DEFAULT 0 CHECK (last_client_elapsed_ms >= 0),
    suspicious_score INT NOT NULL DEFAULT 0,
    finalized_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(war_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_war_sessions_war_user ON war_sessions(war_id, user_id);
CREATE INDEX IF NOT EXISTS idx_war_sessions_group_war ON war_sessions(group_id, war_id);

CREATE TABLE IF NOT EXISTS admin_audit_logs (
    id BIGSERIAL PRIMARY KEY,
    admin_user_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    action TEXT NOT NULL,
    target_type TEXT NOT NULL,
    target_id TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_admin_audit_logs_created_at ON admin_audit_logs(created_at DESC);

CREATE INDEX IF NOT EXISTS idx_payments_sku ON payments(sku);
CREATE INDEX IF NOT EXISTS idx_payments_telegram_charge ON payments(telegram_payment_charge_id);

---- create above / drop below ----

DROP INDEX IF EXISTS idx_payments_telegram_charge;
DROP INDEX IF EXISTS idx_payments_sku;
DROP TABLE IF EXISTS admin_audit_logs;
DROP TABLE IF EXISTS war_sessions;
DROP TABLE IF EXISTS group_war_entries;
DROP TABLE IF EXISTS telegram_groups;
DROP TABLE IF EXISTS user_reward_state;
DROP TABLE IF EXISTS seasons;
DROP TABLE IF EXISTS product_catalog;
DROP INDEX IF EXISTS idx_wars_global_start_unique;
ALTER TABLE payments
DROP COLUMN IF EXISTS granted_at,
DROP COLUMN IF EXISTS paid_at,
DROP COLUMN IF EXISTS raw_payload,
DROP COLUMN IF EXISTS provider_payment_charge_id,
DROP COLUMN IF EXISTS telegram_payment_charge_id,
DROP COLUMN IF EXISTS sku;
