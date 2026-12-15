-- +goose Up
-- Salary collected through a provider webhook runs the same automatic split
-- path as an admin simulation but is tagged distinctly for audit and reporting.
ALTER TABLE split_executions DROP CONSTRAINT IF EXISTS split_executions_trigger_type_check;
ALTER TABLE split_executions ADD CONSTRAINT split_executions_trigger_type_check
    CHECK (trigger_type IN ('AUTO_PAYIN', 'MANUAL_RUN_NOW', 'ADMIN_TEST_PAYIN', 'PROVIDER_WEBHOOK'));

-- +goose Down
ALTER TABLE split_executions DROP CONSTRAINT IF EXISTS split_executions_trigger_type_check;
ALTER TABLE split_executions ADD CONSTRAINT split_executions_trigger_type_check
    CHECK (trigger_type IN ('AUTO_PAYIN', 'MANUAL_RUN_NOW', 'ADMIN_TEST_PAYIN'));
