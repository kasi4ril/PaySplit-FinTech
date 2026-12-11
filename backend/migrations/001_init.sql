-- +goose Up
-- Enable UUID generation
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- 1. USERS & RBAC
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    role VARCHAR(20) NOT NULL DEFAULT 'CUSTOMER' CHECK (role IN ('CUSTOMER', 'ADMIN')),
    first_name VARCHAR(100) NOT NULL,
    last_name VARCHAR(100) NOT NULL,
    country_code VARCHAR(3),
    phone_e164 VARCHAR(25),
    email_verified_at TIMESTAMPTZ,
    expected_salary_day SMALLINT CHECK (expected_salary_day BETWEEN 1 AND 31),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE email_verification_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash VARCHAR(64) NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 2. KYC & LIVENESS (Normalized State Machine)
CREATE TABLE kyc_records (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    region VARCHAR(20) NOT NULL DEFAULT 'NIGERIA',
    id_type VARCHAR(30) CHECK (id_type IN ('BVN', 'NIN', 'PASSPORT', 'NATIONAL_ID')),
    id_hash VARCHAR(64),
    id_masked VARCHAR(32),
    provider VARCHAR(50) NOT NULL,
    provider_ref VARCHAR(120),
    liveness_status VARCHAR(30) NOT NULL DEFAULT 'NOT_STARTED'
        CHECK (liveness_status IN ('NOT_STARTED', 'PENDING', 'PASSED', 'FAILED')),
    status VARCHAR(30) NOT NULL DEFAULT 'NOT_STARTED'
        CHECK (status IN (
            'NOT_STARTED', 'IN_PROGRESS', 'PENDING_REVIEW',
            'ACTION_REQUIRED', 'APPROVED', 'REJECTED', 'REVERIFICATION_REQUIRED'
        )),
    rejection_reason TEXT,
    verified_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. DOUBLE-ENTRY CHART OF ACCOUNTS
CREATE TABLE ledger_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES users(id) ON DELETE RESTRICT,
    account_type VARCHAR(40) NOT NULL CHECK (account_type IN (
        'SALARY_COLLECTION',
        'SAVINGS_WALLET',
        'SYSTEM_EXTERNAL_CLEARING',
        'SYSTEM_PAYOUT_CLEARING',
        'SYSTEM_FEE_REVENUE'
    )),
    currency VARCHAR(3) NOT NULL DEFAULT 'NGN',
    status VARCHAR(20) NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'FROZEN', 'CLOSED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Seed authoritative system-level clearing accounts (user_id IS NULL)
INSERT INTO ledger_accounts (id, user_id, account_type, currency) VALUES
    ('00000000-0000-0000-0000-000000000001', NULL, 'SYSTEM_EXTERNAL_CLEARING', 'NGN'),
    ('00000000-0000-0000-0000-000000000002', NULL, 'SYSTEM_PAYOUT_CLEARING', 'NGN'),
    ('00000000-0000-0000-0000-000000000003', NULL, 'SYSTEM_FEE_REVENUE', 'NGN');

-- 4. DEDICATED VIRTUAL SALARY COLLECTION ACCOUNTS
CREATE TABLE virtual_accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL UNIQUE REFERENCES users(id) ON DELETE RESTRICT,
    ledger_account_id UUID NOT NULL UNIQUE REFERENCES ledger_accounts(id) ON DELETE RESTRICT,
    provider VARCHAR(50) NOT NULL,
    provider_account_ref VARCHAR(120) NOT NULL UNIQUE,
    account_number VARCHAR(20) NOT NULL UNIQUE,
    account_name VARCHAR(150) NOT NULL,
    bank_name VARCHAR(100) NOT NULL,
    bank_code VARCHAR(20),
    status VARCHAR(20) NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'ACTIVE', 'FAILED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. INTERNAL SAVINGS WALLETS
CREATE TABLE wallets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    ledger_account_id UUID NOT NULL UNIQUE REFERENCES ledger_accounts(id) ON DELETE RESTRICT,
    name VARCHAR(100) NOT NULL,
    category VARCHAR(30) NOT NULL CHECK (category IN (
        'SAVINGS', 'EMERGENCY', 'RENT', 'BILLS', 'EDUCATION', 'TRAVEL', 'INVESTMENT', 'OTHER'
    )),
    target_kobo BIGINT CHECK (target_kobo IS NULL OR target_kobo > 0),
    description TEXT,
    archived_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. EXTERNAL BENEFICIARIES
CREATE TABLE beneficiaries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name VARCHAR(100) NOT NULL,
    category VARCHAR(30) NOT NULL CHECK (category IN (
        'FAMILY', 'PERSONAL', 'RENT', 'UTILITIES', 'EDUCATION', 'BILLS', 'OTHER'
    )),
    bank_code VARCHAR(20) NOT NULL,
    bank_name VARCHAR(100) NOT NULL,
    account_number_encrypted TEXT NOT NULL,
    account_number_masked VARCHAR(20) NOT NULL,
    account_name VARCHAR(150) NOT NULL,
    narration VARCHAR(140),
    archived_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. SPLIT RULES (Max 1 active/draft/paused rule per destination enforced at DB level)
CREATE TABLE split_rules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name VARCHAR(100) NOT NULL,
    destination_type VARCHAR(20) NOT NULL CHECK (destination_type IN ('WALLET', 'BENEFICIARY')),
    wallet_id UUID REFERENCES wallets(id) ON DELETE RESTRICT,
    beneficiary_id UUID REFERENCES beneficiaries(id) ON DELETE RESTRICT,
    allocation_type VARCHAR(20) NOT NULL CHECK (allocation_type IN ('FIXED', 'PERCENTAGE')),
    -- For FIXED: amount in kobo (> 0). For PERCENTAGE: basis points (1..10000, where 1000 = 10.00%)
    allocation_value BIGINT NOT NULL CHECK (allocation_value > 0),
    priority SMALLINT NOT NULL CHECK (priority BETWEEN 1 AND 10),
    status VARCHAR(20) NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'ACTIVE', 'PAUSED')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_rule_destination CHECK (
        (destination_type = 'WALLET' AND wallet_id IS NOT NULL AND beneficiary_id IS NULL) OR
        (destination_type = 'BENEFICIARY' AND beneficiary_id IS NOT NULL AND wallet_id IS NULL)
    ),
    CONSTRAINT chk_percentage_bounds CHECK (
        allocation_type = 'FIXED' OR (allocation_value BETWEEN 1 AND 10000)
    )
);

CREATE UNIQUE INDEX uq_split_rule_wallet ON split_rules(user_id, wallet_id) WHERE wallet_id IS NOT NULL;
CREATE UNIQUE INDEX uq_split_rule_beneficiary ON split_rules(user_id, beneficiary_id) WHERE beneficiary_id IS NOT NULL;
CREATE INDEX idx_split_rules_eval ON split_rules(user_id, status, priority ASC, created_at ASC);

-- 8. IMMUTABLE DOUBLE-ENTRY LEDGER
CREATE TABLE journal_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reference VARCHAR(80) NOT NULL UNIQUE,
    entry_type VARCHAR(40) NOT NULL CHECK (entry_type IN (
        'SALARY_PAYIN',
        'WALLET_ALLOCATION',
        'WALLET_TO_SALARY_MOVE',
        'BENEFICIARY_PAYOUT',
        'PAYOUT_REVERSAL',
        'FEE_CHARGE'
    )),
    idempotency_key VARCHAR(120) NOT NULL UNIQUE,
    description TEXT NOT NULL,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE ledger_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    journal_entry_id UUID NOT NULL REFERENCES journal_entries(id) ON DELETE RESTRICT,
    ledger_account_id UUID NOT NULL REFERENCES ledger_accounts(id) ON DELETE RESTRICT,
    direction VARCHAR(10) NOT NULL CHECK (direction IN ('DEBIT', 'CREDIT')),
    amount_kobo BIGINT NOT NULL CHECK (amount_kobo > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_ledger_lines_account ON ledger_lines(ledger_account_id, created_at DESC);
CREATE INDEX idx_ledger_lines_journal ON ledger_lines(journal_entry_id);

-- Prevent mutation (UPDATE or DELETE) on financial ledger tables
CREATE OR REPLACE FUNCTION prevent_ledger_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'Ledger records are immutable and cannot be updated or deleted';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_immutable_journal_entries
BEFORE UPDATE OR DELETE ON journal_entries
FOR EACH ROW EXECUTE FUNCTION prevent_ledger_mutation();

CREATE TRIGGER trg_immutable_ledger_lines
BEFORE UPDATE OR DELETE ON ledger_lines
FOR EACH ROW EXECUTE FUNCTION prevent_ledger_mutation();

-- 9. SPLIT EXECUTIONS & PER-RULE OUTCOMES
CREATE TABLE split_executions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    trigger_type VARCHAR(30) NOT NULL CHECK (trigger_type IN (
        'AUTO_PAYIN', 'MANUAL_RUN_NOW', 'ADMIN_TEST_PAYIN'
    )),
    -- Prevents duplicate automatic splits on the same incoming salary deposit
    salary_journal_id UUID UNIQUE REFERENCES journal_entries(id) ON DELETE RESTRICT,
    source_amount_kobo BIGINT NOT NULL CHECK (source_amount_kobo > 0),
    allocated_kobo BIGINT NOT NULL DEFAULT 0 CHECK (allocated_kobo >= 0),
    remaining_kobo BIGINT NOT NULL CHECK (remaining_kobo >= 0),
    status VARCHAR(30) NOT NULL CHECK (status IN (
        'PENDING', 'SUCCESS', 'PARTIALLY_COMPLETED', 'FAILED'
    )),
    initiated_by UUID REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ
);

CREATE TABLE split_execution_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    execution_id UUID NOT NULL REFERENCES split_executions(id) ON DELETE RESTRICT,
    split_rule_id UUID REFERENCES split_rules(id) ON DELETE SET NULL,
    -- Snapshot preserves destination & rule details even if user later deletes rule/beneficiary
    destination_snapshot JSONB NOT NULL,
    priority SMALLINT NOT NULL,
    requested_kobo BIGINT NOT NULL CHECK (requested_kobo > 0),
    actual_kobo BIGINT NOT NULL DEFAULT 0 CHECK (actual_kobo >= 0),
    status VARCHAR(35) NOT NULL CHECK (status IN (
        'PENDING', 'SUCCESS', 'FAILED', 'RETRYING', 'SKIPPED_INSUFFICIENT_FUNDS'
    )),
    skip_or_fail_reason TEXT,
    idempotency_key VARCHAR(120) NOT NULL UNIQUE,
    journal_entry_id UUID REFERENCES journal_entries(id) ON DELETE RESTRICT,
    provider_ref VARCHAR(120),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 10. INBOUND WEBHOOK DEDUPLICATION & AUDIT LOGS
CREATE TABLE webhook_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    provider VARCHAR(50) NOT NULL,
    provider_event_id VARCHAR(150) NOT NULL,
    event_type VARCHAR(100) NOT NULL,
    payload JSONB NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'PROCESSED',
    processed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (provider, provider_event_id)
);

CREATE TABLE audit_logs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_id UUID REFERENCES users(id) ON DELETE SET NULL,
    actor_role VARCHAR(20) NOT NULL,
    action VARCHAR(100) NOT NULL,
    resource_type VARCHAR(50) NOT NULL,
    resource_id VARCHAR(100),
    ip_address VARCHAR(45),
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_audit_logs_actor ON audit_logs(actor_id, created_at DESC);