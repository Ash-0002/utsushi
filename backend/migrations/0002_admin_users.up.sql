-- The only accounts in the system. Rows are inserted by cmd/admin, never by HTTP.
CREATE TABLE admin_users (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email         CITEXT      NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    name          TEXT        NOT NULL,
    role          TEXT        NOT NULL DEFAULT 'owner',
    is_active     BOOLEAN     NOT NULL DEFAULT TRUE,
    last_login_at TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT admin_users_role_check  CHECK (role IN ('owner')),
    CONSTRAINT admin_users_email_check CHECK (position('@' IN email) > 1)
);

CREATE TRIGGER admin_users_set_updated_at
    BEFORE UPDATE ON admin_users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Rotating refresh tokens. Only the SHA-256 hash is stored.
CREATE TABLE refresh_tokens (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_user_id UUID        NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    token_hash    TEXT        NOT NULL UNIQUE,
    user_agent    TEXT,
    ip            TEXT,
    expires_at    TIMESTAMPTZ NOT NULL,
    revoked_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX refresh_tokens_active_idx
    ON refresh_tokens (admin_user_id) WHERE revoked_at IS NULL;
CREATE INDEX refresh_tokens_expiry_idx
    ON refresh_tokens (expires_at) WHERE revoked_at IS NULL;
