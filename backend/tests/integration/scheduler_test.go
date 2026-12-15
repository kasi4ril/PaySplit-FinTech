package integration_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/ports"
	"github.com/shwarjikhatang/paysplit/backend/internal/service"
)

type recordingMailer struct {
	mu   sync.Mutex
	msgs []ports.EmailMessage
}

func (m *recordingMailer) Send(_ context.Context, msg ports.EmailMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.msgs = append(m.msgs, msg)
	return nil
}

func (m *recordingMailer) count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.msgs)
}

func (m *recordingMailer) reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.msgs = nil
}

func (m *recordingMailer) last() ports.EmailMessage {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.msgs) == 0 {
		return ports.EmailMessage{}
	}
	return m.msgs[len(m.msgs)-1]
}

func salaryBalance(t *testing.T, s *adminSuite, userID string) int64 {
	t.Helper()
	var balance int64
	err := s.pool.QueryRow(context.Background(), `
		SELECT COALESCE(SUM(CASE WHEN ll.direction = 'CREDIT' THEN ll.amount_kobo ELSE -ll.amount_kobo END), 0)
		FROM ledger_lines ll
		JOIN ledger_accounts la ON la.id = ll.ledger_account_id
		WHERE la.user_id = $1 AND la.account_type = 'SALARY_COLLECTION'
	`, userID).Scan(&balance)
	if err != nil {
		t.Fatalf("read salary balance: %v", err)
	}
	return balance
}

func TestPayCycle_PreventsDuplicateSplitInSameMonth(t *testing.T) {
	s := setupAdminSuite(t)
	ctx := context.Background()

	userID, _ := s.createVerifiedCustomer(t, "cycle@example.com")
	s.approveKyc(t, userID)

	first, err := s.orchestrator.ProcessConfirmedSalaryPayIn(ctx, userID, "evt_cycle_1", "TX-1", 500000, "ADMIN_TEST_PAYIN", nil)
	if err != nil {
		t.Fatalf("first pay-in: %v", err)
	}
	if first.RemainingKobo != 500000 || first.AllocatedKobo != 0 {
		t.Fatalf("unexpected first execution: %+v", first)
	}

	// A second deposit in the same month is credited but must not split again.
	if _, err := s.orchestrator.ProcessConfirmedSalaryPayIn(ctx, userID, "evt_cycle_2", "TX-2", 500000, "ADMIN_TEST_PAYIN", nil); !errors.Is(err, service.ErrPayCycleAlreadyProcessed) {
		t.Fatalf("expected ErrPayCycleAlreadyProcessed, got %v", err)
	}

	if got := salaryBalance(t, s, userID); got != 1_000_000 {
		t.Fatalf("expected both deposits credited (1000000), got %d", got)
	}

	var executions, cycles, skipped int
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM split_executions WHERE user_id = $1`, userID).Scan(&executions)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM pay_cycles WHERE user_id = $1 AND status = 'COMPLETED'`, userID).Scan(&cycles)
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM salary_payin_marks WHERE state = 'SKIPPED_DUPLICATE_CYCLE'`).Scan(&skipped)
	if executions != 1 {
		t.Fatalf("expected exactly one split execution for the month, got %d", executions)
	}
	if cycles != 1 {
		t.Fatalf("expected one completed pay cycle, got %d", cycles)
	}
	if skipped != 1 {
		t.Fatalf("expected the duplicate deposit to be marked skipped, got %d", skipped)
	}
}

func TestSweep_RecoversUnsplitPayIn(t *testing.T) {
	s := setupAdminSuite(t)
	ctx := context.Background()

	userID, _ := s.createVerifiedCustomer(t, "crash@example.com")
	s.approveKyc(t, userID)

	va, err := s.kycRepo.GetVirtualAccountByUserID(ctx, userID)
	if err != nil {
		t.Fatalf("load virtual account: %v", err)
	}

	// Simulate a crash after the credit but before the split.
	journalID, err := s.ledgerRepo.CreditSalaryPayIn(ctx, userID, va.LedgerAccountID, "payin_crash_1", "TX-CRASH", 300000, "TEST")
	if err != nil {
		t.Fatalf("credit salary: %v", err)
	}

	n, err := s.orchestrator.SweepUnsplitPayIns(ctx, time.Now().Add(time.Minute), 10)
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected one recovered pay-in, got %d", n)
	}

	var linked int
	_ = s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM split_executions WHERE salary_journal_id = $1`, journalID).Scan(&linked)
	if linked != 1 {
		t.Fatalf("expected a split execution for the recovered journal, got %d", linked)
	}
	if got := salaryBalance(t, s, userID); got != 300000 {
		t.Fatalf("expected the recovered salary to remain in the salary account, got %d", got)
	}

	// A second sweep has nothing left to do.
	if n, err = s.orchestrator.SweepUnsplitPayIns(ctx, time.Now().Add(time.Minute), 10); err != nil || n != 0 {
		t.Fatalf("expected a clean second sweep, got n=%d err=%v", n, err)
	}
}

func TestReconcile_StalePayoutFinalized(t *testing.T) {
	s := setupAdminSuite(t)
	ctx := context.Background()

	userID, _ := s.createVerifiedCustomer(t, "payout@example.com")
	s.approveKyc(t, userID)

	ben, err := s.destSvc.CreateBeneficiary(ctx, service.CreateBeneficiaryInput{
		UserID: userID, Name: "Mother", Category: "FAMILY",
		BankCode: "058", BankName: "GTBank", AccountNumber: "0112233445",
	})
	if err != nil {
		t.Fatalf("create beneficiary: %v", err)
	}
	if _, err := s.destSvc.CreateSplitRule(ctx, service.CreateSplitRuleInput{
		UserID: userID, Name: "Rent", DestinationType: "BENEFICIARY",
		DestinationID: ben.ID, AllocationType: "FIXED", AllocationValue: 100000,
		Priority: 1, Activate: true,
	}, "127.0.0.1"); err != nil {
		t.Fatalf("create split rule: %v", err)
	}

	if _, err := s.orchestrator.ProcessConfirmedSalaryPayIn(ctx, userID, "evt_payout_1", "TX-PAYOUT", 500000, "ADMIN_TEST_PAYIN", nil); err != nil {
		t.Fatalf("pay-in: %v", err)
	}

	// Force the beneficiary transfer into the stuck state the worker repairs.
	if _, err := s.pool.Exec(ctx, `
		UPDATE split_execution_items
		SET status = 'RETRYING', provider_ref = NULL, updated_at = NOW() - INTERVAL '10 minutes'
		WHERE execution_id IN (SELECT id FROM split_executions WHERE user_id = $1)
	`, userID); err != nil {
		t.Fatalf("force retrying item: %v", err)
	}

	n, err := s.orchestrator.ReconcileStalePayouts(ctx, time.Now().Add(-2*time.Minute), 10)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if n != 1 {
		t.Fatalf("expected one reconciled payout, got %d", n)
	}

	var status string
	if err := s.pool.QueryRow(ctx, `
		SELECT sei.status FROM split_execution_items sei
		JOIN split_executions se ON se.id = sei.execution_id
		WHERE se.user_id = $1
	`, userID).Scan(&status); err != nil {
		t.Fatalf("read payout status: %v", err)
	}
	if status != "SUCCESS" {
		t.Fatalf("expected provider-confirmed SUCCESS, got %s", status)
	}
}

func TestUpcomingSplitReminderSentOnce(t *testing.T) {
	mailer := &recordingMailer{}
	s := setupAdminSuiteWithMailer(t, mailer)
	ctx := context.Background()

	userID, _ := s.createVerifiedCustomer(t, "remind@example.com")
	s.approveKyc(t, userID)

	loc, err := time.LoadLocation("Africa/Lagos")
	if err != nil {
		t.Fatalf("load timezone: %v", err)
	}
	expectedDay := time.Now().In(loc).AddDate(0, 0, 3).Day()
	if _, err := s.pool.Exec(ctx, `UPDATE users SET expected_salary_day = $2 WHERE id = $1`, userID, expectedDay); err != nil {
		t.Fatalf("set expected salary day: %v", err)
	}

	// Ignore the verification/KYC emails sent during onboarding.
	mailer.reset()

	sent, err := s.orchestrator.SendUpcomingSplitReminders(ctx, 3)
	if err != nil {
		t.Fatalf("send reminders: %v", err)
	}
	if sent != 1 {
		t.Fatalf("expected one reminder, got %d", sent)
	}
	if mailer.count() != 1 {
		t.Fatalf("expected one email, got %d", mailer.count())
	}
	if msg := mailer.last(); msg.Subject == "" || msg.ToEmail != "remind@example.com" {
		t.Fatalf("unexpected reminder email: %+v", msg)
	}

	// Same day, second check: deduplicated.
	sent, err = s.orchestrator.SendUpcomingSplitReminders(ctx, 3)
	if err != nil {
		t.Fatalf("second reminder run: %v", err)
	}
	if sent != 0 || mailer.count() != 1 {
		t.Fatalf("expected no duplicate reminder, sent=%d emails=%d", sent, mailer.count())
	}
}
