-- +goose Up
-- 1. Explicit monthly pay-cycle bookkeeping. A pay cycle is claimed exactly
-- once (unique user + month), which is the durable guard against splitting the
-- same cycle twice. `salary_journal_id` records which confirmed deposit ran it.
CREATE TABLE IF NOT EXISTS pay_cycles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    cycle_start DATE NOT NULL,
    status VARCHAR(30) NOT NULL DEFAULT 'RUNNING'
        CHECK (status IN ('RUNNING', 'COMPLETED', 'PARTIALLY_COMPLETED', 'FAILED')),
    salary_journal_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    split_execution_id UUID REFERENCES split_executions(id) ON DELETE SET NULL,
    failure_reason TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_pay_cycles_user_cycle UNIQUE (user_id, cycle_start)
);

CREATE INDEX IF NOT EXISTS idx_pay_cycles_status ON pay_cycles (status, updated_at);

-- 2. Marks a salary pay-in as handled even when its cycle was already split by a
-- different deposit, so the sweep does not rediscover it forever. Journal
-- entries are immutable by trigger, so this lives in its own table.
CREATE TABLE IF NOT EXISTS salary_payin_marks (
    journal_id UUID PRIMARY KEY REFERENCES journal_entries(id) ON DELETE CASCADE,
    state VARCHAR(30) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 3. Retry attempts for stuck beneficiary payouts, used by the reconciliation
-- worker to bound how many times an uncertain transfer is re-driven.
ALTER TABLE split_execution_items ADD COLUMN IF NOT EXISTS retry_count SMALLINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE split_execution_items DROP COLUMN IF EXISTS retry_count;
DROP TABLE IF EXISTS salary_payin_marks;
DROP TABLE IF EXISTS pay_cycles;
