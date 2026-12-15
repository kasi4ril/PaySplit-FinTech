-- +goose Up
-- Short-lived, single-use email OTPs. Distinct from email_verification_tokens,
-- which carry long-lived emailed links. Codes are stored hashed; the raw code
-- only ever exists in the email itself (or a dev-only API response).
CREATE TABLE email_otps (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    otp_hash VARCHAR(64) NOT NULL,
    purpose VARCHAR(30) NOT NULL DEFAULT 'EMAIL_VERIFICATION'
        CHECK (purpose IN ('EMAIL_VERIFICATION', 'PASSWORD_RESET', 'LOGIN')),
    attempts SMALLINT NOT NULL DEFAULT 0,
    max_attempts SMALLINT NOT NULL DEFAULT 5,
    expires_at TIMESTAMPTZ NOT NULL,
    consumed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_email_otps_user_purpose ON email_otps (user_id, purpose, created_at DESC);
CREATE INDEX idx_email_otps_hash ON email_otps (otp_hash) WHERE consumed_at IS NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_email_otps_hash;
DROP INDEX IF EXISTS idx_email_otps_user_purpose;
DROP TABLE IF EXISTS email_otps;
