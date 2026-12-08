-- 1) Paid Attempt Credits (Fixing missing table from previous task)
CREATE TABLE IF NOT EXISTS user_entitlements (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    credits INT NOT NULL DEFAULT 0 CHECK (credits >= 0),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- 2) Anti-Abuse Fields
ALTER TABLE users 
ADD COLUMN IF NOT EXISTS is_shadow_banned BOOLEAN NOT NULL DEFAULT false,
ADD COLUMN IF NOT EXISTS shadow_ban_reason TEXT,
ADD COLUMN IF NOT EXISTS shadow_ban_until TIMESTAMPTZ;

---- create above / drop below ----

ALTER TABLE users 
DROP COLUMN IF EXISTS shadow_ban_until,
DROP COLUMN IF EXISTS shadow_ban_reason,
DROP COLUMN IF EXISTS is_shadow_banned;

DROP TABLE IF EXISTS user_entitlements;
