package unit_test

import (
	"testing"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/domain"
)

func nairaToKobo(naira int64) int64 {
	return naira * 100
}

func TestEvaluateSplit_PromptExampleScenario(t *testing.T) {
	baseTime := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	salary := nairaToKobo(600_000) // ₦600,000.00

	rules := []domain.SplitRule{
		{
			ID: "r1", Name: "Tithe 10%", DestinationType: domain.DestinationBeneficiary,
			DestinationID: "dest-1", AllocationType: domain.AllocationPercentage,
			AllocationValue: 1000, // 10.00%
			Priority: 1, Status: domain.RuleActive, CreatedAt: baseTime,
		},
		{
			ID: "r2", Name: "Mother", DestinationType: domain.DestinationBeneficiary,
			DestinationID: "dest-2", AllocationType: domain.AllocationFixed,
			AllocationValue: nairaToKobo(100_000),
			Priority: 2, Status: domain.RuleActive, CreatedAt: baseTime.Add(time.Minute),
		},
		{
			ID: "r3", Name: "Brother", DestinationType: domain.DestinationBeneficiary,
			DestinationID: "dest-3", AllocationType: domain.AllocationFixed,
			AllocationValue: nairaToKobo(50_000),
			Priority: 3, Status: domain.RuleActive, CreatedAt: baseTime.Add(2 * time.Minute),
		},
		{
			ID: "r4", Name: "Emergency Savings", DestinationType: domain.DestinationWallet,
			DestinationID: "dest-4", AllocationType: domain.AllocationFixed,
			AllocationValue: nairaToKobo(200_000),
			Priority: 4, Status: domain.RuleActive, CreatedAt: baseTime.Add(3 * time.Minute),
		},
	}

	plan, err := domain.EvaluateSplit(salary, salary, rules)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	// 60,000 + 100,000 + 50,000 + 200,000 = 410,000 allocated; 190,000 remaining
	if plan.TotalAllocated != nairaToKobo(410_000) {
		t.Errorf("expected total allocated 41000000 kobo, got %d", plan.TotalAllocated)
	}
	if plan.RemainingKobo != nairaToKobo(190_000) {
		t.Errorf("expected remaining 19000000 kobo, got %d", plan.RemainingKobo)
	}
	if plan.OverallStatus != domain.ExecSuccess {
		t.Errorf("expected overall status SUCCESS, got %s", plan.OverallStatus)
	}
}

func TestEvaluateSplit_PercentageUsesOriginalSalaryNotRemainder(t *testing.T) {
	baseTime := time.Now().UTC()
	salary := nairaToKobo(500_000)

	rules := []domain.SplitRule{
		{
			ID: "r1", Name: "Rent Fixed", DestinationType: domain.DestinationWallet,
			DestinationID: "w1", AllocationType: domain.AllocationFixed,
			AllocationValue: nairaToKobo(300_000), Priority: 1, Status: domain.RuleActive, CreatedAt: baseTime,
		},
		{
			ID: "r2", Name: "Investment 20%", DestinationType: domain.DestinationWallet,
			DestinationID: "w2", AllocationType: domain.AllocationPercentage,
			AllocationValue: 2000, // 20% of 500,000 = 100,000 (NOT 20% of remaining 200,000 = 40,000)
			Priority: 2, Status: domain.RuleActive, CreatedAt: baseTime.Add(time.Second),
		},
	}

	plan, err := domain.EvaluateSplit(salary, salary, rules)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if plan.Items[1].AllocatedKobo != nairaToKobo(100_000) {
		t.Errorf("expected 20%% of original 500k (100k), got %d kobo", plan.Items[1].AllocatedKobo)
	}
	if plan.RemainingKobo != nairaToKobo(100_000) {
		t.Errorf("expected remaining 100k, got %d kobo", plan.RemainingKobo)
	}
}

func TestEvaluateSplit_InsufficientFundsSkipsAndContinuesToSmallerRules(t *testing.T) {
	baseTime := time.Now().UTC()
	salary := nairaToKobo(150_000)

	rules := []domain.SplitRule{
		{
			ID: "r1", Name: "Too Big Rent", DestinationType: domain.DestinationWallet,
			DestinationID: "w1", AllocationType: domain.AllocationFixed,
			AllocationValue: nairaToKobo(200_000), Priority: 1, Status: domain.RuleActive, CreatedAt: baseTime,
		},
		{
			ID: "r2", Name: "Fits Remainder", DestinationType: domain.DestinationBeneficiary,
			DestinationID: "b1", AllocationType: domain.AllocationFixed,
			AllocationValue: nairaToKobo(80_000), Priority: 2, Status: domain.RuleActive, CreatedAt: baseTime.Add(time.Second),
		},
		{
			ID: "r3", Name: "Paused Rule Ignored", DestinationType: domain.DestinationWallet,
			DestinationID: "w2", AllocationType: domain.AllocationFixed,
			AllocationValue: nairaToKobo(10_000), Priority: 3, Status: domain.RulePaused, CreatedAt: baseTime.Add(2 * time.Second),
		},
	}

	plan, err := domain.EvaluateSplit(salary, salary, rules)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(plan.Items) != 2 {
		t.Fatalf("expected 2 evaluated active rules (paused ignored), got %d", len(plan.Items))
	}
	if plan.Items[0].Status != domain.ItemSkippedInsufficientFund {
		t.Errorf("expected rule 1 to be SKIPPED_INSUFFICIENT_FUNDS, got %s", plan.Items[0].Status)
	}
	if plan.Items[1].Status != domain.ItemPending || plan.Items[1].AllocatedKobo != nairaToKobo(80_000) {
		t.Errorf("expected rule 2 to succeed with 80k, got status=%s amount=%d", plan.Items[1].Status, plan.Items[1].AllocatedKobo)
	}
	if plan.RemainingKobo != nairaToKobo(70_000) {
		t.Errorf("expected 70k remaining in salary account, got %d", plan.RemainingKobo)
	}
	if plan.OverallStatus != domain.ExecPartiallyCompleted {
		t.Errorf("expected PARTIALLY_COMPLETED, got %s", plan.OverallStatus)
	}
}

func TestEvaluateSplit_PriorityAndCreatedAtTieBreaker(t *testing.T) {
	t1 := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	t2 := t1.Add(10 * time.Minute)
	salary := nairaToKobo(100_000)

	// Both have Priority 1; "Earlier Rule" must execute first and consume the 100k
	rules := []domain.SplitRule{
		{
			ID: "later", Name: "Later Rule", DestinationType: domain.DestinationWallet,
			DestinationID: "w2", AllocationType: domain.AllocationFixed,
			AllocationValue: nairaToKobo(100_000), Priority: 1, Status: domain.RuleActive, CreatedAt: t2,
		},
		{
			ID: "earlier", Name: "Earlier Rule", DestinationType: domain.DestinationWallet,
			DestinationID: "w1", AllocationType: domain.AllocationFixed,
			AllocationValue: nairaToKobo(100_000), Priority: 1, Status: domain.RuleActive, CreatedAt: t1,
		},
	}

	plan, err := domain.EvaluateSplit(salary, salary, rules)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if plan.Items[0].RuleID != "earlier" || plan.Items[0].AllocatedKobo != nairaToKobo(100_000) {
		t.Errorf("expected earlier rule to run first and take 100k, got %+v", plan.Items[0])
	}
	if plan.Items[1].RuleID != "later" || plan.Items[1].Status != domain.ItemSkippedInsufficientFund {
		t.Errorf("expected later rule to be skipped due to insufficient funds, got %+v", plan.Items[1])
	}
}