package unit_test

import (
	"testing"

	"github.com/shwarjikhatang/paysplit/backend/internal/domain"
)

func TestNewBalancedJournal_EnforcesZeroSum(t *testing.T) {
	// Unbalanced journal must fail
	_, err := domain.NewBalancedJournal("REF-1", "SALARY_PAYIN", "IDEM-1", "Test", []domain.LedgerLine{
		{LedgerAccountID: "sys-ext", Direction: domain.Debit, AmountKobo: 10000},
		{LedgerAccountID: "user-sal", Direction: domain.Credit, AmountKobo: 9999},
	})
	if err != domain.ErrUnbalancedJournal {
		t.Fatalf("expected ErrUnbalancedJournal, got %v", err)
	}

	// Balanced journal must succeed
	entry, err := domain.NewBalancedJournal("REF-2", "SALARY_PAYIN", "IDEM-2", "Salary credit", []domain.LedgerLine{
		{LedgerAccountID: "sys-ext", Direction: domain.Debit, AmountKobo: 60000000},
		{LedgerAccountID: "user-sal", Direction: domain.Credit, AmountKobo: 60000000},
	})
	if err != nil {
		t.Fatalf("expected valid journal, got %v", err)
	}
	if len(entry.Lines) != 2 {
		t.Errorf("expected 2 ledger lines, got %d", len(entry.Lines))
	}
}