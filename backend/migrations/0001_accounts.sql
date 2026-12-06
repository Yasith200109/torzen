-- TORZEN accounts, sessions and audit log. PostgreSQL 16+.
CREATE EXTENSION IF NOT EXISTS citext;

CREATE TABLE users (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email              citext NOT NULL UNIQUE CHECK (length(email) BETWEEN 3 AND 254),
    password_hash      text   NOT NULL,                 -- argon2id PHC string
    display_name       text   NOT NULL DEFAULT '' CHECK (length(display_name) <= 80),
    role               text   NOT NULL DEFAULT 'user' CHECK (role IN ('user', 'admin')),
    status             text   NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'suspended')),
    email_verified_at  timestamptz,
    storage_quota_bytes bigint NOT NULL DEFAULT 10737418240 CHECK (storage_quota_bytes >= 0),
    created_at         timestamptz NOT NULL DEFAULT now(),
    deleted_at         timestamptz
);

-- Opaque session tokens: only the SHA-256 of the token is stored.
CREATE TABLE sessions (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash  bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
    csrf_hash   bytea NOT NULL CHECK (length(csrf_hash) = 32),
    user_agent  text NOT NULL DEFAULT '' CHECK (length(user_agent) <= 300),
    created_at  timestamptz NOT NULL DEFAULT now(),
    last_seen_at timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL
);
CREATE INDEX sessions_user_idx ON sessions (user_id);
CREATE INDEX sessions_expiry_idx ON sessions (expires_at);

-- One-time tokens for email verification and password reset (hash only).
CREATE TABLE one_time_tokens (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    purpose     text NOT NULL CHECK (purpose IN ('verify_email', 'reset_password')),
    token_hash  bytea NOT NULL UNIQUE CHECK (length(token_hash) = 32),
    expires_at  timestamptz NOT NULL,
    used_at     timestamptz
);
CREATE INDEX one_time_tokens_user_idx ON one_time_tokens (user_id, purpose);

-- Append-only; rows survive account deletion (user_id is nulled, not cascaded).
CREATE TABLE audit_log (
    id         bigserial PRIMARY KEY,
    at         timestamptz NOT NULL DEFAULT now(),
    user_id    uuid REFERENCES users(id) ON DELETE SET NULL,
    action     text NOT NULL CHECK (length(action) <= 64),
    detail     jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX audit_log_user_idx ON audit_log (user_id, at DESC);
